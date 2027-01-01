package inputs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// outside is what Compute knows of the paths of `record.outside`.
type outside struct {
	// states holds, for each path, what is hashed of it.
	states []string
	// names are the paths as written, "~" expanded, and what they resolve to.
	names map[string]bool
	// unknown says why a path cannot be hashed, or is empty.
	unknown string
}

// outsidePaths reads the state of each path. Errors and reasons name a path as
// written, never what it expands or links to.
func outsidePaths(root string, written []string) (outside, error) {
	o := outside{names: map[string]bool{}}
	for _, w := range written {
		path := w
		if w == "~" || strings.HasPrefix(w, "~/") {
			home, err := os.UserHomeDir()
			if err != nil || !filepath.IsAbs(home) {
				return o, fmt.Errorf("record outside path %q: the home directory is unknown", w)
			}
			path = filepath.Join(home, w[1:])
		}
		if !filepath.IsAbs(path) {
			return o, fmt.Errorf("record outside path %q is not absolute", w)
		}
		path = filepath.Clean(path)
		// The names that CheckLog looks up: see there.
		for _, name := range []string{path, filepath.Join(resolve(filepath.Dir(path)), filepath.Base(path)), resolve(path)} {
			if within(name, root) {
				return o, fmt.Errorf("record outside path %q is inside the repository: use record.files", w)
			}
			o.names[name] = true
		}
		state, err := pathState(path)
		if err != nil {
			o.unknown = fmt.Sprintf("%s %v", w, errUnknown)
		}
		o.states = append(o.states, state)
	}
	return o, nil
}

// pathState is the content of a regular file, or that path is a directory or
// does not exist.
func pathState(path string) (string, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return missing, nil
	case err != nil:
		return "", err
	case info.IsDir():
		return "directory", nil
	case !info.Mode().IsRegular():
		return "", errUnknown
	}
	return contentSum(path, info)
}
