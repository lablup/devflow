package lintconfig

import (
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
)

// rule is one shared rule.
type rule struct {
	name string
	// linter runs the rule. It is a formatter if formatter is set.
	linter    string
	formatter bool
	// prefix starts the text of the reports of this rule alone, as
	// "<prefix>: ", if the linter reports several rules.
	prefix string
	// messages returns texts that reports of the rule have, for a rule whose
	// exclusions are matched against them.
	messages func(c *golangci) []string
	// check returns what the settings of the linter lack, or "".
	check func(c *golangci) string
}

// maxArguments is the largest argument-limit that follows the rule.
const maxArguments = 4

// rules are the shared rules in the order of the report.
var rules = slices.Concat(
	[]rule{
		{name: "gofmt", linter: "gofmt", formatter: true},
		{name: "goimports", linter: "goimports", formatter: true},
		{name: "errcheck", linter: "errcheck"},
		{name: "govet", linter: "govet"},
		{name: "ineffassign", linter: "ineffassign"},
		{name: "staticcheck", linter: "staticcheck"},
		{name: "unused", linter: "unused"},
		{name: "bodyclose", linter: "bodyclose"},
		{name: "rowserrcheck", linter: "rowserrcheck"},
		{name: "gochecknoinits", linter: "gochecknoinits"},
		{name: "nolintlint", linter: "nolintlint", check: nolintlint},
		{name: "exhaustive", linter: "exhaustive", check: exhaustive},
		{name: "argument-limit", linter: "revive", messages: argumentLimitMessages, check: argumentLimit},
		{name: "uuid-v4", linter: "forbidigo", check: forbids("github.com/google/uuid", "uuid", "New", "NewRandom", "NewString", "NewRandomFromReader")},
		{name: "error-boundaries", linter: "forbidigo", check: forbids("errors", "errors", "Is", "As", "AsType")},
		{name: "layer-imports", linter: "depguard", check: layerImports},
		{name: "embed-imports", linter: "depguard", check: embedImports},
	},
	pluginRules("globalstate", "deferrelease", "resultcount", "packagevar", "blankimport", "goroutine", "anyuse"),
	[]rule{
		pluginRule("concretetype", func(c *golangci) string {
			return nonEmpty(c.devflow.Settings.ConcreteType.Types, "concretetype.types")
		}),
		pluginRule("siblingimport", func(c *golangci) string {
			return nonEmpty(c.devflow.Settings.SiblingImport.Groups, "siblingimport.groups")
		}),
	},
)

func pluginRules(names ...string) []rule {
	out := make([]rule, len(names))
	for i, name := range names {
		out[i] = pluginRule(name, nil)
	}
	return out
}

// pluginRule is an analyzer of the devflow plugin. settings checks what the
// analyzer needs to report anything.
func pluginRule(name string, settings func(c *golangci) string) rule {
	return rule{name: name, linter: pluginName, prefix: name, check: func(c *golangci) string {
		switch {
		case slices.Contains(c.devflow.Settings.Disable, name):
			return "the analyzer is in linters.settings.custom.devflow.settings.disable; remove it"
		case settings != nil:
			return settings(c)
		}
		return ""
	}}
}

func nonEmpty(values []any, key string) string {
	if len(values) > 0 {
		return ""
	}
	return "linters.settings.custom.devflow.settings." + key + " is empty, so nothing is reported; list at least one"
}

// problem returns how the configuration breaks the rule, or "".
func (c *golangci) problem(r rule) string {
	switch {
	case r.formatter:
		if !slices.Contains(c.Formatters.Enable, r.linter) {
			return "not in formatters.enable; add it"
		}
	case r.linter == pluginName && c.devflow.Type != "module":
		return "the devflow plugin is not declared; set linters.settings.custom.devflow.type to module"
	case !c.enabled(r.linter):
		return "linter " + r.linter + " is off; add it to linters.enable and keep it out of linters.disable"
	case c.Linters.FastOnly && slices.Contains(slowLinters, r.linter):
		return "linters.fast-only: true drops linter " + r.linter + "; remove fast-only"
	}
	if r.check != nil {
		if problem := r.check(c); problem != "" {
			return problem
		}
	}
	if c.excluded(r) {
		return "linters.exclusions.rules turns it off for every file; remove that rule or limit it with path"
	}
	return ""
}

// excluded reports whether an exclusion rule for every file covers the rule.
// For forbidigo, forbids applies the exclusions to each function instead.
func (c *golangci) excluded(r rule) bool {
	if r.linter == "forbidigo" {
		return false
	}
	return slices.ContainsFunc(c.exclusions, func(e compiledExclusion) bool {
		if !slices.Contains(e.linters, r.linter) {
			return false
		}
		switch {
		case e.text == nil:
			return true
		case r.messages != nil:
			return slices.ContainsFunc(r.messages(c), e.text.MatchString)
		case r.prefix == "":
			return true
		}
		only := onlyPrefix(e.text.String())
		return only == "" || only == r.prefix
	})
}

// onlyPrefix returns the name if every text the expression matches holds
// "<name>:" where the match starts, or "" if that cannot be told.
func onlyPrefix(expr string) string {
	re, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return ""
	}
	parts := []*syntax.Regexp{re}
	if re.Op == syntax.OpConcat {
		parts = re.Sub
	}
	if parts[0].Op == syntax.OpBeginText || parts[0].Op == syntax.OpBeginLine {
		parts = parts[1:]
	}
	if len(parts) == 0 || parts[0].Op != syntax.OpLiteral || parts[0].Flags&syntax.FoldCase != 0 {
		return ""
	}
	name, _, found := strings.Cut(string(parts[0].Rune), ":")
	if !found || name == "" || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz-") != "" {
		return ""
	}
	return name
}

func nolintlint(c *golangci) string {
	s := c.Linters.Settings.Nolintlint
	var problems []string
	if !s.RequireSpecific {
		problems = append(problems, "set require-specific to true")
	}
	if !s.RequireExplanation {
		problems = append(problems, "set require-explanation to true")
	}
	if len(s.AllowNoExplanation) > 0 {
		problems = append(problems, "empty allow-no-explanation")
	}
	if len(problems) == 0 {
		return ""
	}
	return "in linters.settings.nolintlint, " + strings.Join(problems, ", ")
}

func exhaustive(c *golangci) string {
	s := c.Linters.Settings.Exhaustive
	var problems []string
	// Without check only switches are checked. "map" is the old name of "mapliteral".
	if !slices.Contains(s.Check, "switch") || !slices.Contains(s.Check, "mapliteral") && !slices.Contains(s.Check, "map") {
		problems = append(problems, "set check to [switch, mapliteral]")
	}
	// Each of these leaves switches, maps or constants unchecked.
	for _, narrowing := range []struct {
		key string
		set bool
	}{
		{"default-signifies-exhaustive", s.DefaultSignifiesExhaustive},
		{"explicit-exhaustive", s.ExplicitExhaustive},
		{"explicit-exhaustive-switch", s.ExplicitExhaustiveSwitch},
		{"explicit-exhaustive-map", s.ExplicitExhaustiveMap},
		{"only-types", len(s.OnlyTypes) > 0},
		{"package-scope-only", s.PackageScopeOnly},
		{"only-iota-constants", s.OnlyIotaConstants},
		{"disregard-constants-bitwise", s.DisregardConstantsBitwise},
	} {
		if narrowing.set {
			problems = append(problems, "remove "+narrowing.key)
		}
	}
	if len(problems) == 0 {
		return ""
	}
	return "in linters.settings.exhaustive, " + strings.Join(problems, ", ")
}

// argumentLimitRule returns the argument-limit entry golangci-lint applies,
// the last one of the name, or nil.
func argumentLimitRule(c *golangci) *reviveRule {
	var found *reviveRule
	for _, r := range c.Linters.Settings.Revive.Rules {
		if r.Name == "argument-limit" {
			found = &r
		}
	}
	return found
}

func argumentLimit(c *golangci) string {
	const want = "linters.settings.revive.rules needs argument-limit with arguments: [4] or less"
	found := argumentLimitRule(c)
	switch {
	case found == nil:
		return want + "; it is not listed"
	case found.Disabled:
		return want + "; it is disabled"
	case len(found.Arguments) == 0:
		return want + "; without arguments the limit is 8"
	}
	limit, ok := found.Arguments[0].(int)
	if !ok {
		return want + "; the argument is not an integer"
	}
	if limit > maxArguments {
		return want + "; it is " + strconv.Itoa(limit)
	}
	return ""
}

// argumentLimitMessages are the texts of the reports of functions with up to
// 32 arguments over the limit. It is called for a configuration that passes
// argumentLimit only.
func argumentLimitMessages(c *golangci) []string {
	limit, _ := argumentLimitRule(c).Arguments[0].(int)
	prefix := "argument-limit: maximum number of arguments per function exceeded; max " + strconv.Itoa(limit) + " but got "
	messages := make([]string, 32)
	for i := range messages {
		messages[i] = prefix + strconv.Itoa(limit+1+i)
	}
	return messages
}

// forbids checks that forbidigo reports every function of the package.
// The expressions are matched as forbidigo matches them with type information.
func forbids(path, name string, functions ...string) func(c *golangci) string {
	return func(c *golangci) string {
		if !c.Linters.Settings.Forbidigo.AnalyzeTypes {
			return "set linters.settings.forbidigo.analyze-types to true"
		}
		var allowed []string
		for _, function := range functions {
			if call := name + "." + function; !c.reports(path, call) {
				allowed = append(allowed, call)
			}
		}
		if len(allowed) == 0 {
			return ""
		}
		return "linters.settings.forbidigo does not report " + strings.Join(allowed, ", ") +
			"; forbid them with pkg matching " + path + " and do not exclude the reports"
	}
}

// reports reports whether forbidigo reports the call, after the exclusions.
func (c *golangci) reports(path, call string) bool {
	return slices.ContainsFunc(c.forbidden, func(f compiledForbid) bool {
		if !f.pattern.MatchString(call) || !f.pkg.MatchString(path) {
			return false
		}
		text := "use of `" + call + "` forbidden by pattern `" + f.pattern.String() + "`"
		if f.msg != "" {
			text = "use of `" + call + "` forbidden because " + strconv.Quote(f.msg)
		}
		return !slices.ContainsFunc(c.exclusions, func(e compiledExclusion) bool {
			return slices.Contains(e.linters, "forbidigo") && (e.text == nil || e.text.MatchString(text))
		})
	})
}

func layerImports(c *golangci) string {
	if len(c.Linters.Settings.Depguard.Rules) == 0 {
		return "linters.settings.depguard.rules is empty; add the rules of the layers"
	}
	return ""
}

func embedImports(c *golangci) string {
	for _, r := range c.Linters.Settings.Depguard.Rules {
		for _, deny := range r.Deny {
			// "$" makes depguard match the path exactly.
			if deny.Pkg == "embed" || deny.Pkg == "embed$" {
				return ""
			}
		}
	}
	return `no rule of linters.settings.depguard.rules denies embed; add "- pkg: embed" to a deny list`
}
