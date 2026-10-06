package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.podman.io/image/v5/docker/reference"
)

func images(t *testing.T, dockerfile string, args map[string]string) []string {
	t.Helper()
	got, err := dockerfileImages(strings.NewReader(dockerfile), args)
	if err != nil {
		t.Fatal(err)
	}
	return imageNames(got)
}

func imageNames(images []dockerfileImage) []string {
	var names []string
	for _, image := range images {
		names = append(names, image.name)
	}
	return names
}

func TestDockerfileImagesSingleFrom(t *testing.T) {
	got := images(t, "FROM ubuntu:26.04\nRUN true\n", nil)
	if want := []string{"ubuntu:26.04"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDockerfileImagesSkipsStagesAndScratch(t *testing.T) {
	got := images(t, `
FROM golang:1.25 AS build
RUN go build
FROM scratch AS final
COPY --from=build /a /a
FROM final
COPY --from=0 /b /b
COPY --from=build /c /c
`, nil)
	if want := []string{"golang:1.25"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDockerfileImagesIncludesCopyAndMountSources(t *testing.T) {
	got := images(t, `
FROM alpine:3.22
COPY --from=lfedge/eve-bpftrace:abc /x /x
RUN --mount=type=bind,from=docker.io/library/busybox:1.36,source=/,target=/mnt ls /mnt
RUN --mount=type=cache,target=/root/.cache true
`, nil)
	want := []string{"alpine:3.22", "lfedge/eve-bpftrace:abc", "docker.io/library/busybox:1.36"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

const argDockerfile = `
ARG BASE=ubuntu:26.04
ARG PLATFORM=generic
FROM --platform=${BUILDPLATFORM} ${BASE} AS generic
RUN true
FROM ${PLATFORM} AS build
ARG TOOLS=lfedge/eve-tools:1
COPY --from=${TOOLS} /t /t
`

func TestDockerfileImagesExpandsArgDefaults(t *testing.T) {
	got := images(t, argDockerfile, nil)
	if want := []string{"ubuntu:26.04", "lfedge/eve-tools:1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDockerfileImagesHonorsBuildArgs(t *testing.T) {
	got := images(t, argDockerfile, map[string]string{"BASE": "debian:13", "TOOLS": "lfedge/eve-tools:2"})
	if want := []string{"debian:13", "lfedge/eve-tools:2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDockerfileImagesDeduplicates(t *testing.T) {
	got := images(t, "FROM alpine:3.22 AS a\nFROM alpine:3.22 AS b\nCOPY --from=a /x /x\n", nil)
	if want := []string{"alpine:3.22"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDockerfileImagesMarksBuildPlatformImages(t *testing.T) {
	got, err := dockerfileImages(strings.NewReader(`
FROM --platform=$BUILDPLATFORM lfedge/eve-alpine:1 AS build
COPY --from=lfedge/eve-tools:1 /t /t
FROM --platform=${TARGETPLATFORM} lfedge/eve-fw:1 AS fw
FROM lfedge/eve-alpine:1 AS target
FROM lfedge/eve-debug:1
COPY --from=lfedge/eve-cross-compilers:1 /a /a
`), map[string]string{"TARGETPLATFORM": "linux/riscv64"})
	if err != nil {
		t.Fatal(err)
	}
	want := []dockerfileImage{
		{name: "lfedge/eve-alpine:1", buildPlatform: true},
		{name: "lfedge/eve-tools:1", buildPlatform: true},
		{name: "lfedge/eve-fw:1"},
		{name: "lfedge/eve-alpine:1"},
		{name: "lfedge/eve-debug:1"},
		{name: "lfedge/eve-cross-compilers:1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDockerfileImagesFailsOnUnresolvableBase(t *testing.T) {
	if _, err := dockerfileImages(strings.NewReader("ARG BASE\nFROM ${BASE}\n"), nil); err == nil {
		t.Fatal("expected an error for a FROM that resolves to nothing")
	}
}

func TestDockerfileImagesMissingFileFails(t *testing.T) {
	if _, err := dockerfileImagesFromPath(filepath.Join(t.TempDir(), "Dockerfile"), nil); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

func TestSplitImage(t *testing.T) {
	const digest = "sha256:a98704f718abdc31c2e51334e5d258dbaf595b3644aac70519c9fdf716df1bc6"
	for _, tc := range []struct{ ref, org, name, tag string }{
		{"lfedge/eve-alpine:1f744180283ffb4eabcc3862531aeacf1de886b3", "lfedge", "eve-alpine", "1f744180283ffb4eabcc3862531aeacf1de886b3"},
		{"lfedge/eve-alpine:1f744180283ffb4eabcc3862531aeacf1de886b3@" + digest, "lfedge", "eve-alpine", "1f744180283ffb4eabcc3862531aeacf1de886b3@" + digest},
		{"lfedge/eve-alpine@" + digest, "lfedge", "eve-alpine", "@" + digest},
		{"docker.io/lfedge/eve-alpine:dev", "lfedge", "eve-alpine", "dev"},
		{"alpine:3.22", "library", "alpine", "3.22"},
		{"alpine", "library", "alpine", ""},
		{"localhost:5000/eve-alpine:dev", "", "eve-alpine", "dev"},
	} {
		org, name, tag := splitImage(tc.ref)
		if org != tc.org || name != tc.name || tag != tc.tag {
			t.Errorf("splitImage(%q) = %q, %q, %q; want %q, %q, %q", tc.ref, org, name, tag, tc.org, tc.name, tc.tag)
		}
	}
}

func TestSplitImagePanicsOnInvalidReference(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected a panic for an invalid reference")
		}
	}()
	splitImage("UPPERCASE/not-allowed")
}

func TestDockerfileImagesForEVEPackages(t *testing.T) {
	dockerfiles, err := filepath.Glob("../../pkg/*/Dockerfile")
	if err != nil || len(dockerfiles) == 0 {
		t.Skip("not inside an EVE checkout")
	}
	for _, dockerfile := range dockerfiles {
		dir := filepath.Dir(dockerfile)
		var args map[string]string
		if b, err := parseBuildYAML(filepath.Join(dir, "build.yml")); err == nil {
			args = b.buildArgs()
		}
		got, err := dockerfileImagesFromPath(dockerfile, args)
		if err != nil {
			t.Errorf("%s: %v", dockerfile, err)
			continue
		}
		if len(got) == 0 {
			t.Errorf("%s: no images found", dockerfile)
		}
		for _, image := range got {
			if _, err := reference.ParseNormalizedNamed(image.name); err != nil {
				t.Errorf("%s: %q is not an image reference: %v", dockerfile, image.name, err)
			}
		}
	}
}

func TestDockerfileImagesForEVEAlpine(t *testing.T) {
	got, err := dockerfileImagesFromPath("../../pkg/alpine/Dockerfile", nil)
	if err != nil {
		t.Skip("not inside an EVE checkout")
	}
	// the pinned cache-build FROM keeps its tag; the dependency's FROM uses an
	// unset *_AUTO_TAG ARG, which leaves the name without a tag
	want := []string{
		"lfedge/eve-alpine:8c9af5568049068f10bc630065793c15d52fa931",
		"lfedge/eve-alpine-base",
	}
	if got := imageNames(got); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// pkg/fw selects its build stage through ARG PLATFORM, so the stage name must
// never surface as an image, whatever the platform.
func TestDockerfileImagesForEVEFirmwareSelectsStageByArg(t *testing.T) {
	for _, platform := range []string{"generic", "nvidia-jp5"} {
		got, err := dockerfileImagesFromPath("../../pkg/fw/Dockerfile", map[string]string{"PLATFORM": platform})
		if err != nil {
			t.Skip("not inside an EVE checkout")
		}
		names := imageNames(got)
		if len(names) == 0 {
			t.Fatalf("PLATFORM=%s: no images", platform)
		}
		for _, name := range names {
			if name != "lfedge/eve-alpine" {
				t.Fatalf("PLATFORM=%s: got %v, want only lfedge/eve-alpine", platform, names)
			}
		}
	}
}
