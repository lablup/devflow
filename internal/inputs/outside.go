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
	states []outsideState
	// names maps the paths as written, "~" expanded, and what they resolve to
	// onto their state when they were hashed.
	names map[string]string
	// unknown says why a path cannot be hashed, or is empty.
	unknown string
}

// outsideState is what is hashed of one path.
type outsideState struct {
	// state is directory, missing or the digest of a file.
	state string
	// target is where links lead, or empty if the path goes through none.
	target string
}

// directory is the state of a directory.
const directory = "directory"

// outsidePaths reads the state of each path. Errors and reasons name a path as
// written, never what it expands or links to.
func outsidePaths(root string, written []string) (outside, error) {
	o := outside{names: map[string]string{}}
	home, homeErr := os.UserHomeDir()
	homeKnown := homeErr == nil && filepath.IsAbs(home)
	// shorten writes a path below the home directory with "~", so that the hash
	// does not depend on where that is.
	shorten := func(path string) string {
		if !homeKnown {
			return path
		}
		for _, dir := range []string{filepath.Clean(home), resolve(home)} {
			if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
				return filepath.Join("~", rel)
			}
		}
		return path
	}
	for _, w := range written {
		path := w
		if w == "~" || strings.HasPrefix(w, "~/") {
			if !homeKnown {
				return o, fmt.Errorf("record outside path %q: the home directory is unknown", w)
			}
			path = filepath.Join(home, w[1:])
		}
		if !filepath.IsAbs(path) {
			return o, fmt.Errorf("record outside path %q is not absolute", w)
		}
		path = filepath.Clean(path)
		state, err := pathState(path)
		if err != nil {
			o.unknown = fmt.Sprintf("%s %v", w, errUnknown)
		}
		target := shorten(resolve(path))
		if target == shorten(path) {
			target = ""
		}
		o.states = append(o.states, outsideState{state: state, target: target})
		// The names that CheckLog looks up: see there.
		for _, name := range []string{path, filepath.Join(resolve(filepath.Dir(path)), filepath.Base(path)), resolve(path)} {
			if within(name, root) {
				return o, fmt.Errorf("record outside path %q is inside the repository: use record.files", w)
			}
			o.names[name] = state
		}
	}
	return o, nil
}

// pathState is the content of a regular file, or that path is a directory or
// does not exist. A link that leads nowhere is an error.
func pathState(path string) (string, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !brokenLink(path):
		return missing, nil
	case err != nil:
		return "", err
	case info.IsDir():
		return directory, nil
	case !info.Mode().IsRegular():
		return "", errUnknown
	}
	return contentSum(path, info)
}

// brokenLink reports whether path, which does not exist, is or goes through a
// link that leads nowhere.
func brokenLink(path string) bool {
	for {
		info, err := os.Lstat(path)
		if err == nil {
			if info.Mode()&fs.ModeSymlink == 0 {
				return false
			}
			_, err = os.Stat(path)
			return err != nil
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}
