package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// packed is an archive with these files, and its hash.
func packed(t *testing.T, names ...string) (archive []byte, hash string) {
	t.Helper()
	var buffer bytes.Buffer
	to := zip.NewWriter(&buffer)
	for _, name := range names {
		file, err := to.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		file.Write([]byte("content of " + name))
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buffer.Bytes())
	return buffer.Bytes(), hex.EncodeToString(sum[:])
}

func TestGet(t *testing.T) {
	const library, licence = "wintun/bin/amd64/wintun.dll", "wintun/LICENSE.txt"
	whole, hash := packed(t, "wintun/bin/arm64/wintun.dll", library, licence)
	partly, hashOfPartly := packed(t, licence)
	for _, given := range []struct {
		what, hash string
		archive    []byte
		failures   int
		fine       bool
	}{
		{"the file", hash, whole, 0, true},
		{"after some bad moments", hash, whole, tries - 1, true},
		{"never there", hash, whole, tries, false},
		{"another file", hash, append([]byte("x"), whole...), 0, false},
		{"without the library", hashOfPartly, partly, 0, false},
	} {
		t.Run(given.what, func(t *testing.T) {
			asked := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if asked++; asked <= given.failures {
					w.WriteHeader(http.StatusBadGateway)
					return
				}
				w.Write(given.archive)
			}))
			defer server.Close()
			folder := filepath.Join(t.TempDir(), "new")
			if err := get(server.URL, given.hash, folder, 0); (err == nil) != given.fine {
				t.Fatalf("got %v", err)
			}
			got, _ := os.ReadFile(filepath.Join(folder, "wintun.dll"))
			if want := "content of " + library; given.fine != (string(got) == want) {
				t.Errorf("the library is %q", got)
			}
		})
	}
}
