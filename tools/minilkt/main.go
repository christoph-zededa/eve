package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"minilkt/dockerproxy"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.podman.io/buildah"
	"go.podman.io/storage/pkg/unshare"
)

func deleteImage(ids ...string) error {
	unshare.MaybeReexecUsingUserNamespace(false)

	store, err := openStore()
	if err != nil {
		return err
	}
	defer func() { _, _ = store.Shutdown(false) }()

	for i, id := range ids {
		fmt.Printf("[%d/%d] deleting image %s ...\n", i+1, len(ids), id)
		errDel := store.Delete(id)
		err = errors.Join(err, errDel)
	}

	return err
}

func deleteLayers() error {
	unshare.MaybeReexecUsingUserNamespace(false)

	store, err := openStore()
	if err != nil {
		return err
	}
	defer func() { _, _ = store.Shutdown(false) }()

	// finished builds leave their working containers behind; each one keeps
	// its own layer and every layer below it in use
	containers, err := store.Containers()
	if err != nil {
		return err
	}
	for _, c := range containers {
		if err := store.DeleteContainer(c.ID); err != nil {
			return err
		}
	}

	ids := make([]string, 0)
	layers, err := store.Layers()
	for _, layer := range layers {
		ids = append(ids, layer.ID)
	}

	// newest layers first
	for i := len(layers) - 1; i >= 0; i-- {
		fmt.Printf("[%d/%d] deleting layer %s ...\n", len(layers)-i, len(layers), layers[i].ID)
		errDel := store.DeleteLayer(layers[i].ID)
		err = errors.Join(err, errDel)
	}

	return err
}

func deleteUnnamedImages() error {
	imgs, err := listImages(true)
	if err != nil {
		return err
	}

	ids := make([]string, 0)
	for _, img := range imgs {
		if len(img.Names) == 0 || img.Names[0] == "" {
			ids = append(ids, img.ID)
		}
	}

	return errors.Join(deleteImage(ids...), deleteLayers())
}

func wipe() error {
	unshare.MaybeReexecUsingUserNamespace(false)

	store, err := openStore()
	if err != nil {
		return err
	}
	defer func() { _, _ = store.Shutdown(false) }()

	err = store.Wipe()
	if err != nil {
		panic(err)
	}

	return nil
}

func main() {
	if buildah.InitReexec() {
		return
	}

	rootCmd := &cobra.Command{}

	proxyCmd := &cobra.Command{
		Use: "proxy",
	}
	imageCmd := &cobra.Command{
		Use:     "image",
		Aliases: []string{"i", "img"},
	}

	proxyCacheDirFlag := filepath.Join(dataDir, "proxy")
	proxyStartNetns := false
	proxyOfflineMode := false
	proxyStartCmd := &cobra.Command{
		Use:  "start",
		Args: cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if len(args) == 1 {
				proxyCacheDirFlag = args[0]
			}
			if proxyStartNetns && os.Geteuid() != 0 {
				fmt.Fprintf(os.Stderr, "--netns must run inside the user namespace of the containers that will join it, e.g.:\n  podman unshare -- %s\n", strings.Join(os.Args, " "))
				os.Exit(1)
			}
			p, err := dockerproxy.New(proxyCacheDirFlag)
			if err != nil {
				panic(err)
			}
			os.Mkdir("proxy", 0o700)
			p.Verbose = true
			p.BlockExtern = proxyOfflineMode
			httpsProxyPort, err := getFreePort()
			if err != nil {
				panic(err)
			}
			netnsPath := ""
			if proxyStartNetns {
				ns, err := newPrivateNetns()
				if err != nil {
					panic(err)
				}
				listeners, err := listenBothSides(ns, uint16(httpsProxyPort))
				if err != nil {
					panic(err)
				}
				if err := p.StartWith(listeners); err != nil {
					panic(err)
				}
				netnsPath = ns.Path
			} else if err := p.Start(uint16(httpsProxyPort)); err != nil {
				panic(err)
			}

			fmt.Printf("port: %d capath: %s\n", httpsProxyPort, p.CertPEM)
			if netnsPath != "" {
				fmt.Printf("netns: %s\n", netnsPath)
				fmt.Printf(`podman run: podman run --network=ns:%s -e http_proxy=http://127.0.0.1:%d -e https_proxy=http://127.0.0.1:%d \
							-v %s:/etc/ssl/cert.pem:ro,z -v %s:/usr/local/share/ca-certificates/proxy-ca.crt:ro,z -it <image>`,
					netnsPath, httpsProxyPort, httpsProxyPort, p.CertPEM, p.CertPEM)
				fmt.Println()
				fmt.Printf(`podman build: http_proxy=http://127.0.0.1:%d https_proxy=http://127.0.0.1:%d podman build --network=ns:%s \
							-v %s:/etc/ssl/cert.pem:ro,z -v %s:/usr/local/share/ca-certificates/proxy-ca.crt:ro,z -t <tag> .`,
					httpsProxyPort, httpsProxyPort, netnsPath, p.CertPEM, p.CertPEM)
				fmt.Println()
			}
			fmt.Printf("example usage:\n")
			fmt.Printf("curl: curl -x localhost:%d --cacert %s https://timeapi.io/api/time/current/zone?timeZone=Europe/Busingen\n", httpsProxyPort, p.CertPEM)
			fmt.Printf("go program: SSL_CERT_FILE=%s https_proxy=localhost:%d go run client.go\n", p.CertPEM, httpsProxyPort)
			fmt.Printf(`podman build: https_proxy=http://127.0.0.1:%d http_proxy=http://127.0.0.1:%d SSL_CERT_FILE=%s \
							podman build --network=pasta:--splice-only,-T,%d -v %s:/etc/ssl/cert.pem:ro,z \
							-v %s:/usr/local/share/ca-certificates/proxy-ca.crt:ro,z \
							--no-cache -t test-podman-build .`, httpsProxyPort, httpsProxyPort, p.CertPEM, httpsProxyPort, p.CertPEM, p.CertPEM)
			fmt.Println()
			fmt.Printf(`podman run: podman run --network=pasta:--splice-only,-T,%d -e http_proxy=http://127.0.0.1:%d -e https_proxy=http://127.0.0.1:%d \
							-v %s:/etc/ssl/cert.pem:ro,z \
							-v %s:/usr/local/share/ca-certificates/proxy-ca.crt:ro,z \
							-it test-podman-build `, httpsProxyPort, httpsProxyPort, httpsProxyPort, p.CertPEM, p.CertPEM)
			fmt.Println()
			fmt.Println("press [RETURN] to exit")
			input := bufio.NewScanner(os.Stdin)
			input.Scan()

			fmt.Println("The following requests have been made:")
			for _, se := range p.Statistics() {
				fmt.Printf("- %s\n", se.Entry)
			}
		},
	}
	proxyStartCmd.PersistentFlags().BoolVarP(&proxyOfflineMode, "offline", "o", proxyOfflineMode, "block access to non-cached resources")
	proxyStartCmd.PersistentFlags().BoolVar(&proxyStartNetns, "netns", false, "also listen in a private loopback-only network namespace for containers to join (run under podman unshare for podman)")

	proxyWipeCmd := &cobra.Command{
		Use:  "wipe",
		Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			dir := filepath.Join(dataDir, "proxy")
			p, err := dockerproxy.New(dir)
			if err != nil {
				panic(err)
			}
			err = p.WipeCache()
			if err != nil {
				panic(err)
			}

		},
	}

	proxyExportCacheCmd := &cobra.Command{
		Use:  "export",
		Args: cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			dir := filepath.Join(dataDir, "proxy", "cache")
			imageName := cacheImageName
			if len(args) > 0 {
				imageName = args[0]
			}
			img, err := exportCache(dir, imageName)
			if err != nil {
				panic(err)
			}

			fmt.Printf("image: %+v\n", img)
		},
	}
	proxyImportCacheCmd := &cobra.Command{
		Use:  "import",
		Args: cobra.RangeArgs(1, 2),
		Run: func(cmd *cobra.Command, args []string) {
			dir := filepath.Join(dataDir, "proxy", "cache")
			if len(args) > 1 {
				dir = args[1]
			}
			err := importCache(args[0], dir)
			if err != nil {
				panic(err)
			}
		},
	}

	lsJson := false
	proxyLsCmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := dockerproxy.New(proxyCacheDirFlag)
			if err != nil {
				return err
			}
			reqs, err := p.List()
			if err != nil {
				return err
			}

			if lsJson {
				js, err := json.Marshal(reqs)
				if err != nil {
					return err
				}

				fmt.Println(string(js))
			} else {
				for _, req := range reqs {
					fmt.Printf("%s %s (%s)\n", req.Method, req.URL, req.Dir)
				}
			}

			return nil
		},
	}

	proxyStartCmd.PersistentFlags().StringVarP(&proxyCacheDirFlag, "cache", "c", proxyCacheDirFlag, "set cache dir")
	proxyLsCmd.PersistentFlags().StringVarP(&proxyCacheDirFlag, "cache", "c", proxyCacheDirFlag, "set cache dir")
	proxyLsCmd.PersistentFlags().BoolVarP(&lsJson, "json", "j", false, "json output")

	proxyCmd.AddCommand(proxyStartCmd, proxyWipeCmd, proxyExportCacheCmd, proxyImportCacheCmd, proxyLsCmd)

	forceBuild := false
	dryBuild := false
	keepBuild := false
	targetArch := runtime.GOARCH
	buildCmd := &cobra.Command{
		Use:  "build <rootfs.yml> <pkg dir1/build.yml> <pkd dir2/build-k.yml> ...",
		Args: cobra.MinimumNArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			buildMultiRootfsYaml(args[0], args[1:], targetArch, forceBuild, dryBuild, keepBuild, proxyOfflineMode)
		},
	}
	dumpBuildInfoCmd := &cobra.Command{
		Use:  "dump-build <pkg dir>",
		Args: cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			pkgs := newPkgs(args, targetArch)
			for _, pkg := range pkgs {
				fmt.Printf("%s: %+v\n", pkg.imageName, pkg)
			}
		},
	}
	buildPkgCmd := &cobra.Command{
		Use:  "build-pkg <pkg name> <pkg dir1> <pkd dir2> ...",
		Args: cobra.MinimumNArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			buildMulti([]string{args[0]}, args[1:], targetArch, forceBuild, dryBuild, keepBuild, proxyOfflineMode)
		},
	}

	for _, cmd := range []*cobra.Command{buildCmd, buildPkgCmd} {
		cmd.PersistentFlags().BoolVarP(&forceBuild, "force", "f", false, "set force build")
		cmd.PersistentFlags().BoolVarP(&proxyOfflineMode, "offline", "o", false, "block access to non-cached resources")
		cmd.PersistentFlags().BoolVarP(&dryBuild, "dry", "d", false, "set dry build")
		cmd.PersistentFlags().BoolVarP(&keepBuild, "keep-going", "k", false, "keep going building")
		cmd.PersistentFlags().StringVarP(&targetArch, "target-arch", "t", runtime.GOARCH, "target architecture (amd64/arm64)")
	}
	dumpBuildInfoCmd.PersistentFlags().StringVarP(&targetArch, "target-arch", "t", runtime.GOARCH, "target architecture (amd64/arm64)")

	var quiet bool
	var all bool
	listImageCmd := &cobra.Command{
		Use:          "list",
		Aliases:      []string{"ls"},
		Short:        "List the images in the minilkt store",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		Run: func(cmd *cobra.Command, args []string) {
			imgs, err := listImages(all)
			if err != nil {
				panic(err)
			}
			if quiet {
				for _, img := range imgs {
					fmt.Printf("%s\n", img.ID)
				}
			} else {
				renderImages(os.Stdout, imageRows(imgs, time.Now()))
			}
		},
	}
	listImageCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "quiet")
	listImageCmd.PersistentFlags().BoolVarP(&all, "all", "a", false, "all")
	pushImageCmd := &cobra.Command{
		Use:          "push <id> <org> <name>",
		Aliases:      []string{},
		Short:        "push image to docker hub",
		Args:         cobra.ExactArgs(3),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return uploadImage(args[0], args[1], args[2])
		},
	}
	pullImageCmd := &cobra.Command{
		Use:          "pull <org> <name>",
		Aliases:      []string{},
		Short:        "push image to docker hub",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return downloadImage(args[0], args[1])
		},
	}

	wipeImageCmd := &cobra.Command{
		Use:   "wipe",
		Short: "wipe all images containers and layers",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			err := wipe()
			if err != nil {
				fmt.Printf("failed: %v\n", err)
			}
		},
	}
	wipeUnnamedImageCmd := &cobra.Command{
		Use:   "wipe-unnamed",
		Short: "wipe all unnamed images, layers",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			err := deleteUnnamedImages()
			if err != nil {
				fmt.Printf("failed: %v\n", err)
			}
		},
	}
	deleteImageCmd := &cobra.Command{
		Use:     "delete",
		Short:   "delete image",
		Aliases: []string{"del", "rm"},
		Args:    cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			err := deleteImage(args...)
			if err != nil {
				fmt.Printf("failed: %+v\n", err)
			}
		},
	}
	export2LktCacheCmd := &cobra.Command{
		Use:     "export-to-linuxkit",
		Short:   "export images to the linuxkit cache",
		Aliases: []string{"export2linukit", "e2l", "e2lk", "e2lkt", "export2lkt"},
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			err := exportAllToLinuxkitCache()
			if err != nil {
				panic(err)
			}
		},
	}

	imageCmd.AddCommand(wipeImageCmd, wipeUnnamedImageCmd, listImageCmd, deleteImageCmd, export2LktCacheCmd, pushImageCmd, pullImageCmd)

	rootCmd.AddCommand(proxyCmd, buildCmd, buildPkgCmd, dumpBuildInfoCmd, imageCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
