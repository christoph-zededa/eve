package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	imgspecv1 "github.com/opencontainers/image-spec/specs-go/v1"
)

func TestStampLayerIDs(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("LINUXKIT_CACHE", cache)
	if err := os.MkdirAll(filepath.Join(cache, "blobs", "sha256"), 0o755); err != nil {
		t.Fatal(err)
	}
	layer := func(names ...string) imgspecv1.Descriptor {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(zw)
		for _, name := range names {
			if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644}); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		d, err := putLinuxkitBlob(imgspecv1.MediaTypeImageLayerGzip, buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	lower, upper := layer("./a", "b", "dir/c", "gone"), layer("b", ".wh.gone", "dir/d")
	layerOf, err := layerOfFiles([]imgspecv1.Descriptor{lower, upper})
	if err != nil {
		t.Fatal(err)
	}
	statement := `{"predicateType":"https://spdx.dev/Document","predicate":{"files":[` +
		`{"fileName":"a"},{"fileName":"b"},{"fileName":"dir/c"},{"fileName":"dir/d"},` +
		`{"fileName":"gone"},{"fileName":"unknown"},{"fileName":"a","comment":"kept"}]}}`
	out, err := stampLayerIDs([]byte(statement), layerOf)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Predicate struct {
			Files []struct {
				Comment string `json:"comment"`
			} `json:"files"`
		} `json:"predicate"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	// the topmost layer holding a file wins, a whiteout does not hide the file below it
	want := []string{
		"layerID: " + lower.Digest.String(), "layerID: " + upper.Digest.String(),
		"layerID: " + lower.Digest.String(), "layerID: " + upper.Digest.String(),
		"layerID: " + lower.Digest.String(), "", "kept",
	}
	for i, f := range got.Predicate.Files {
		if f.Comment != want[i] {
			t.Errorf("file %d: comment %q, want %q", i, f.Comment, want[i])
		}
	}
}
