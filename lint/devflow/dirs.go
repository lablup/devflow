package devflow

import (
	"fmt"
	"path"
	"strings"
)

// validateDirs checks directories relative to the module root, each with an optional "/..." at
// the end.
func validateDirs(key string, dirs []string) error {
	seen := make(map[string]bool, len(dirs))
	for i, dir := range dirs {
		root := strings.TrimSuffix(dir, "/...")
		switch {
		case root == "" || path.Clean(root) != root || path.IsAbs(root) || root == ".." || strings.HasPrefix(root, "../") || strings.ContainsAny(root, `*\`) || strings.Contains(root, "..."):
			return fmt.Errorf("%s[%d]: %q is not a directory relative to the module root", key, i, dir)
		case seen[dir]:
			return fmt.Errorf("%s[%d]: %q is listed twice", key, i, dir)
		}
		seen[dir] = true
	}
	return nil
}
