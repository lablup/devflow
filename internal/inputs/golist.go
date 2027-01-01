package inputs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
)

type module struct {
	Path    string
	Version string
	Main    bool
	GoMod   string
	Replace *module
}

// pkg is a package as reported by `go list`.
type pkg struct {
	ImportPath string
	Dir        string
	ForTest    string
	Standard   bool
	Deps       []string
	Module     *module
	Error      *struct{ Err string }
	DepsErrors []*struct{ Err string }

	GoFiles, CgoFiles, CFiles, CXXFiles, MFiles, HFiles, FFiles, SFiles []string
	SwigFiles, SwigCXXFiles, SysoFiles, EmbedFiles                      []string
	IgnoredGoFiles, IgnoredOtherFiles, InvalidGoFiles                   []string
	TestGoFiles, XTestGoFiles, TestEmbedFiles, XTestEmbedFiles          []string
}

const listFields = "ImportPath,Dir,ForTest,Standard,Deps,Module,Error,DepsErrors," +
	"GoFiles,CgoFiles,CFiles,CXXFiles,MFiles,HFiles,FFiles,SFiles,SwigFiles,SwigCXXFiles,SysoFiles,EmbedFiles," +
	"IgnoredGoFiles,IgnoredOtherFiles,InvalidGoFiles,TestGoFiles,XTestGoFiles,TestEmbedFiles,XTestEmbedFiles"

// files are the sources and embedded files, without those of tests.
func (p *pkg) files() []string {
	ignored := slices.DeleteFunc(slices.Clone(p.IgnoredGoFiles), func(f string) bool {
		return strings.HasSuffix(f, "_test.go")
	})
	return slices.Concat(p.GoFiles, p.CgoFiles, p.CFiles, p.CXXFiles, p.MFiles, p.HFiles, p.FFiles, p.SFiles,
		p.SwigFiles, p.SwigCXXFiles, p.SysoFiles, p.EmbedFiles, ignored, p.IgnoredOtherFiles, p.InvalidGoFiles)
}

// testFiles are the files only the tests of the package itself use.
func (p *pkg) testFiles() []string {
	return slices.Concat(p.IgnoredGoFiles, p.TestGoFiles, p.XTestGoFiles, p.TestEmbedFiles, p.XTestEmbedFiles)
}

// local reports whether the files of the package can change without go.mod or
// go.sum changing.
func (p *pkg) local(inRepo bool) bool {
	m := p.Module
	return inRepo || m == nil || m.Main || (m.Replace != nil && m.Replace.Version == "")
}

// version names the module of the package and what replaces it.
func (p *pkg) version() string {
	v := p.Module.Path + "@" + p.Module.Version
	if r := p.Module.Replace; r != nil {
		v += " => " + r.Path + "@" + r.Version
	}
	return v
}

// goJSON runs a go command and passes its JSON values to read.
func goJSON(dir string, stderr io.Writer, args []string, read func(decode func(any) error) error) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go %s: %w", args[0], err)
	}
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		if err := read(dec.Decode); err != nil {
			return fmt.Errorf("go %s: %w", args[0], err)
		}
	}
	return nil
}

// list returns the targets and their dependencies, including test variants.
func list(dir string, buildFlags, targets []string, stderr io.Writer) (map[string]*pkg, error) {
	packages := map[string]*pkg{}
	args := slices.Concat([]string{"list", "-e", "-deps", "-test", "-json=" + listFields}, buildFlags, targets)
	err := goJSON(dir, stderr, args, func(decode func(any) error) error {
		p := &pkg{}
		if err := decode(p); err != nil {
			return err
		}
		packages[p.ImportPath] = p
		return nil
	})
	return packages, err
}

type flags struct {
	build []string // flags that change what `go list` reports
	// unknown names a flag that makes the build read files not listed.
	unknown string
	exec    bool
}

// parseFlags reads the build flags of GOFLAGS and the `go test` arguments.
func parseFlags(goflags string, args []string) flags {
	var f flags
	fields, ok := splitQuoted(goflags)
	if !ok {
		return flags{unknown: "an unreadable GOFLAGS", exec: true}
	}
	all := slices.Concat(fields, args)
	for i := 0; i < len(all); i++ {
		if all[i] == "-args" || all[i] == "--args" {
			break
		}
		if !strings.HasPrefix(all[i], "-") {
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(all[i], "-"), "=")
		switch name {
		case "race", "msan", "asan":
			f.build = append(f.build, all[i])
		case "tags", "mod", "modfile", "overlay", "toolexec", "pgo", "exec":
			if !hasValue && i+1 < len(all) {
				i++
				value = all[i]
			}
			switch {
			case name == "tags" || name == "mod":
				f.build = append(f.build, "-"+name+"="+value)
			case name == "exec":
				f.exec = true
			case name != "pgo" || (value != "off" && value != "auto"):
				f.unknown = "-" + name
			}
		}
	}
	return f
}

// splitQuoted splits GOFLAGS the way the go command does: fields are separated
// by white space, and a field starting with a quote ends at the same quote.
func splitQuoted(s string) ([]string, bool) {
	const space = " \t\n\r"
	var fields []string
	for {
		s = strings.TrimLeft(s, space)
		if s == "" {
			return fields, true
		}
		if quote := s[0]; quote == '\'' || quote == '"' {
			field, rest, ok := strings.Cut(s[1:], string(quote))
			if !ok {
				return nil, false
			}
			fields, s = append(fields, field), rest
			continue
		}
		end := strings.IndexAny(s, space)
		if end < 0 {
			end = len(s)
		}
		fields, s = append(fields, s[:end]), s[end:]
	}
}
