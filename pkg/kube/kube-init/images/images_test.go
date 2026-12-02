// Copyright (c) 2026 Zededa, Inc.
// SPDX-License-Identifier: Apache-2.0

package images

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpstreamImageFullRef(t *testing.T) {
	img := UpstreamImage{Name: "docker.io/library/alpine", Tag: "3.21"}
	if got := img.FullRef(); got != "docker.io/library/alpine:3.21" {
		t.Errorf("FullRef = %q, want %q", got, "docker.io/library/alpine:3.21")
	}
}

// TestUpstreamImagesCatalogShape guards against accidental drift:
// every entry must have non-empty Tarball / Name / Tag fields, the
// tarball must live under /images/, and the Name must look like a
// fully-qualified registry/repo (contains "/", does not contain ":").
//
// A regression here usually indicates a typo in a one-line catalog
// edit; cheap to catch at build time.
func TestUpstreamImagesCatalogShape(t *testing.T) {
	if len(UpstreamImages) == 0 {
		t.Fatal("UpstreamImages catalog is empty")
	}
	seen := make(map[string]bool, len(UpstreamImages))
	for i, img := range UpstreamImages {
		if img.Tarball == "" || img.Name == "" || img.Tag == "" {
			t.Errorf("UpstreamImages[%d] %+v: empty field", i, img)
			continue
		}
		if !strings.HasPrefix(img.Tarball, "/images/") {
			t.Errorf("UpstreamImages[%d] Tarball = %q, want /images/ prefix",
				i, img.Tarball)
		}
		if !strings.HasSuffix(img.Tarball, ".tar") {
			t.Errorf("UpstreamImages[%d] Tarball = %q, want .tar suffix",
				i, img.Tarball)
		}
		if !strings.Contains(img.Name, "/") {
			t.Errorf("UpstreamImages[%d] Name = %q, want registry/repo form",
				i, img.Name)
		}
		if strings.Contains(img.Name, ":") {
			t.Errorf("UpstreamImages[%d] Name = %q must not contain ':' (tag goes in Tag)",
				i, img.Name)
		}
		// Catalog should not list the same image:tag twice.
		ref := img.FullRef()
		if seen[ref] {
			t.Errorf("UpstreamImages[%d]: duplicate image ref %q", i, ref)
		}
		seen[ref] = true
	}
}

func TestParseImageRef(t *testing.T) {
	for _, tc := range []struct {
		ref, name, tag string
		wantErr        bool
	}{
		{ref: "docker.io/lfedge/eve-kubevirt-virt-launcher:v1.7.3-0123456789ab",
			name: "docker.io/lfedge/eve-kubevirt-virt-launcher", tag: "v1.7.3-0123456789ab"},
		{ref: "localhost:5000/launcher:t1", name: "localhost:5000/launcher", tag: "t1"},
		{ref: "", wantErr: true},
		{ref: "launcher", wantErr: true},
		{ref: "launcher:", wantErr: true},
		{ref: ":t1", wantErr: true},
		{ref: "localhost:5000/launcher", wantErr: true},
		{ref: "docker.io/lfedge/launcher@sha256:0123", wantErr: true},
		{ref: "docker.io/lfedge/launcher:t1 t2", wantErr: true},
	} {
		name, tag, err := parseImageRef(tc.ref)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseImageRef(%q) = %q, %q, want an error", tc.ref, name, tag)
			}
			continue
		}
		if err != nil || name != tc.name || tag != tc.tag {
			t.Errorf("parseImageRef(%q) = %q, %q, %v, want %q, %q",
				tc.ref, name, tag, err, tc.name, tc.tag)
		}
	}
}

func TestReadImageRef(t *testing.T) {
	dir := t.TempDir()
	const ref = "docker.io/lfedge/eve-kubevirt-virt-launcher:v1.7.3-0123456789ab"

	good := filepath.Join(dir, "good.ref")
	if err := os.WriteFile(good, []byte(ref+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadImageRef(good); err != nil || got != ref {
		t.Errorf("ReadImageRef(good) = %q, %v, want %q", got, err, ref)
	}

	if _, err := ReadImageRef(filepath.Join(dir, "missing.ref")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ReadImageRef(missing) error = %v, want os.ErrNotExist", err)
	}

	bad := filepath.Join(dir, "bad.ref")
	if err := os.WriteFile(bad, []byte("not a reference\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadImageRef(bad); err == nil {
		t.Errorf("ReadImageRef(bad) = %q, want an error", got)
	}
}

// TestCatalogLeavesLauncherTarball guards the launcher archive: it
// carries EVE's own virt-launcher under the name in LauncherRefFile,
// so no catalog entry may claim the tarball or quay's launcher.
func TestCatalogLeavesLauncherTarball(t *testing.T) {
	for i, img := range UpstreamImages {
		if img.Tarball == LauncherTarball {
			t.Errorf("UpstreamImages[%d] %+v uses %s", i, img, LauncherTarball)
		}
		if img.Name == "quay.io/kubevirt/virt-launcher" {
			t.Errorf("UpstreamImages[%d] %+v still imports quay's virt-launcher", i, img)
		}
	}
}
