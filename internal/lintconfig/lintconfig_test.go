package lintconfig

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/lablup/devflow/config"
)

const document = "../../docs/lint-rules.md"

// block returns the n-th yaml block of the document.
func block(t *testing.T, n int) string {
	t.Helper()
	data, err := os.ReadFile(document)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(data), "```yaml\n")
	if len(parts) <= n+1 {
		t.Fatalf("%s has no yaml block %d", document, n)
	}
	content, _, found := strings.Cut(parts[n+1], "```")
	if !found {
		t.Fatalf("yaml block %d is not closed", n)
	}
	return content
}

// edit replaces old, which the example holds once, in the example of the document.
func edit(t *testing.T, old, replacement string) []byte {
	t.Helper()
	example := block(t, 0)
	if strings.Count(example, old) != 1 {
		t.Fatalf("the example does not hold %q once", old)
	}
	return []byte(strings.Replace(example, old, replacement, 1))
}

// goMod follows the version rule.
var goMod = requires("require github.com/golangci/golangci-lint/v2 v2.16.0 // indirect")

func requires(lines string) GoMod {
	return GoMod{Path: "tools/go.mod", Data: []byte("module example.com/app\n\n" + lines + "\n")}
}

func failed(t *testing.T, data []byte) []string {
	t.Helper()
	report, err := Compare(data, goMod, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, line := range report.Failures {
		name, _, _ := strings.Cut(line, ": ")
		names = append(names, name)
	}
	return names
}

func TestDocumentExample(t *testing.T) {
	if names := failed(t, []byte(block(t, 0))); names != nil {
		t.Fatalf("the example fails: %v", names)
	}
	cfg, err := config.Parse([]byte(block(t, 1)))
	if err != nil {
		t.Fatal(err)
	}
	report, err := Compare(edit(t, "    - rowserrcheck\n", ""), goMod, cfg.Lint.Exceptions)
	if err != nil || report.Failures != nil || len(report.Exceptions) != 1 {
		t.Fatalf("report %+v, error %v", report, err)
	}
}

type change struct {
	old, replacement string
	// want are the failing rules.
	want []string
}

func verify(t *testing.T, cases map[string]change) {
	t.Helper()
	for name, c := range cases {
		if got := failed(t, edit(t, c.old, c.replacement)); !slices.Equal(got, c.want) {
			t.Errorf("%s: failed %v, want %v", name, got, c.want)
		}
	}
}

func TestMissingRule(t *testing.T) {
	const (
		enable  = "  enable:\n    - bodyclose\n"
		disable = "  disable: [%]\n" + enable
		plugin  = "        type: module\n        settings:\n"
	)
	cases := map[string]change{
		"gofmt":          {old: "    - gofmt\n", want: []string{"gofmt"}},
		"goimports":      {old: "    - goimports\n", want: []string{"goimports"}},
		"bodyclose":      {old: "    - bodyclose\n", want: []string{"bodyclose"}},
		"rowserrcheck":   {old: "    - rowserrcheck\n", want: []string{"rowserrcheck"}},
		"gochecknoinits": {old: "    - gochecknoinits\n", want: []string{"gochecknoinits"}},
		"nolintlint":     {old: "    - nolintlint\n", want: []string{"nolintlint"}},
		"exhaustive":     {old: "    - exhaustive\n", want: []string{"exhaustive"}},
		"argument-limit": {old: "        - name: argument-limit\n", replacement: "        - name: exported\n", want: []string{"argument-limit"}},
		"uuid-v4":        {old: "(New|NewRandom|", replacement: "(NewRandom|", want: []string{"uuid-v4"}},
		"error-boundaries": {
			old: "(Is|As|AsType)", replacement: "(Is|As)", want: []string{"error-boundaries"},
		},
		"layer-imports and embed-imports": {old: "    - depguard\n", want: []string{"layer-imports", "embed-imports"}},
		"embed-imports":                   {old: "- pkg: embed\n", replacement: "- pkg: os\n", want: []string{"embed-imports"}},
		"concretetype":                    {old: "types: [internal/store/...]", replacement: "types: []", want: []string{"concretetype"}},
		"siblingimport": {
			old:         "groups:\n              - dir: internal/domain # each directory below it is one feature\n                shared: [entity, errcode] # subdirectories anyone may import; optional\n",
			replacement: "groups: []\n", want: []string{"siblingimport"},
		},
	}
	for _, linter := range standardLinters {
		cases[linter] = change{old: enable, replacement: strings.Replace(disable, "%", linter, 1), want: []string{linter}}
	}
	for _, analyzer := range []string{"globalstate", "deferrelease", "resultcount", "packagevar", "blankimport", "goroutine", "anyuse", "concretetype", "siblingimport"} {
		cases["disabled "+analyzer] = change{old: plugin, replacement: plugin + "          disable: [" + analyzer + "]\n", want: []string{analyzer}}
	}
	verify(t, cases)

	covered := map[string]bool{}
	for _, c := range cases {
		for _, name := range c.want {
			covered[name] = true
		}
	}
	for _, r := range rules {
		if !covered[r.name] {
			t.Errorf("no case removes %s", r.name)
		}
	}
}

func TestSettings(t *testing.T) {
	const exhaustiveCheck = "      check: [switch, mapliteral]\n"
	verify(t, map[string]change{
		"limit of 5":           {old: "arguments: [4]", replacement: "arguments: [5]", want: []string{"argument-limit"}},
		"lower limit":          {old: "arguments: [4]", replacement: "arguments: [3]"},
		"limit without value":  {old: "          arguments: [4]\n", want: []string{"argument-limit"}},
		"disabled limit":       {old: "arguments: [4]\n", replacement: "arguments: [4]\n          disabled: true\n", want: []string{"argument-limit"}},
		"unspecific nolint":    {old: "require-specific: true", replacement: "require-specific: false", want: []string{"nolintlint"}},
		"unexplained nolint":   {old: "require-explanation: true", replacement: "require-explanation: false", want: []string{"nolintlint"}},
		"allowed unexplained":  {old: "require-explanation: true", replacement: "require-explanation: true\n      allow-no-explanation: [lll]", want: []string{"nolintlint"}},
		"switch only":          {old: "check: [switch, mapliteral]", replacement: "check: [switch]", want: []string{"exhaustive"}},
		"default is enough":    {old: "check: [switch, mapliteral]", replacement: "check: [switch, mapliteral]\n      default-signifies-exhaustive: true", want: []string{"exhaustive"}},
		"explicit only":        {old: exhaustiveCheck, replacement: exhaustiveCheck + "      explicit-exhaustive: true\n", want: []string{"exhaustive"}},
		"explicit switch only": {old: exhaustiveCheck, replacement: exhaustiveCheck + "      explicit-exhaustive-switch: true\n", want: []string{"exhaustive"}},
		"explicit map only":    {old: exhaustiveCheck, replacement: exhaustiveCheck + "      explicit-exhaustive-map: true\n", want: []string{"exhaustive"}},
		"only some types":      {old: exhaustiveCheck, replacement: exhaustiveCheck + "      only-types: [Color]\n", want: []string{"exhaustive"}},
		"package scope only":   {old: exhaustiveCheck, replacement: exhaustiveCheck + "      package-scope-only: true\n", want: []string{"exhaustive"}},
		"iota only":            {old: exhaustiveCheck, replacement: exhaustiveCheck + "      only-iota-constants: true\n", want: []string{"exhaustive"}},
		"no bit flags":         {old: exhaustiveCheck, replacement: exhaustiveCheck + "      disregard-constants-bitwise: true\n", want: []string{"exhaustive"}},
		"ignored types":        {old: exhaustiveCheck, replacement: exhaustiveCheck + "      ignore-types: [Color]\n      ignore-constants: [Red]\n"},
		"fast only": {old: "default: standard\n", replacement: "default: standard\n  fast-only: true\n", want: []string{
			"errcheck", "govet", "staticcheck", "unused", "bodyclose", "rowserrcheck", "exhaustive", "argument-limit", "uuid-v4", "error-boundaries",
			"globalstate", "deferrelease", "resultcount", "packagevar", "blankimport", "goroutine", "anyuse", "concretetype", "siblingimport"}},
		"source text only":     {old: "analyze-types: true", replacement: "analyze-types: false", want: []string{"uuid-v4", "error-boundaries"}},
		"other package":        {old: `pkg: ^github\.com/google/uuid$`, replacement: "pkg: ^example.com/uuid$", want: []string{"uuid-v4"}},
		"any package":          {old: "          pkg: ^errors$\n"},
		"prefix pattern":       {old: "(New|NewRandom|NewString|NewRandomFromReader)$", replacement: "New"},
		"no plugin type":       {old: "        type: module\n", replacement: "        type: goplugin\n", want: []string{"globalstate", "deferrelease", "resultcount", "packagevar", "blankimport", "goroutine", "anyuse", "concretetype", "siblingimport"}},
		"plugin by default":    {old: "    - devflow\n"},
		"all linters":          {old: "default: standard", replacement: "default: all"},
		"no default linters":   {old: "default: standard", replacement: "default: none", want: []string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}},
		"fast linters":         {old: "default: standard", replacement: "default: fast", want: []string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}},
		"own linter and rules": {old: "    - bodyclose\n", replacement: "    - bodyclose\n    - misspell\n    - ownlint\n"},
		"own plugin":           {old: "    custom:\n", replacement: "    custom:\n      ownlint:\n        type: module\n        settings:\n          disable: true\n          types: one\n"},
		"own forbid":           {old: "      forbid:\n", replacement: "      forbid:\n        - pattern: ^time\\.Sleep$\n"},
		"own depguard rule":    {old: "        layers:\n", replacement: "        own:\n          deny:\n            - pkg: io/ioutil\n        layers:\n"},
		"unknown key":          {old: "linters:\n", replacement: "own: true\nlinters:\n"},
	})
}

func TestExclusions(t *testing.T) {
	const rules = "    rules:\n      # Only the boundary may compare errors.\n"
	add := func(rule string, want ...string) change {
		return change{old: rules, replacement: rules + "      - " + rule + "\n", want: want}
	}
	verify(t, map[string]change{
		"whole linter":          add("{linters: [errcheck, bodyclose], text: .}", "errcheck", "bodyclose"),
		"linter without text":   add("{linters: [unused]}", "unused"),
		"formatter":             add("{linters: [gofmt], text: .}", "gofmt"),
		"with path":             add("{linters: [errcheck], path: _test.go}"),
		"with path-except":      add("{linters: [errcheck], path-except: _test.go}"),
		"with source":           add("{linters: [errcheck], source: Close}"),
		"one analyzer":          add("{linters: [devflow], text: 'globalstate: '}", "globalstate"),
		"one anchored analyzer": add("{linters: [devflow], text: '^anyuse: .*any'}", "anyuse"),
		"another analyzer":      add("{linters: [devflow], text: '^ownrule:'}"),
		"any analyzer": add("{linters: [devflow], text: 'globalstate|write'}",
			"globalstate", "deferrelease", "resultcount", "packagevar", "blankimport", "goroutine", "anyuse", "concretetype", "siblingimport"),
		"other revive message": add("{linters: [revive], text: 'should have comment'}"),
		"limit message":        add("{linters: [revive], text: 'maximum number of arguments'}", "argument-limit"),
		"limit of one count":   add("{linters: [revive], text: 'max 4 but got 5'}", "argument-limit"),
		"another revive rule":  add("{linters: [revive], text: '^exported:'}"),
		"the revive rule":      add("{linters: [revive], text: '^argument-limit:'}", "argument-limit"),
		"one function":         add("{linters: [forbidigo], text: 'uuid\\.NewString'}", "uuid-v4"),
		"by message":           add("{linters: [forbidigo], text: compare errors}", "error-boundaries"),
		"every forbidden":      add("{linters: [forbidigo]}", "uuid-v4", "error-boundaries"),
		"other forbidden":      add("{linters: [forbidigo], text: time\\.Sleep}"),
		"depguard":             add("{linters: [depguard], text: server}", "layer-imports", "embed-imports"),
		"linter of no rule":    add("{linters: [lll], text: .}"),
		"excluded by a preset": {old: "  exclusions:\n", replacement: "  exclusions:\n    presets: [std-error-handling]\n"},
	})
}

func TestExceptions(t *testing.T) {
	data := edit(t, "    - rowserrcheck\n", "")
	report, err := Compare(data, goMod, map[string]string{"rowserrcheck": "no SQL\nrows\n", "gofmt": "gofumpt"})
	want := Report{
		Failures:   []string{"gofmt: the configuration follows this rule; remove it from lint.exceptions"},
		Exceptions: []string{"rowserrcheck: no SQL rows"},
	}
	if err != nil || !slices.Equal(report.Failures, want.Failures) || !slices.Equal(report.Exceptions, want.Exceptions) {
		t.Fatalf("report %+v, error %v", report, err)
	}
	if _, err := Compare(data, goMod, map[string]string{"rowserr": "x"}); err == nil || err.Error() != `lint.exceptions: unknown rule "rowserr"` {
		t.Fatal(err)
	}
}

func TestVersion(t *testing.T) {
	const (
		other   = "golangci-version: tools/go.mod requires golangci-lint v2.15.0; require v2.16.0"
		missing = "golangci-version: tools/go.mod does not require github.com/golangci/golangci-lint/v2; require it at v2.16.0"
		applied = "golangci-version: pinned"
		unused  = "golangci-version: the configuration follows this rule; remove it from lint.exceptions"
	)
	exceptions := map[string]string{"golangci-version": "pinned"}
	old := requires("require github.com/golangci/golangci-lint/v2 v2.15.0")
	// Only the require directive of version 2 counts.
	none := requires("require github.com/golangci/golangci-lint v1.64.0")
	replaced := requires("require github.com/golangci/golangci-lint/v2 v2.15.0\n" +
		"replace github.com/golangci/golangci-lint/v2 => github.com/golangci/golangci-lint/v2 v2.16.0")
	for name, c := range map[string]struct {
		goMod               GoMod
		exceptions          map[string]string
		failures, exception []string
	}{
		"same":                      {goMod: goMod},
		"same, direct in a block":   {goMod: requires("require (\n\tgithub.com/golangci/golangci-lint/v2 v2.16.0\n)")},
		"different":                 {goMod: old, failures: []string{other}},
		"replaced":                  {goMod: replaced, failures: []string{other}},
		"missing":                   {goMod: none, failures: []string{missing}},
		"different with exception":  {goMod: old, exceptions: exceptions, exception: []string{applied}},
		"missing with exception":    {goMod: none, exceptions: exceptions, exception: []string{applied}},
		"exception without a cause": {goMod: goMod, exceptions: exceptions, failures: []string{unused}},
	} {
		report, err := Compare([]byte(block(t, 0)), c.goMod, c.exceptions)
		if err != nil || !slices.Equal(report.Failures, c.failures) || !slices.Equal(report.Exceptions, c.exception) {
			t.Errorf("%s: report %+v, error %v", name, report, err)
		}
	}
	_, err := Compare([]byte(block(t, 0)), requires("require broken"), nil)
	if err == nil || !strings.HasPrefix(err.Error(), "tools/go.mod:3:") {
		t.Fatal(err)
	}
}

func TestInputErrors(t *testing.T) {
	for in, want := range map[string]string{
		"":                            `version must be "2"`,
		"version: \"1\"":              `version must be "2"`,
		"version: \"2\"\nlinters: []": "cannot unmarshal",
		"version: \"2\"\nlinters: {default: some}":                                     "linters.default",
		"version: \"2\"\nlinters: {exclusions: {rules: [{linters: [a], text: '('}]}}":  "linters.exclusions.rules[0].text",
		"version: \"2\"\nlinters: {settings: {forbidigo: {forbid: [{pattern: '('}]}}}": "forbid[0].pattern",
	} {
		if _, err := Compare([]byte(in), goMod, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %s", in, err, want)
		}
	}
}
