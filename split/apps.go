package split

import (
	"path/filepath"
	"strings"
)

// Apps is a set of programs, given by name, by path or by the folder they
// are in.
type Apps struct {
	windows      bool
	names, paths map[string]struct{}
	folders      []string
	separator    string
}

// NewApps makes the set of the programs that apps lists. On Windows names and
// paths fit without regard to case, and ".exe" may be left out of a name.
// isFolder tells whether a path is one.
func NewApps(apps []string, windows bool, isFolder func(path string) bool) *Apps {
	set := &Apps{windows: windows, names: map[string]struct{}{}, paths: map[string]struct{}{}, separator: "/"}
	if windows {
		set.separator = `\`
	}
	for _, app := range apps {
		app = strings.TrimSpace(app)
		if !strings.ContainsAny(app, `/\`) {
			if app != "" {
				set.names[set.plain(app)] = struct{}{}
			}
			continue
		}
		path := strings.TrimRight(set.plain(app), set.separator)
		switch {
		case path == "":
		case isFolder(path):
			set.folders = append(set.folders, path+set.separator)
		default:
			set.paths[path] = struct{}{}
			// A program is known by its real place, which a link hides.
			if real, err := filepath.EvalSymlinks(path); err == nil {
				set.paths[set.plain(real)] = struct{}{}
			}
		}
	}
	return set
}

// plain is a name or path in the one form that is compared.
func (a *Apps) plain(app string) string {
	if a.windows {
		return strings.ToLower(strings.ReplaceAll(app, "/", `\`))
	}
	return app
}

// Contains tells whether the program at path is in the set. An unknown one,
// "", never is.
func (a *Apps) Contains(path string) bool {
	path = a.plain(path)
	if path == "" {
		return false
	}
	if _, found := a.paths[path]; found {
		return true
	}
	name := path[strings.LastIndex(path, a.separator)+1:]
	if _, found := a.names[name]; found {
		return true
	}
	if _, found := a.names[strings.TrimSuffix(name, ".exe")]; found && a.windows {
		return true
	}
	for _, folder := range a.folders {
		if strings.HasPrefix(path, folder) {
			return true
		}
	}
	return false
}
