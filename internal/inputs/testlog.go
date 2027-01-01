package inputs

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// LogPath is the test log of the package in dir, below logDir.
func LogPath(logDir, dir string) string {
	return filepath.Join(logDir, fmt.Sprintf("%x.log", sha256.Sum256([]byte(resolve(dir)))))
}

// CanLog reports whether `go test` can be wrapped to collect test logs.
func CanLog(dir string, args []string) (bool, error) {
	env, err := goEnv(dir, []string{"GOFLAGS", "GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH"})
	if err != nil {
		return false, err
	}
	return runtime.GOOS != "windows" && env["GOOS"] == env["GOHOSTOS"] && env["GOARCH"] == env["GOHOSTARCH"] &&
		!parseFlags(env["GOFLAGS"], args).exec, nil
}

const logHeader = "# test log\n"

// maxViolations bounds the reasons listed for one target.
const maxViolations = 5

// CheckLog reads the test log of a target that ran with temp as its temporary
// directory. It returns why the target cannot be recorded, or "" if the hash
// covers everything the log lists.
func (s *Set) CheckLog(name, path, temp string) string {
	t := s.Targets[name]
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "no test log"
	}
	if err != nil || !bytes.HasPrefix(data, []byte(logHeader)) || data[len(data)-1] != '\n' {
		return "incomplete test log"
	}
	var violations []string
	add := func(v string) {
		if !slices.Contains(violations, v) {
			violations = append(violations, v)
		}
	}
	temp = resolve(temp)
	pwd := t.Dir
	for line := range strings.SplitSeq(string(data[len(logHeader):]), "\n") {
		if line == "" {
			continue
		}
		op, arg, found := strings.Cut(line, " ")
		if !found {
			return "incomplete test log"
		}
		// Not cleaned: ".." applies to the target of a symbolic link.
		full := arg
		if !filepath.IsAbs(full) {
			full = pwd + string(filepath.Separator) + arg
		}
		// The log starts at m.Run: a directory changed before it is not
		// logged, and then a relative name is not found in the package.
		lost := false
		if pwd == t.Dir && !filepath.IsAbs(arg) && (op == "open" || op == "stat") {
			_, err := os.Stat(full)
			lost = errors.Is(err, os.ErrNotExist)
		}
		switch op {
		case "getenv":
			if !slices.Contains(s.env, arg) {
				add("reads environment variable " + arg)
			}
		case "chdir":
			pwd = full
		case "open", "stat":
			// Both the name and what it links to must be covered.
			clean := filepath.Clean(full)
			for _, p := range []string{filepath.Join(resolve(filepath.Dir(clean)), filepath.Base(clean)), resolve(full)} {
				v := s.violation(t, op, p, temp)
				if v == "" && lost {
					v = missingFile(t, p)
				}
				if v != "" {
					add(v)
					break
				}
			}
		default:
			return "incomplete test log"
		}
	}
	if n := len(violations) - maxViolations; n > 0 {
		violations = append(violations[:maxViolations], fmt.Sprintf("and %d more", n))
	}
	return strings.Join(violations, "; ")
}

// violation says why an access of path is not covered, or returns "". It names
// paths inside the repository only.
func (s *Set) violation(t *Target, op, path, temp string) string {
	below := func(dir string) bool { return within(path, dir) }
	// t.files may be outside the repository: a module replaced by a local path.
	if path == os.DevNull || t.files[path] || slices.ContainsFunc(s.toolchain, below) {
		return ""
	}
	// The repository comes first: it may be below a temporary directory.
	if !within(path, t.root) {
		if below(temp) {
			return ""
		}
		// A directory may be looked at, but not listed: one that was there
		// when it was hashed, or that is there now at a missing path.
		if state, ok := s.outside[path]; ok && (op == "stat" || state != directory && !isDir(path)) {
			return ""
		}
		return "reads a path outside the repository"
	}
	if below(t.testdata) || (op == "stat" && t.dirs[path]) {
		return ""
	}
	rel, err := filepath.Rel(t.root, path)
	if err != nil {
		return "reads a path that is not hashed"
	}
	rel = filepath.ToSlash(rel)
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return missingFile(t, path)
	case info.IsDir() && op == "open":
		return "lists directory " + rel
	}
	return "reads " + rel + ", which is not hashed"
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// missingFile is the reason for a file that is not there.
func missingFile(t *Target, path string) string {
	rel, err := filepath.Rel(t.root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "looks for a missing file"
	}
	return "looks for a missing file " + filepath.ToSlash(rel)
}
