// Command wintun puts wintun.dll, the driver of Windows, and its licence into a
// folder. It is the file its makers published, unchanged: the hash is the one
// on wintun.net. docs/design.md says why it stays a file of its own.
//
//	go run ./tools/wintun <folder>
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	published = "https://www.wintun.net/builds/wintun-0.14.1.zip"
	itsHash   = "07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51"
	// tries and between: a build shouldn't fail because of one bad moment.
	tries   = 5
	between = 5 * time.Second
	// most is far more than the archive has.
	most = 16 << 20
)

// wanted are the files to take out of the archive, and their names after that.
var wanted = map[string]string{
	"wintun/bin/amd64/wintun.dll": "wintun.dll",
	"wintun/LICENSE.txt":          "wintun-LICENSE.txt",
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: wintun <folder>")
		os.Exit(2)
	}
	if err := get(published, itsHash, os.Args[1], between); err != nil {
		fmt.Fprintln(os.Stderr, "wintun:", err)
		os.Exit(1)
	}
}

// get puts the files into folder, if what is at source has this hash.
func get(source, hash, folder string, between time.Duration) error {
	archive, err := download(source)
	for try := 1; err != nil && try < tries; try++ {
		time.Sleep(between)
		archive, err = download(source)
	}
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(archive); hex.EncodeToString(sum[:]) != hash {
		return errors.New("this isn't the file that its makers published")
	}
	return unpack(archive, folder)
}

func download(source string) ([]byte, error) {
	client := http.Client{Timeout: time.Minute}
	answer, err := client.Get(source)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", source, answer.Status)
	}
	return io.ReadAll(io.LimitReader(answer.Body, most))
}

func unpack(archive []byte, folder string) error {
	files, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	for from, name := range wanted {
		content, err := read(files, from)
		if err != nil {
			return fmt.Errorf("%s: %w", from, err)
		}
		if err := os.WriteFile(filepath.Join(folder, name), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func read(files *zip.Reader, name string) ([]byte, error) {
	file, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}
