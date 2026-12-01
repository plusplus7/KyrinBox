package qqmark

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndServeSyntheticMark(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 230, 48))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	h, err := load(path, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("reject symlink to valid image", func(t *testing.T) {
		link := filepath.Join(filepath.Dir(path), "link.png")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		if _, err := load(link, hex.EncodeToString(sum[:])); err == nil {
			t.Fatal("symlink to valid image accepted")
		}
	})
	// The handler serves the validated bytes, independent of later file changes.
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", Path, 200},
		{"HEAD", Path, 200},
		{"POST", Path, 405},
		{"GET", Path + "?x=1", 400},
		{"GET", Path + "/other", 404},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Fatalf("%s %s: got %d", tc.method, tc.path, w.Code)
		}
		if tc.status == 200 {
			if w.Header().Get("Content-Type") != "image/png" ||
				w.Header().Get("X-Content-Type-Options") != "nosniff" ||
				w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("unexpected image headers")
			}
			if tc.method == "GET" && !bytes.Equal(w.Body.Bytes(), buf.Bytes()) ||
				tc.method == "HEAD" && w.Body.Len() != 0 {
				t.Fatal("unexpected image response")
			}
		}
	}
	if _, err := load(path, hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("changed bytes accepted")
	}
}

func TestLoadRejectsNonRegularAndWrongDimensions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wrong.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	for _, invalid := range []string{path, dir, filepath.Join(dir, "missing"), "https://asset.test/image.png"} {
		if _, err := load(invalid, hex.EncodeToString(sum[:])); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
