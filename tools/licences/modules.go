package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// target is a package as it is built for one platform.
type target struct{ os, arch, pkg string }

// parseTarget reads "os/arch=package".
func parseTarget(value string) (target, error) {
	platform, pkg, ok := strings.Cut(value, "=")
	goos, goarch, both := strings.Cut(platform, "/")
	if !ok || !both || pkg == "" {
		return target{}, fmt.Errorf("%q is not os/arch=package", value)
	}
	return target{goos, goarch, pkg}, nil
}

// module is one module that a target links, with the licence files that
// cover the packages it links from it.
type module struct {
	path, version string
	files         map[string]string // path below the module: content
	platforms     map[string]bool
}

type goPackage struct {
	Dir    string
	Module *struct {
		Path, Version, Dir string
		Main               bool
	}
}

var licenceFile = regexp.MustCompile(`(?i)^(un)?licen[cs]e|^copying|^notice`)

// collect adds the modules that t really links to all.
func collect(t target, tags string, all map[string]*module) error {
	command := exec.Command("go", "list", "-deps", "-tags", tags, "-json=Dir,Module", t.pkg)
	command.Env = append(os.Environ(), "GOOS="+t.os, "GOARCH="+t.arch, "CGO_ENABLED=1")
	var problems bytes.Buffer
	command.Stderr = &problems
	output, err := command.Output()
	if err != nil {
		return fmt.Errorf("%s/%s: %w: %s", t.os, t.arch, err, problems.String())
	}
	for decoder := json.NewDecoder(bytes.NewReader(output)); ; {
		var pkg goPackage
		if err := decoder.Decode(&pkg); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if pkg.Module == nil || pkg.Module.Main {
			continue
		}
		found := all[pkg.Module.Path]
		if found == nil {
			found = &module{path: pkg.Module.Path, version: pkg.Module.Version,
				files: map[string]string{}, platforms: map[string]bool{}}
			all[pkg.Module.Path] = found
		}
		found.platforms[t.os] = true
		if err := found.addFiles(pkg.Module.Dir, pkg.Dir); err != nil {
			return err
		}
	}
}

// addFiles reads the licence files from the package's folder up to the
// module's, as a folder can carry a licence of its own.
func (m *module) addFiles(root, dir string) error {
	for {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || !licenceFile.MatchString(entry.Name()) || strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			below, _ := filepath.Rel(root, path)
			m.files[filepath.ToSlash(below)] = string(content)
		}
		parent := filepath.Dir(dir)
		if dir == root || len(parent) < len(root) {
			return nil
		}
		dir = parent
	}
}

// licences names all licences of m's files, sorted.
func (m *module) licences() []string {
	seen := map[string]bool{}
	for _, content := range m.files {
		for _, name := range classify(content) {
			seen[name] = true
		}
	}
	return sorted(seen)
}

func sorted[V any](set map[string]V) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
