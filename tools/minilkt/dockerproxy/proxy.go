// Package dockerproxy is a caching man-in-the-middle HTTP(S) proxy for
// container image builds. Every CONNECT is intercepted with a private CA and
// every response is stored under the base directory, so a build that ran
// once can be repeated from the cache.
//
// New lays out the base directory as
//
//	<baseDir>/certs/cert.pem   CA certificate, for SSL_CERT_FILE or a bind mount into build steps
//	<baseDir>/certs/ca.crt     the same certificate, named for certs.d-style scanners such as DockerCertPath
//	<baseDir>/certs/key.pem    CA private key
//	<baseDir>/cache/           one directory per cached request
//
// Clients reach the proxy through HTTP_PROXY and HTTPS_PROXY pointing at
// localhost:<port>, on either loopback address, and have to trust the CA.
package dockerproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/elazarl/goproxy"
)

const (
	certsSubdir = "certs"
	cacheSubdir = "cache"
	stopTimeout = 5 * time.Second
)

// defaultExcludedHosts are always served live, given as host or host/path:
// the Docker Hub token service hands out short-lived bearer tokens that must
// stay fresh, and ghcr.io answers a login with the user's PAT as the token.
var defaultExcludedHosts = []string{"auth.docker.io", "ghcr.io/token"}

type StatEntry struct {
	Entry string
}

// Proxy is one proxy instance with all of its state under Dir.
type Proxy struct {
	Dir      string // base directory, absolute
	CertsDir string // Dir/certs, usable as the DockerCertPath of a containers/image SystemContext
	CertPEM  string // CertsDir/cert.pem, the CA certificate
	CACrt    string // CertsDir/ca.crt, the same certificate under the name certs.d scanners pick up
	CacheDir string // Dir/cache

	// Verbose logs one line per cache hit and miss. Debug turns on goproxy's
	// own per-request output. Both go to the standard logger; set them
	// before Start.
	Verbose bool
	Debug   bool

	BlockExtern bool

	ca        *tls.Certificate
	cache     *cache
	transport *http.Transport
	excluded  map[string]struct{} // hosts served live, never from the cache
	redirects sync.Map            // URL a cached redirect sent a client to -> that redirect

	mu     sync.Mutex
	srv    *http.Server
	served chan struct{}

	statEntries      []StatEntry
	statEntriesMutex sync.Mutex
}

// New prepares baseDir, creating it and its certs and cache subdirectories
// as needed, and loads the CA from certs, generating one on first use.
func New(baseDir string) (*Proxy, error) {
	dir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	p := &Proxy{
		Dir:      dir,
		CertsDir: filepath.Join(dir, certsSubdir),
		CacheDir: filepath.Join(dir, cacheSubdir),
		// Upstream connections go out directly. The process may well point
		// HTTPS_PROXY at this proxy, and following that would loop.
		transport: &http.Transport{Proxy: nil},
		excluded:  map[string]struct{}{},
	}
	p.CertPEM = filepath.Join(p.CertsDir, certFile)
	p.CACrt = filepath.Join(p.CertsDir, caFile)
	for _, d := range []string{p.CertsDir, p.CacheDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	if p.ca, err = loadOrCreateCA(p.CertsDir); err != nil {
		return nil, err
	}
	p.cache = &cache{dir: p.CacheDir}
	for _, h := range defaultExcludedHosts {
		p.excluded[h] = struct{}{}
	}
	return p, nil
}

func (p *Proxy) WipeCache() error {
	return os.RemoveAll(p.CacheDir)
}

func (p *Proxy) List() ([]CacheReq, error) {
	return p.cache.list()
}

// Start serves the proxy on port of both loopback addresses until Stop is
// called, so a proxy URL naming localhost works whichever address a client
// resolves it to.
func (p *Proxy) Start(port uint16) error {
	listeners, err := ListenLoopback(port)
	if err != nil {
		return err
	}
	return p.StartWith(listeners)
}

// StartWith serves the proxy on listeners the caller opened, for instance in
// another network namespace, until Stop is called. It takes ownership of them.
func (p *Proxy) StartWith(listeners []net.Listener) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.srv != nil {
		for _, ln := range listeners {
			ln.Close()
		}
		return errors.New("dockerproxy: already started")
	}
	p.statEntries = make([]StatEntry, 0)
	srv := &http.Server{Handler: p.handler()}
	served := make(chan struct{})
	var serving sync.WaitGroup
	var addrs []string
	for _, ln := range listeners {
		addrs = append(addrs, ln.Addr().String())
		serving.Add(1)
		go func() {
			defer serving.Done()
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("dockerproxy: %v", err)
			}
		}()
	}
	go func() {
		serving.Wait()
		close(served)
	}()
	p.srv, p.served = srv, served
	log.Printf("dockerproxy: listening on %s, cache in %s", strings.Join(addrs, " and "), p.CacheDir)
	return nil
}

// ListenLoopback binds port on 127.0.0.1 and, where IPv6 is available, on
// ::1, in the calling thread's network namespace. Build containers resolve
// localhost to ::1 first, so IPv4 alone leaves them with a reset connection.
// With port 0 the kernel picks one, the same for both addresses.
func ListenLoopback(port uint16) ([]net.Listener, error) {
	v4, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return nil, err
	}
	actual := strconv.Itoa(v4.Addr().(*net.TCPAddr).Port)
	v6, err := net.Listen("tcp6", net.JoinHostPort("::1", actual))
	if err != nil {
		if errors.Is(err, syscall.EADDRNOTAVAIL) || errors.Is(err, syscall.EAFNOSUPPORT) {
			return []net.Listener{v4}, nil
		}
		v4.Close()
		return nil, err
	}
	return []net.Listener{v4, v6}, nil
}

// Stop closes the listener and waits for the server to wind down. CONNECT
// tunnels are hijacked connections and end when their client goes away.
// Stopping a proxy that is not running does nothing.
func (p *Proxy) Stop() error {
	p.mu.Lock()
	srv, served := p.srv, p.served
	p.srv, p.served = nil, nil
	p.mu.Unlock()
	if srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	err := srv.Shutdown(ctx)
	if err != nil {
		srv.Close()
	}
	<-served
	p.transport.CloseIdleConnections()
	return err
}

func (p *Proxy) handler() http.Handler {
	proxy := goproxy.NewProxyHttpServer()
	proxy.Tr = p.transport
	proxy.CertStore = newCertStore()
	proxy.AllowHTTP2 = false
	proxy.Logger = log.Default()
	proxy.Verbose = p.Debug
	proxy.PreventCanonicalization = true
	proxy.KeepDestinationHeaders = true
	proxy.KeepAcceptEncoding = true
	proxy.KeepHeader = true

	// Every CONNECT is intercepted, excluded hosts included, so a client
	// whose only trust anchor is cert.pem keeps working for them as well.
	mitm := &goproxy.ConnectAction{Action: goproxy.ConnectMitm, TLSConfig: goproxy.TLSConfigFromCA(p.ca)}
	proxy.OnRequest().HandleConnect(goproxy.FuncHttpsHandler(func(host string, _ *goproxy.ProxyCtx) (*goproxy.ConnectAction, string) {
		return mitm, host
	}))
	proxy.OnRequest().DoFunc(p.onRequest)
	proxy.OnResponse().DoFunc(p.onResponse)
	return proxy
}

// reqState travels from the request to the response handler in ctx.UserData.
type reqState struct {
	fromCache bool
	entry     string // cache entry, settled before the request went upstream
}

func (p *Proxy) Statistics() []StatEntry {
	p.statEntriesMutex.Lock()
	defer p.statEntriesMutex.Unlock()
	se := p.statEntries
	return se
}

func (p *Proxy) onRequest(req *http.Request, ctx *goproxy.ProxyCtx) (*http.Request, *http.Response) {
	if p.BlockExtern && isDockerHubTokenRequest(req) {
		// nothing reaches a registry in this mode, so any token will do
		return req, goproxy.NewResponse(req, "application/json", http.StatusOK, `{"token":"offline","access_token":"offline"}`)
	}
	if p.isExcluded(req) && !p.BlockExtern {
		return req, nil
	}
	req = req.WithContext(context.WithoutCancel(req.Context())) // needed for busybox wget

	se := StatEntry{}
	entry := p.cache.path(req)
	resp, err := p.cache.open(entry, req)
	if err != nil {
		log.Printf("dockerproxy: cache lookup for %s %s: %v", req.Method, req.URL, err)
		return req, nil
	}
	se.Entry = entry

	p.statEntriesMutex.Lock()
	p.statEntries = append(p.statEntries, se)
	p.statEntriesMutex.Unlock()
	if (resp == nil || resp.StatusCode == 403) && p.refreshRedirect(req) {
		entry, resp = p.cache.path(req), nil // req names the new URL now
	}
	if resp != nil && resp.StatusCode == 403 {
		ctx.UserData = &reqState{entry: entry}
		os.RemoveAll(entry)
		return req, nil
	}
	if resp != nil {
		if loc, err := resp.Location(); err == nil && req.Method == http.MethodGet {
			origin := req.Clone(req.Context())
			origin.Body = nil
			p.redirects.Store(asIntercepted(loc).String(), redirect{entry, origin})
		}
		p.logf("cache hit  %s %s", req.Method, req.URL)
		ctx.UserData = &reqState{fromCache: true}
		return req, resp
	}
	if p.BlockExtern {
		resp := goproxy.NewResponse(req, goproxy.ContentTypeText, http.StatusForbidden, "Proxy is in blocking mode")
		p.logf("cache forbidden %s %s", req.Method, req.URL)
		return req, resp
	}
	p.logf("cache miss %s %s", req.Method, req.URL)
	ctx.UserData = &reqState{entry: entry}
	return req, nil
}

// redirect is a cached redirect the proxy answered with: its entry and the
// request it answered.
type redirect struct {
	entry string
	req   *http.Request
}

// refreshRedirect replaces the cached redirect that sent the client to req,
// which is not cached, with a new copy and points req at the URL in it: the
// signed URL in a cached redirect expires.
func (p *Proxy) refreshRedirect(req *http.Request) bool {
	from, ok := p.redirects.Load(req.URL.String())
	if !ok || p.BlockExtern {
		return false
	}
	r := from.(redirect)
	resp, err := p.transport.RoundTrip(r.req)
	if err != nil {
		return false
	}
	loc, err := resp.Location()
	if err != nil {
		resp.Body.Close()
		return false
	}
	p.logf("cache refresh %s %s", r.req.Method, r.req.URL)
	os.RemoveAll(r.entry)
	if err := p.cache.store(r.entry, resp); err != nil {
		return false
	}
	req.Host = loc.Host
	req.URL = asIntercepted(loc)
	return true
}

// asIntercepted spells out the https port of a URL from a Location header,
// like the URL of the intercepted request that follows it.
func asIntercepted(u *url.URL) *url.URL {
	if u.Scheme == "https" && u.Port() == "" {
		u.Host += ":443"
	}
	return u
}

// logf writes a line when Verbose is set.
func (p *Proxy) logf(format string, args ...any) {
	if p.Verbose {
		log.Printf("dockerproxy: "+format, args...)
	}
}

// onResponse stores a live response and answers with the stored copy, so the
// client sees exactly what later cache hits will see.
func (p *Proxy) onResponse(resp *http.Response, ctx *goproxy.ProxyCtx) *http.Response {
	st, ok := ctx.UserData.(*reqState)
	if resp == nil || resp.Request == nil || !ok || st.fromCache {
		return resp
	}
	// a rejected token, unlike a registry's plain challenge, must not be replayed
	if resp.StatusCode == http.StatusUnauthorized && strings.Contains(resp.Header.Get("Www-Authenticate"), "error=") {
		return resp
	}
	if err := p.cache.store(st.entry, resp); err != nil {
		return p.failed(resp.Request, "store", err)
	}
	cached, err := p.cache.open(st.entry, resp.Request)
	if err == nil && cached == nil {
		err = errors.New("entry missing right after store")
	}
	if err != nil {
		return p.failed(resp.Request, "reopen", err)
	}
	return cached
}

func (p *Proxy) failed(req *http.Request, what string, err error) *http.Response {
	log.Printf("dockerproxy: cache %s for %s %s: %v", what, req.Method, req.URL, err)
	return goproxy.NewResponse(req, "text/plain", http.StatusBadGateway, "dockerproxy: cache "+what+" failed: "+err.Error())
}

// isDockerHubTokenRequest reports whether req asks the Docker Hub token
// service for a bearer token.
func isDockerHubTokenRequest(req *http.Request) bool {
	return req.URL.Hostname() == "auth.docker.io" && req.URL.Path == "/token"
}

func (p *Proxy) isExcluded(req *http.Request) bool {
	host := req.URL.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	_, excluded := p.excluded[host]
	_, excludedPath := p.excluded[host+req.URL.Path]
	return excluded || excludedPath
}
