package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Parse reads the content of .devflow.yaml. A returned error is of type Errors.
func Parse(data []byte) (*Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, Errors{{Line: 1, Column: 1, Message: "file is empty"}}
		}
		return nil, Errors{syntaxError(err)}
	}
	var next yaml.Node
	switch err := dec.Decode(&next); {
	case err == nil:
		return nil, Errors{{Line: next.Line, Column: next.Column, Message: "multiple documents are not supported"}}
	case !errors.Is(err, io.EOF):
		return nil, Errors{syntaxError(err)}
	}

	p := &parser{}
	cfg := p.config(doc.Content[0])
	if len(p.errs) > 0 {
		slices.SortStableFunc(p.errs, func(a, b Error) int {
			if a.Line != b.Line {
				return a.Line - b.Line
			}
			return a.Column - b.Column
		})
		return nil, p.errs
	}
	return cfg, nil
}

var syntaxLine = regexp.MustCompile(`^yaml: line (\d+): (.*)$`)

// syntaxError converts a YAML syntax error, which carries no column.
func syntaxError(err error) Error {
	if m := syntaxLine.FindStringSubmatch(err.Error()); m != nil {
		line, _ := strconv.Atoi(m[1])
		return Error{Line: line, Column: 1, Message: m[2]}
	}
	return Error{Line: 1, Column: 1, Message: strings.TrimPrefix(err.Error(), "yaml: ")}
}

type parser struct {
	errs Errors
}

func (p *parser) fail(n *yaml.Node, format string, args ...any) {
	p.errs = append(p.errs, Error{Line: n.Line, Column: n.Column, Message: fmt.Sprintf(format, args...)})
}

// mapping calls field for every key of n, rejecting duplicate keys.
// field returns false for a key it does not know.
func (p *parser) mapping(n *yaml.Node, what string, field func(key, value *yaml.Node) bool) bool {
	if n.Kind != yaml.MappingNode {
		p.fail(n, "%s must be a mapping", what)
		return false
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		switch {
		case key.Kind != yaml.ScalarNode || (key.ShortTag() != "!!str" && key.ShortTag() != "!!merge"):
			p.fail(key, "%s: keys must be strings", what)
		case seen[key.Value]:
			p.fail(key, "%s: duplicate key %q", what, key.Value)
		default:
			seen[key.Value] = true
			if !field(key, value) {
				p.fail(key, "%s: unknown key %q", what, key.Value)
			}
		}
	}
	return true
}

func (p *parser) str(n *yaml.Node, what string) (string, bool) {
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" || n.Value == "" {
		p.fail(n, "%s must be a non-empty string", what)
		return "", false
	}
	return n.Value, true
}

func (p *parser) list(n *yaml.Node, what string, item func(n *yaml.Node, value string)) []string {
	if n.Kind != yaml.SequenceNode {
		p.fail(n, "%s must be a list of strings", what)
		return nil
	}
	out := []string{}
	for _, c := range n.Content {
		if v, ok := p.str(c, what+" item"); ok {
			if item != nil {
				item(c, v)
			}
			out = append(out, v)
		}
	}
	return out
}

func (p *parser) config(n *yaml.Node) *Config {
	cfg := &Config{Checks: map[string]Check{}}
	hasVersion := false
	ok := p.mapping(n, "configuration", func(key, value *yaml.Node) bool {
		switch key.Value {
		case "version":
			hasVersion = true
			var v int
			if value.ShortTag() != "!!int" || value.Decode(&v) != nil || v != Version {
				p.fail(value, "version must be %d", Version)
			}
			cfg.Version = v
		case "repo":
			cfg.Repo = p.repo(value)
		case "checks":
			p.checks(value, cfg.Checks)
		case "lint":
			cfg.Lint = p.lint(value)
		default:
			return false
		}
		return true
	})
	if ok && !hasVersion {
		p.fail(n, "version is required")
	}
	return cfg
}

func (p *parser) repo(n *yaml.Node) Repo {
	var repo Repo
	p.mapping(n, "repo", func(key, value *yaml.Node) bool {
		switch key.Value {
		case "merge_bases":
			repo.MergeBases = p.list(value, "repo.merge_bases", nil)
		case "required_checks":
			repo.RequiredChecks = p.list(value, "repo.required_checks", nil)
		default:
			return false
		}
		return true
	})
	return repo
}

func (p *parser) lint(n *yaml.Node) Lint {
	var lint Lint
	p.mapping(n, "lint", func(key, value *yaml.Node) bool {
		if key.Value != "exceptions" {
			return false
		}
		lint.Exceptions = map[string]string{}
		p.mapping(value, "lint.exceptions", func(name, reason *yaml.Node) bool {
			what := "lint.exceptions." + name.Value
			if v, ok := p.str(reason, what); ok {
				if strings.TrimSpace(v) == "" {
					p.fail(reason, "%s must be a non-empty string", what)
				}
				lint.Exceptions[name.Value] = v
			}
			return true
		})
		return true
	})
	return lint
}

func (p *parser) checks(n *yaml.Node, checks map[string]Check) {
	// Check names are file names, which may be case-insensitive.
	folded := map[string]string{}
	p.mapping(n, "checks", func(key, value *yaml.Node) bool {
		name := key.Value
		if !ValidCheckName(name) {
			p.fail(key, "invalid check name %q: use letters, digits, '.', '_' and '-', starting with a letter or digit", name)
		} else if other, ok := folded[strings.ToLower(name)]; ok {
			p.fail(key, "check name %q differs from %q only in case", name, other)
		}
		folded[strings.ToLower(name)] = name
		checks[name] = p.check(value, "checks."+name)
		return true
	})
}

func (p *parser) check(n *yaml.Node, what string) Check {
	check := Check{
		Dir: ".", Packages: []string{"./..."}, Args: []string{}, Always: []string{},
		Record:  Record{Env: []string{}, Files: []string{}, Tools: map[string][]string{}, AllowSkips: []string{}, Outside: []string{}},
		Split:   Split{MaxGroups: DefaultMaxGroups, TargetMinutes: DefaultTargetMinutes},
		Changed: Changed{Files: []FileRule{}},
	}
	hasKind := false
	// Read first: which keys are allowed depends on it, wherever it stands.
	kind := lookup(n, "kind")
	if kind == KindNode {
		check.Packages, check.Args, check.Always = nil, nil, nil
		check.Record, check.Split = Record{}, Split{}
		check.Commands = map[string][]string{}
	}
	if kind == KindCommand {
		check.Packages, check.Args, check.Always = nil, nil, nil
		check.Record, check.Split, check.Changed = Record{}, Split{}, Changed{}
		check.Exclude = []string{}
	}
	seen := map[string]bool{}
	ok := p.mapping(n, what, func(key, value *yaml.Node) bool {
		field := what + "." + key.Value
		seen[key.Value] = true
		if slices.Contains(foreignKeys[kind], key.Value) {
			p.fail(key, "%s is not a key of kind %s", field, kind)
			return true
		}
		switch key.Value {
		case "kind":
			hasKind = true
			if v, ok := p.str(value, field); ok {
				if v != KindGo && v != KindNode && v != KindCommand {
					p.fail(value, "%s: unsupported kind %q (supported: %s, %s, %s)", field, v, KindGo, KindNode, KindCommand)
				}
				check.Kind = v
			}
		case "dir":
			if v, ok := p.str(value, field); ok {
				clean := path.Clean(v)
				if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsAny(v, `\:`) {
					p.fail(value, "%s must be a relative directory inside the repository", field)
				}
				check.Dir = clean
			}
		case "default":
			if value.ShortTag() != "!!bool" || value.Decode(&check.Default) != nil {
				p.fail(value, "%s must be true or false", field)
			}
		case "scope":
			if v, ok := p.str(value, field); ok {
				switch {
				case v != ScopeTests && v != ScopePackages && v != ScopeAll:
					p.fail(value, "%s must be %q, %q or %q", field, ScopeTests, ScopePackages, ScopeAll)
				case kind == KindCommand && v == ScopeTests:
					p.fail(value, "%s must be %q or %q for kind %s", field, ScopePackages, ScopeAll, kind)
				}
				check.Scope = v
			}
		case "command":
			check.Command = p.list(value, field, nil)
			p.notEmpty(value, field)
		case "files":
			check.Files = p.globs(value, field)
			p.notEmpty(value, field)
		case "exclude":
			check.Exclude = p.globs(value, field)
		case "pass":
			if v, ok := p.str(value, field); ok {
				if v != PassFiles && v != PassPackages && v != PassNone {
					p.fail(value, "%s must be %q, %q or %q", field, PassFiles, PassPackages, PassNone)
				}
				check.Pass = v
			}
		case "packages":
			check.Packages = p.patterns(value, field)
			if value.Kind == yaml.SequenceNode && len(value.Content) == 0 {
				p.fail(value, "%s must not be empty", field)
			}
		case "args":
			check.Args = p.list(value, field, nil)
		case "always":
			check.Always = p.patterns(value, field)
		case "record":
			p.record(value, field, &check.Record)
		case "split":
			p.split(value, field, &check.Split)
		case "changed":
			p.changed(value, field, kind, &check.Changed)
		case "commands":
			// Also without a valid kind, which is reported on its own.
			if check.Commands == nil {
				check.Commands = map[string][]string{}
			}
			p.commands(value, field, check.Commands)
		case "vitest":
			check.Vitest = p.vitest(value, field)
		default:
			return false
		}
		return true
	})
	if ok && !hasKind {
		p.fail(n, "%s.kind is required", what)
	}
	if ok && kind == KindNode && len(check.Commands) == 0 && check.Vitest == nil {
		p.fail(n, "%s needs commands or vitest", what)
	}
	if ok && kind == KindCommand {
		for _, key := range []string{"command", "files", "pass"} {
			if !seen[key] {
				p.fail(n, "%s.%s is required", what, key)
			}
		}
	}
	return check
}

// Keys of one kind only.
var (
	goKeys      = []string{"packages", "args", "always", "record", "split"}
	nodeKeys    = []string{"commands", "vitest"}
	commandKeys = []string{"command", "files", "exclude", "pass"}
)

// foreignKeys are the keys that a kind does not take.
var foreignKeys = map[string][]string{
	KindGo:      slices.Concat(nodeKeys, commandKeys),
	KindNode:    slices.Concat(goKeys, commandKeys),
	KindCommand: slices.Concat(goKeys, nodeKeys, []string{"changed"}),
}

// lookup returns the scalar value of a key of a mapping, or "".
func lookup(n *yaml.Node, key string) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key && n.Content[i+1].Kind == yaml.ScalarNode {
			return n.Content[i+1].Value
		}
	}
	return ""
}

func (p *parser) commands(n *yaml.Node, what string, commands map[string][]string) {
	p.mapping(n, what, func(name, command *yaml.Node) bool {
		item := what + "." + name.Value
		// Command names are target names, beside those of Vitest.
		if !ValidCheckName(name.Value) || name.Value == VitestTarget {
			p.fail(name, "invalid command name %q: use letters, digits, '.', '_' and '-', and not %q", name.Value, VitestTarget)
		}
		commands[name.Value] = p.list(command, item, nil)
		if command.Kind == yaml.SequenceNode && len(command.Content) == 0 {
			p.fail(command, "%s must not be empty", item)
		}
		return true
	})
}

func (p *parser) vitest(n *yaml.Node, what string) *Vitest {
	vitest := &Vitest{Args: []string{}, Shards: 1}
	p.mapping(n, what, func(key, value *yaml.Node) bool {
		field := what + "." + key.Value
		switch key.Value {
		case "args":
			vitest.Args = p.list(value, field, nil)
		case "shards":
			var v int
			if value.ShortTag() != "!!int" || value.Decode(&v) != nil || v < 1 || v > maxShards {
				p.fail(value, "%s must be an integer from 1 to %d", field, maxShards)
			}
			vitest.Shards = v
		default:
			return false
		}
		return true
	})
	return vitest
}

func (p *parser) split(n *yaml.Node, what string, split *Split) {
	p.mapping(n, what, func(key, value *yaml.Node) bool {
		field := what + "." + key.Value
		switch key.Value {
		case "max_groups":
			var v int
			if value.ShortTag() != "!!int" || value.Decode(&v) != nil || v < 1 {
				p.fail(value, "%s must be an integer of 1 or more", field)
			}
			split.MaxGroups = v
		case "target_minutes":
			var v float64
			tag := value.ShortTag()
			// !(v > 0) also rejects NaN.
			if (tag != "!!int" && tag != "!!float") || value.Decode(&v) != nil || !(v > 0) || math.IsInf(v, 1) {
				p.fail(value, "%s must be a number greater than 0", field)
			}
			split.TargetMinutes = v
		default:
			return false
		}
		return true
	})
}

func (p *parser) changed(n *yaml.Node, what, kind string, changed *Changed) {
	p.mapping(n, what, func(key, value *yaml.Node) bool {
		field := what + "." + key.Value
		if key.Value != "files" {
			return false
		}
		if value.Kind != yaml.SequenceNode {
			p.fail(value, "%s must be a list of rules", field)
			return true
		}
		for _, item := range value.Content {
			if kind == KindNode {
				p.noPatterns(item, field+" item")
			}
			changed.Files = append(changed.Files, p.fileRule(item, field+" item"))
		}
		return true
	})
}

func (p *parser) fileRule(n *yaml.Node, what string) FileRule {
	rule := FileRule{Match: []string{}, Packages: []string{}}
	seen := map[string]bool{}
	ok := p.mapping(n, what, func(key, value *yaml.Node) bool {
		field := what + "." + key.Value
		seen[key.Value] = true
		switch key.Value {
		case "match":
			rule.Match = p.globs(value, field)
			p.notEmpty(value, field)
		case "run":
			p.run(value, field, &rule)
		default:
			return false
		}
		return true
	})
	for _, key := range []string{"match", "run"} {
		if ok && !seen[key] {
			p.fail(n, "%s.%s is required", what, key)
		}
	}
	return rule
}

// globs reads a list of globs relative to the repository root.
func (p *parser) globs(n *yaml.Node, what string) []string {
	return p.list(n, what, func(c *yaml.Node, v string) {
		if !validGlob(v) {
			p.fail(c, "%s item must be a glob relative to the repository root, with '**' only as a whole path element", what)
		}
	})
}

func (p *parser) notEmpty(n *yaml.Node, what string) {
	if n.Kind == yaml.SequenceNode && len(n.Content) == 0 {
		p.fail(n, "%s must not be empty", what)
	}
}

// noPatterns rejects a rule that names packages.
func (p *parser) noPatterns(rule *yaml.Node, what string) {
	if rule.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(rule.Content); i += 2 {
		if v := rule.Content[i+1]; rule.Content[i].Value == "run" && v.Kind == yaml.SequenceNode {
			p.fail(v, `%s.run must be "all" or "none" for kind node`, what)
		}
	}
}

// run reads "all", "none" or a list of `go list` patterns.
func (p *parser) run(n *yaml.Node, what string, rule *FileRule) {
	switch {
	case n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" && (n.Value == "all" || n.Value == "none"):
		rule.All = n.Value == "all"
	case n.Kind == yaml.SequenceNode && len(n.Content) > 0:
		rule.Packages = p.patterns(n, what)
		// As `go list` patterns these words would mean something else.
		for _, c := range n.Content {
			if c.Value == "all" || c.Value == "none" {
				p.fail(c, "%s item must not be %q: write it without a list", what, c.Value)
			}
		}
	default:
		p.fail(n, `%s must be "all", "none" or a non-empty list of go list patterns`, what)
	}
}

func validGlob(glob string) bool {
	if !fs.ValidPath(glob) || glob == "." {
		return false
	}
	for element := range strings.SplitSeq(glob, "/") {
		if element == "**" {
			continue
		}
		if _, err := path.Match(element, ""); err != nil || strings.Contains(element, "**") {
			return false
		}
	}
	return true
}

// validOutside reports whether path is absolute or below "~", the home
// directory of the current user, without ".." elements.
func validOutside(path string) bool {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, "/") {
		return false
	}
	return !slices.Contains(strings.Split(path, "/"), "..")
}

// patterns reads a list of `go list` patterns.
func (p *parser) patterns(n *yaml.Node, what string) []string {
	return p.list(n, what, func(c *yaml.Node, v string) {
		if strings.HasPrefix(v, "-") {
			p.fail(c, "%s item must not start with '-'", what)
		}
	})
}

func (p *parser) record(n *yaml.Node, what string, record *Record) {
	p.mapping(n, what, func(key, value *yaml.Node) bool {
		field := what + "." + key.Value
		switch key.Value {
		case "env":
			record.Env = p.list(value, field, func(c *yaml.Node, v string) {
				if strings.Contains(v, "=") {
					p.fail(c, "%s item must be a variable name", field)
				}
			})
		case "files":
			record.Files = p.list(value, field, func(c *yaml.Node, v string) {
				if _, err := path.Match(v, ""); err != nil || !fs.ValidPath(v) {
					p.fail(c, "%s item must be a glob relative to the repository root", field)
				}
			})
		case "tools":
			p.mapping(value, field, func(name, command *yaml.Node) bool {
				item := field + "." + name.Value
				record.Tools[name.Value] = p.list(command, item, nil)
				if command.Kind == yaml.SequenceNode && len(command.Content) == 0 {
					p.fail(command, "%s must not be empty", item)
				}
				return true
			})
		case "allow_skips":
			record.AllowSkips = p.list(value, field, nil)
		case "outside":
			record.Outside = p.list(value, field, func(c *yaml.Node, v string) {
				if !validOutside(v) {
					p.fail(c, "%s item must be an absolute path or start with '~/', without '..'", field)
				}
			})
		default:
			return false
		}
		return true
	})
}
