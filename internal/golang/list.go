// Package golang lists and tests Go packages.
package golang

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// ModuleDir resolves dir inside the repository at root, following symlinks.
func ModuleDir(root, dir string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(realRoot, dir))
	if err != nil {
		return "", fmt.Errorf("dir %q: %w", dir, err)
	}
	rel, err := filepath.Rel(realRoot, full)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("dir %q points outside the repository", dir)
	}
	return full, nil
}

// List returns the import paths matching the patterns, sorted. Packages that
// do not build are included so that testing them fails.
func List(dir string, patterns []string, stderr io.Writer) ([]string, error) {
	cmd := exec.Command("go", append([]string{"list", "-e", "-json=ImportPath,Dir,Error"}, patterns...)...)
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var names []string
	for dec := json.NewDecoder(&stdout); ; {
		var pkg struct {
			ImportPath string
			Dir        string
			Error      *struct{ Err string }
		}
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		if pkg.Dir == "" && pkg.Error != nil {
			return nil, fmt.Errorf("go list: %s", strings.TrimSpace(pkg.Error.Err))
		}
		names = append(names, pkg.ImportPath)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no packages match %s", strings.Join(patterns, " "))
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
