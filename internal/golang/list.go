// Package golang lists and tests Go packages.
package golang

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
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

// List returns the import paths matching the patterns, sorted. Every pattern
// must match a package. Packages that do not build are included so that testing
// them fails.
func List(dir string, patterns []string, stderr io.Writer) ([]string, error) {
	cmd := exec.Command("go", append([]string{"list", "-e", "-json=ImportPath,Match,Error,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,IgnoredGoFiles,InvalidGoFiles"}, patterns...)...)
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var names, reasons []string
	matched := map[string]bool{}
	for dec := json.NewDecoder(&stdout); ; {
		var pkg struct {
			ImportPath string
			Match      []string
			Error      *struct{ Err string }

			GoFiles, CgoFiles, TestGoFiles, XTestGoFiles, IgnoredGoFiles, InvalidGoFiles []string
		}
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		files := len(pkg.GoFiles) + len(pkg.CgoFiles) + len(pkg.TestGoFiles) +
			len(pkg.XTestGoFiles) + len(pkg.IgnoredGoFiles) + len(pkg.InvalidGoFiles)
		// With -e, a pattern without a package is reported as a broken one.
		if pkg.Error != nil && files == 0 {
			reasons = append(reasons, strings.TrimSpace(pkg.Error.Err))
			continue
		}
		names = append(names, pkg.ImportPath)
		for _, m := range pkg.Match {
			matched[m] = true
		}
	}
	var unmatched []string
	for _, p := range patterns {
		if !matched[cleanPattern(p)] {
			unmatched = append(unmatched, p)
		}
	}
	if len(unmatched) > 0 {
		msg := "no packages match " + strings.Join(unmatched, ", ")
		if len(reasons) > 0 {
			msg += ": " + strings.Join(reasons, "; ")
		}
		return nil, errors.New(msg)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// cleanPattern spells a pattern the way `go list` reports it in Match.
func cleanPattern(p string) string {
	switch {
	case filepath.IsAbs(p):
		return filepath.Clean(p)
	case strings.HasPrefix(p, "./"):
		if p = "./" + path.Clean(p); p == "./." {
			return "."
		}
		return p
	}
	return path.Clean(p)
}
