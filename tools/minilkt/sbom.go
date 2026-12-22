package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/opencontainers/go-digest"
	imgspecv1 "github.com/opencontainers/image-spec/specs-go/v1"
	specs "github.com/opencontainers/runtime-spec/specs-go"
	"go.podman.io/buildah"
	"go.podman.io/buildah/define"
	"go.podman.io/image/v5/manifest"
	"go.podman.io/image/v5/pkg/compression"
	"go.podman.io/image/v5/types"
	"go.podman.io/storage"
)

// sbomScanner is SBOM_SCANNER of the top-level Makefile, the image linuxkit
// pkg build has BuildKit generate the SBOM of each package with.
const sbomScanner = "docker.io/docker/buildkit-syft-scanner:1.12.0@sha256:ae4f3b554449e7e25548e7d8ccc029d17357348e30c6e3df01b92bc93654d6a9"

// sbomDir returns the directory holding the in-toto statements that
// sbomScanner writes for the root filesystem of image, run with the mounts and
// environment of BuildKit's SBOM generator protocol, as linuxkit pkg build
// --sbom-scanner has BuildKit do. The directory is named after the top layer
// of image, so the scanner runs once per root filesystem and relabelled copies
// of the image find the result too.
func sbomDir(ctx context.Context, store storage.Store, image string, sysCtx *types.SystemContext) (string, error) {
	img, err := store.Image(image)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(store.GraphRoot(), "minilkt-sbom", img.TopLayer)
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		return dir, err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return "", err
	}
	out, err := os.MkdirTemp(filepath.Dir(dir), img.TopLayer+".")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(out) }()
	// the scanner only reads the root filesystem, so it runs natively
	hostCtx := *sysCtx
	hostCtx.ArchitectureChoice, hostCtx.VariantChoice = "", ""
	builder, err := buildah.NewBuilder(ctx, store, buildah.BuilderOptions{
		FromImage:     sbomScanner,
		PullPolicy:    define.PullIfMissing,
		SystemContext: &hostCtx,
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = builder.Delete() }()
	rootfs, err := store.MountImage(img.ID, nil, builder.MountLabel)
	if err != nil {
		return "", err
	}
	err = builder.Run(append(builder.Entrypoint(), builder.Cmd()...), buildah.RunOptions{
		Args: []string{"--root", filepath.Join(dataDir, "crun")},
		Env:  []string{"BUILDKIT_SCAN_SOURCE=/run/src/core/sbom", "BUILDKIT_SCAN_DESTINATION=/run/out/"},
		Mounts: []specs.Mount{
			{Destination: "/run/src/core/sbom", Type: "bind", Source: rootfs, Options: []string{"rbind", "ro"}},
			{Destination: "/run/out", Type: "bind", Source: out, Options: []string{"rbind", "z"}},
		},
		ExternalImageMounts: []string{img.ID},
		ConfigureNetwork:    define.NetworkDisabled,
		// a builder starts without capabilities; syft has to read files root does not own
		AddCapabilities: []string{"CAP_DAC_OVERRIDE"},
	})
	if err != nil {
		return "", err
	}
	return dir, os.Rename(out, dir)
}

// sbomAttestation stores the statements of sbomDir as an attestation manifest
// in the linuxkit cache, with the layer of each file in its comment as
// BuildKit's exporter writes it. It returns the index entry that linuxkit
// build finds the SBOM of the image with manifest imageDigest and layers
// imageLayers by.
func sbomAttestation(ctx context.Context, store storage.Store, image string, imageDigest digest.Digest, imageLayers []imgspecv1.Descriptor, sysCtx *types.SystemContext) (imgspecv1.Descriptor, error) {
	dir, err := sbomDir(ctx, store, image, sysCtx)
	if err != nil {
		return imgspecv1.Descriptor{}, err
	}
	statements, err := os.ReadDir(dir)
	if err != nil {
		return imgspecv1.Descriptor{}, err
	}
	layerOf, err := layerOfFiles(imageLayers)
	if err != nil {
		return imgspecv1.Descriptor{}, err
	}
	var layers []imgspecv1.Descriptor
	var diffIDs []digest.Digest
	for _, s := range statements {
		data, err := os.ReadFile(filepath.Join(dir, s.Name()))
		if err != nil {
			return imgspecv1.Descriptor{}, err
		}
		var statement struct {
			PredicateType string `json:"predicateType"`
		}
		if err := json.Unmarshal(data, &statement); err != nil {
			return imgspecv1.Descriptor{}, fmt.Errorf("scanner output %s: %w", s.Name(), err)
		}
		if data, err = stampLayerIDs(data, layerOf); err != nil {
			return imgspecv1.Descriptor{}, fmt.Errorf("scanner output %s: %w", s.Name(), err)
		}
		layer, err := putLinuxkitBlob("application/vnd.in-toto+json", data)
		if err != nil {
			return imgspecv1.Descriptor{}, err
		}
		layer.Annotations = map[string]string{"in-toto.io/predicate-type": statement.PredicateType}
		layers = append(layers, layer)
		diffIDs = append(diffIDs, layer.Digest)
	}
	unknown := imgspecv1.Platform{Architecture: "unknown", OS: "unknown"}
	config, err := json.Marshal(imgspecv1.Image{
		Platform: unknown,
		RootFS:   imgspecv1.RootFS{Type: "layers", DiffIDs: diffIDs},
	})
	if err != nil {
		return imgspecv1.Descriptor{}, err
	}
	configDesc, err := putLinuxkitBlob(imgspecv1.MediaTypeImageConfig, config)
	if err != nil {
		return imgspecv1.Descriptor{}, err
	}
	man, err := manifest.OCI1FromComponents(configDesc, layers).Serialize()
	if err != nil {
		return imgspecv1.Descriptor{}, err
	}
	desc, err := putLinuxkitBlob(imgspecv1.MediaTypeImageManifest, man)
	if err != nil {
		return imgspecv1.Descriptor{}, err
	}
	desc.Platform = &unknown
	desc.Annotations = map[string]string{
		"vnd.docker.reference.type":   "attestation-manifest",
		"vnd.docker.reference.digest": imageDigest.String(),
	}
	return desc, nil
}

// linuxkitBlobPath returns where the linuxkit cache keeps the blob d.
func linuxkitBlobPath(d digest.Digest) string {
	return filepath.Join(linuxkitCacheDir(), "blobs", d.Algorithm().String(), d.Encoded())
}

// putLinuxkitBlob stores data as a blob of the linuxkit cache.
func putLinuxkitBlob(mediaType string, data []byte) (imgspecv1.Descriptor, error) {
	d := digest.FromBytes(data)
	return imgspecv1.Descriptor{MediaType: mediaType, Digest: d, Size: int64(len(data))}, os.WriteFile(linuxkitBlobPath(d), data, 0o644)
}

// layerOfFiles maps every path in layers to the topmost layer holding it, the
// way BuildKit's exporter finds the layer of a file of the SBOMs it attests.
func layerOfFiles(layers []imgspecv1.Descriptor) (map[string]digest.Digest, error) {
	layerOf := map[string]digest.Digest{}
	for _, l := range layers {
		if err := addLayerFiles(layerOf, l.Digest); err != nil {
			return nil, err
		}
	}
	return layerOf, nil
}

// addLayerFiles sets the layer of every path in the layer blob d to d. A
// whiteout holds no file.
func addLayerFiles(layerOf map[string]digest.Digest, d digest.Digest) error {
	f, err := os.Open(linuxkitBlobPath(d))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	r, _, err := compression.AutoDecompress(f)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if p := path.Join("/", h.Name); !strings.HasPrefix(path.Base(p), ".wh.") {
			layerOf[p] = d
		}
	}
}

// stampLayerIDs sets the comment of each file of the SPDX document in the
// in-toto statement that has none to the layer holding the file, like
// BuildKit's exporter does for the SBOMs it attests.
func stampLayerIDs(statement []byte, layerOf map[string]digest.Digest) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(statement))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	predicate, _ := doc["predicate"].(map[string]any)
	files, _ := predicate["files"].([]any)
	for _, f := range files {
		file, _ := f.(map[string]any)
		name, _ := file["fileName"].(string)
		comment, _ := file["comment"].(string)
		if layer, ok := layerOf[path.Join("/", name)]; ok && comment == "" && file != nil {
			file["comment"] = "layerID: " + layer.String()
		}
	}
	return json.Marshal(doc)
}
