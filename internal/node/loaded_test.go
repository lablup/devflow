package node

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// An import may name the extension that the compiled file would have.
func TestLoadedTypeScriptByCompiledExtension(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"vitest.config.ts":  "import './build/plugin.js';\nimport './build/view.jsx';\nexport default { test: { setupFiles: ['./test/setup.ts'] } };\n",
		"test/setup.ts":     "import './matchers.js';\nimport './env.mjs';\nimport './legacy.cjs';\n",
		"build/plugin.ts":   "",
		"build/view.tsx":    "",
		"test/matchers.tsx": "",
		"test/env.mts":      "",
		"test/legacy.cts":   "",
		"test/other.ts":     "",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := Loaded(root, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"build/plugin.ts", "build/view.tsx", "test/env.mts", "test/legacy.cts",
		"test/matchers.tsx", "test/setup.ts", "vitest.config.ts",
	}
	if got := slices.Sorted(maps.Keys(loaded)); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
