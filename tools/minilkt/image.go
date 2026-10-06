package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"go.podman.io/buildah"
	"go.podman.io/buildah/define"
	"go.podman.io/image/v5/docker"
	"go.podman.io/image/v5/manifest"
	istorage "go.podman.io/image/v5/storage"
	"go.podman.io/image/v5/types"
	"go.podman.io/storage"
	"go.podman.io/storage/pkg/unshare"
)

// uploadImage pushes the image ID from the minilkt store to
// docker.io/org/name, like `podman push ID docker.io/org/name`. Credentials
// come from the places podman looks: the containers auth.json files and
// ~/.docker/config.json.
func uploadImage(ID, org, name string) error {
	unshare.MaybeReexecUsingUserNamespace(false)

	dest, err := pushReference(org, name)
	if err != nil {
		return err
	}

	store, err := openStore()
	if err != nil {
		return err
	}
	defer func() { _, _ = store.Shutdown(false) }()

	sysCtx, err := registriesConf()
	if err != nil {
		return err
	}

	_, manifestDigest, err := buildah.Push(context.TODO(), ID, dest, buildah.PushOptions{
		Store:         store,
		SystemContext: sysCtx,
		ReportWriter:  os.Stdout,
	})
	if err != nil {
		return fmt.Errorf("pushing %s to %s failed: %w", ID, dest.DockerReference(), err)
	}
	fmt.Printf("pushed %s (%s)\n", dest.DockerReference(), manifestDigest)
	return nil
}

func downloadImage(org, name string) error {
	unshare.MaybeReexecUsingUserNamespace(false)

	dest, err := pushReference(org, name)
	if err != nil {
		return err
	}

	store, err := openStore()
	if err != nil {
		return err
	}
	defer func() { _, _ = store.Shutdown(false) }()

	sysCtx, err := registriesConf()
	if err != nil {
		return err
	}

	imageName := dest.DockerReference().String()
	manifestDigest, err := buildah.Pull(context.Background(), imageName, buildah.PullOptions{
		PullPolicy:    buildah.PullIfNewer,
		Store:         store,
		SystemContext: sysCtx,
		ReportWriter:  os.Stdout,
	})

	if err != nil {
		fmt.Printf("pull failed: %+v\n", err)
	} else {
		fmt.Printf("pulled %s\n", manifestDigest)
	}

	return nil
}

// pushReference returns the registry reference for docker.io/org/name; a name
// without a tag gets :latest, as podman push does.
func pushReference(org, name string) (types.ImageReference, error) {
	return docker.ParseReference("//docker.io/" + org + "/" + name)
}

// addImageAnnotations returns the ID of an image that is imageID plus the
// given labels, each "key=value" or "key" as in BuildOptions.Labels. Labels
// are part of the image config, which the ID is derived from, so they cannot
// be added in place: a copy on the same layers, with the same history and
// creation date, is committed and takes over the names of imageID. imageID is
// removed unless a container still uses it. The labels replace all minilkt
// labels of imageID; relabelling with the same labels again keeps the ID.
func addImageAnnotations(store storage.Store, sysCtx *types.SystemContext, imageID string, annotations []string) (string, error) {
	img, err := store.Image(imageID)
	if err != nil {
		return "", err
	}
	if len(img.Names) == 0 {
		return "", fmt.Errorf("image %s has no name the labelled copy could take over", img.ID)
	}

	dest, err := istorage.Transport.ParseStoreReference(store, img.Names[0])
	if err != nil {
		return "", err
	}
	format := define.OCIv1ImageManifest
	if blob, err := store.ImageBigData(img.ID, storage.ImageDigestBigDataKey); err == nil && manifest.GuessMIMEType(blob) == define.Dockerv2ImageManifest {
		format = define.Dockerv2ImageManifest
	}

	builder, err := buildah.NewBuilder(context.TODO(), store, buildah.BuilderOptions{
		FromImage:             img.ID,
		PullPolicy:            define.PullNever,
		SystemContext:         sysCtx,
		PreserveBaseImageAnns: true,
	})
	if err != nil {
		return "", fmt.Errorf("creating a working container from %s failed: %w", img.ID, err)
	}
	for key := range builder.Labels() {
		if isMinilktLabel(key) {
			builder.UnsetLabel(key)
		}
	}
	for _, annotation := range annotations {
		key, value, _ := strings.Cut(annotation, "=")
		builder.SetLabel(key, value)
	}
	// No history entry and the old creation date: the layer cache of builds
	// based on this image stays valid and the new ID only depends on the labels.
	newID, _, _, err := builder.Commit(context.TODO(), dest, buildah.CommitOptions{
		PreferredManifestType: format,
		SystemContext:         sysCtx,
		OmitLayerHistoryEntry: true,
		SourceDateEpoch:       &img.Created,
	})
	// The working container pins img, so it has to go before img can.
	if errDelete := builder.Delete(); err == nil {
		err = errDelete
	}
	if err != nil {
		return "", fmt.Errorf("adding labels to %s failed: %w", img.Names[0], err)
	}
	if newID == img.ID {
		return newID, nil
	}
	if len(img.Names) > 1 {
		if err := store.AddNames(newID, img.Names[1:]); err != nil {
			return "", err
		}
	}
	if _, err := store.DeleteImage(img.ID, true); err != nil && !errors.Is(err, storage.ErrImageUsedByContainer) {
		return "", fmt.Errorf("removing unlabelled image %s failed: %w", img.ID, err)
	}
	return newID, nil
}

// isMinilktLabel reports whether build sets the label itself: the dependency
// tags, whose value is part of the key, and the two image names.
func isMinilktLabel(key string) bool {
	return strings.HasPrefix(key, orgBuildArgPrefix) || key == lktNamePrefix || key == miniLktNamePrefix
}

// imageLabels reads the labels of the image's config, which both the OCI and
// the Docker image formats carry; podman inspect reports them as Labels.
func imageLabels(store storage.Store, id string) map[string]string {
	blob, err := store.ImageBigData(id, storage.ImageDigestBigDataKey)
	if err != nil {
		return nil
	}
	configDigest, ok := manifestConfigDigest(blob)
	if !ok {
		return nil
	}
	config, err := store.ImageBigData(id, configDigest)
	if err != nil {
		return nil
	}
	return configLabels(config)
}
