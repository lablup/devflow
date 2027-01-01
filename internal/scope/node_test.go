package scope

import (
	"reflect"
	"testing"

	"github.com/lablup/devflow/config"
)

func TestSelectNode(t *testing.T) {
	pkg := NodePackage{
		Dir:    "web",
		Nested: func(dir string) bool { return dir == "web/plugin" },
		Loaded: map[string]bool{"web/plugins/relay.ts": true},
		Link:   func(file string) bool { return file == "web/src/link.ts" },
	}
	rules := []config.FileRule{{Match: []string{"docs/**", "**/*.md"}}, {Match: []string{"web/schema/**"}, All: true}}
	all := func(file string) NodeResult { return NodeResult{All: []string{file}} }
	related := func(file string) NodeResult { return NodeResult{Related: []string{file}} }
	for _, tc := range []struct {
		change Change
		want   NodeResult
	}{
		{Change{Path: "web/src/a.tsx"}, related("web/src/a.tsx")},
		{Change{Path: "web/src/a.test.mjs"}, related("web/src/a.test.mjs")},
		{Change{Path: "web/README.md"}, NodeResult{}},
		{Change{Path: "docs/x.ts", Deleted: true}, NodeResult{}},
		{Change{Path: "web/schema/a.ts"}, all("web/schema/a.ts")},
		{Change{Path: "web/src/a.ts", Deleted: true}, all("web/src/a.ts")},
		{Change{Path: "web/src/a.css"}, all("web/src/a.css")},
		{Change{Path: "web/plugins/relay.ts"}, all("web/plugins/relay.ts")},
		{Change{Path: "web/src/link.ts"}, all("web/src/link.ts")},
		{Change{Path: "web/plugin/src/a.ts"}, all("web/plugin/src/a.ts")},
		{Change{Path: "other/a.ts"}, all("other/a.ts")},
		{Change{Path: "pnpm-lock.yaml"}, all("pnpm-lock.yaml")},
		{Change{Path: "web/package.json"}, all("web/package.json")},
		{Change{Path: "pnpm-workspace.yaml"}, all("pnpm-workspace.yaml")},
		{Change{Path: ".npmrc"}, all(".npmrc")},
		{Change{Path: "web/tsconfig.app.json"}, all("web/tsconfig.app.json")},
		{Change{Path: "web/vite.config.ts"}, all("web/vite.config.ts")},
		{Change{Path: "web/vitest.workspace.mjs"}, all("web/vitest.workspace.mjs")},
		{Change{Path: ".nvmrc"}, all(".nvmrc")},
		{Change{Path: ".devflow.yaml"}, all(".devflow.yaml")},
		{Change{Path: "web/__mocks__/axios.ts"}, all("web/__mocks__/axios.ts")},
		{Change{Path: "web/src/__mocks__/deep/api.ts"}, all("web/src/__mocks__/deep/api.ts")},
		{Change{Path: "docs/__mocks__/a.ts"}, all("docs/__mocks__/a.ts")},
		{Change{Path: "web/src/__mocks__.ts"}, related("web/src/__mocks__.ts")},
		{Change{Path: "web/eslint.config.js"}, all("web/eslint.config.js")},
		{Change{Path: "web/src/sub/babel.config.cjs"}, all("web/src/sub/babel.config.cjs")},
		{Change{Path: "web/postcss.config.mts"}, all("web/postcss.config.mts")},
		{Change{Path: "web/.babelrc.js"}, all("web/.babelrc.js")},
		{Change{Path: "web/src/.prettierrc"}, all("web/src/.prettierrc")},
		{Change{Path: "web/src/config.ts"}, related("web/src/config.ts")},
	} {
		if got := SelectNode([]Change{tc.change}, pkg, rules); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%+v: got %+v, want %+v", tc.change, got, tc.want)
		}
	}
}
