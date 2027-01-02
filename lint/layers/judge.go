package layers

import (
	"path"
	"slices"
	"strings"
)

// Verdict is the judgement of one import.
type Verdict int

const (
	// Allowed: the boxes allow the import, or it is not judged.
	Allowed Verdict = iota
	// Listed: the boxes refuse the import and the violations list it.
	Listed
	// Refused: the boxes refuse the import.
	Refused
)

// Rel returns the path under Config.Root of a directory relative to the module root, or false
// outside it.
func (m *Map) Rel(dir string) (string, bool) {
	switch root := m.Config.Root; {
	case root == ".":
		return dir, true
	case dir == root:
		return ".", true
	default:
		return strings.CutPrefix(dir, root+"/")
	}
}

// Box returns the box of the id.
func (m *Map) Box(id string) (Box, bool) {
	i := slices.IndexFunc(m.Boxes, func(b Box) bool { return b.ID == id })
	if i < 0 {
		return Box{}, false
	}
	return m.Boxes[i], true
}

// rank orders the patterns that match one package: a test helper, then an exact path, then the
// longer path before the first wildcard.
type rank struct {
	testLayer, exact bool
	prefix           int
}

func (r rank) compare(o rank) int {
	for _, c := range [][2]bool{{r.testLayer, o.testLayer}, {r.exact, o.exact}} {
		if c[0] != c[1] {
			if c[0] {
				return 1
			}
			return -1
		}
	}
	return r.prefix - o.prefix
}

// Of returns the ids of the boxes of the package, a path under Config.Root: those whose pattern
// ranks highest. The data is right when there is exactly one.
func (m *Map) Of(pkg string) []string {
	var out []string
	var best rank
	for _, b := range m.Boxes {
		for _, p := range b.Packages {
			if !match(elements(p), elements(pkg)) {
				continue
			}
			prefix, _, wild := strings.Cut(p, "*")
			r := rank{testLayer: b.Layer == m.Config.TestLayer, exact: !wild, prefix: len(prefix)}
			switch c := r.compare(best); {
			case len(out) == 0 || c > 0:
				out, best = []string{b.ID}, r
			case c == 0 && !slices.Contains(out, b.ID):
				out = append(out, b.ID)
			}
		}
	}
	return out
}

// elements splits a path. The root "." has none.
func elements(p string) []string {
	if p == "." {
		return nil
	}
	return strings.Split(p, "/")
}

// match is true when the elements of the package match those of the pattern.
func match(pattern, pkg []string) bool {
	if len(pattern) == 0 {
		return len(pkg) == 0
	}
	if pattern[0] == "**" {
		for i := range len(pkg) + 1 {
			if match(pattern[1:], pkg[i:]) {
				return true
			}
		}
		return false
	}
	if len(pkg) == 0 {
		return false
	}
	ok, err := path.Match(pattern[0], pkg[0])
	return err == nil && ok && match(pattern[1:], pkg[1:])
}

// Import judges an import of package to by package from, both paths under Config.Root; test
// says that the importing file is a test file. A package that is not in exactly one box is not
// judged here: Of tells that about the package itself.
func (m *Map) Import(from, to string, test bool) Verdict {
	own, other := m.Of(from), m.Of(to)
	if from == to || len(own) != 1 || len(other) != 1 || test && m.Config.TestFiles == Unchecked {
		return Allowed
	}
	box, _ := m.Box(own[0])
	target, _ := m.Box(other[0])
	switch {
	case m.Config.TestLayer != "" && (box.Layer == m.Config.TestLayer || test && target.Layer == m.Config.TestLayer),
		box.ID == target.ID && !box.Isolated,
		mayImport(box.Imports, box.ID, target.ID),
		test && mayImport(box.TestImports, box.ID, target.ID):
		return Allowed
	case slices.ContainsFunc(m.Violations, func(v Violation) bool { return v.From == from && v.To == to }):
		return Listed
	}
	return Refused
}

// mayImport reports whether the list of box own names box to.
func mayImport(list []string, own, to string) bool {
	return slices.Contains(list, to) || to != own && slices.Contains(list, Every)
}

// Imports returns the boxes that the files of box may import besides its own box, [Every] for
// every other box; test asks for its test files.
func (m *Map) Imports(box Box, test bool) []string {
	out := slices.Clone(box.Imports)
	if test {
		out = append(out, box.TestImports...)
		for _, b := range m.Boxes {
			if b.Layer == m.Config.TestLayer {
				out = append(out, b.ID)
			}
		}
	}
	// An isolated box names its own id for its test files.
	if slices.Contains(out, Every) && !slices.Contains(out, box.ID) {
		return []string{Every}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
