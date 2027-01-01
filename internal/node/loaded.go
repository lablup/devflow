// Package node runs the commands and the Vitest tests of a node check.
package node

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/lablup/devflow/internal/scope"
)

var (
	configName = regexp.MustCompile(`^(vite|vitest)(\.[\w-]+)*\.(config|workspace|projects)(\.[\w-]+)*\.([cm]?[jt]s|json)$`)
	quoted     = regexp.MustCompile("'[^'\n]*'|\"[^\"\n]*\"|`[^`\n]*`")
)

var extensions = []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts"}

// compiled maps the extension that an import may name to those of the
// TypeScript sources it then means, as Vite resolves it.
var compiled = map[string][]string{
	".js":  {".ts", ".tsx"},
	".jsx": {".tsx"},
	".mjs": {".mts"},
	".cjs": {".cts"},
}

// Loaded returns the files that the Vite and Vitest configurations of dir name,
// and those that these name in turn, relative to root with slashes. Vitest does
// not follow them from the tests. args are the Vitest arguments, which may name
// a configuration.
//
// Every string literal that names a file counts: too many files only run more
// tests. A path that the code computes is not seen.
func Loaded(root, dir string, args []string) (map[string]bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var queue []string
	for _, entry := range entries {
		if configName.MatchString(entry.Name()) {
			queue = append(queue, filepath.Join(dir, entry.Name()))
		}
	}
	for _, arg := range args {
		if _, value, ok := strings.Cut(arg, "="); ok {
			arg = value
		}
		if file, ok := resolve(dir, arg); ok {
			queue = append(queue, file)
		}
	}
	loaded := map[string]bool{}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		rel, err := filepath.Rel(root, file)
		if err != nil || !filepath.IsLocal(rel) || loaded[filepath.ToSlash(rel)] {
			continue
		}
		loaded[filepath.ToSlash(rel)] = true
		if !scope.IsSource(filepath.ToSlash(rel)) {
			continue
		}
		data, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, literal := range quoted.FindAllString(string(data), -1) {
			for _, base := range slices.Compact([]string{filepath.Dir(file), dir}) {
				if next, ok := resolve(base, literal[1:len(literal)-1]); ok {
					queue = append(queue, next)
				}
			}
		}
	}
	return loaded, nil
}

// resolve finds the file that name means in base, as an import would. Only a
// relative name can mean the index file of a directory.
func resolve(base, name string) (string, bool) {
	if name == "" || filepath.IsAbs(name) {
		return "", false
	}
	path := filepath.Join(base, filepath.FromSlash(name))
	var candidates []string
	for _, ext := range extensions {
		candidates = append(candidates, path+ext)
	}
	ext := filepath.Ext(path)
	for _, source := range compiled[ext] {
		candidates = append(candidates, strings.TrimSuffix(path, ext)+source)
	}
	if strings.HasPrefix(name, ".") {
		for _, ext := range extensions[1:] {
			candidates = append(candidates, filepath.Join(path, "index"+ext))
		}
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.Mode().IsRegular() {
			return c, true
		}
	}
	return "", false
}
