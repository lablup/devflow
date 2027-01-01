package node

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Command runs the command in dir and reports whether it exited with 0.
func Command(dir string, command []string, stdout, stderr io.Writer) bool {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, stdout, stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "devflow: %s: %v\n", command[0], err)
		return false
	}
	return true
}

// Request is one Vitest run.
type Request struct {
	Root, Dir string
	Args      []string
	// Related are absolute paths. Only their tests run.
	Related []string
	// Files are absolute paths of test files. Only they run.
	Files []string
	// Exclude are paths relative to Dir of files that the filter of Files
	// would match too.
	Exclude []string
	// Shard is "<i>/<n>" for a shard of a run of every test, or empty.
	Shard string
}

// Report is the outcome of a Vitest run.
type Report struct {
	// Tests is the number of tests that ran.
	Tests int
	// Failed and Skipped name tests as "<file> > <test>". Failed also names the
	// files that failed without a failed test.
	Failed, Skipped []string
	// Problem is why the run did not pass, or empty.
	Problem string
}

// output is the part of the JSON reporter's output that is read.
type output struct {
	Success     *bool `json:"success"`
	TestResults []struct {
		Name             string `json:"name"`
		Status           string `json:"status"`
		AssertionResults []struct {
			FullName string `json:"fullName"`
			Status   string `json:"status"`
		} `json:"assertionResults"`
	} `json:"testResults"`
}

// escapeGlob makes a glob that matches only the path.
func escapeGlob(path string) string {
	var b strings.Builder
	for _, r := range path {
		if strings.ContainsRune(`\*?[]{}()!@+|`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// binary finds the installed Vitest of dir, looking upwards as far as root.
func binary(root, dir string) (string, error) {
	for at := dir; ; at = filepath.Dir(at) {
		path := filepath.Join(at, "node_modules", ".bin", "vitest")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
		if at == root || at == filepath.Dir(at) {
			return "", errors.New("vitest is not installed: no node_modules/.bin/vitest from the directory of the check up to the repository root")
		}
	}
}

// Vitest runs the installed Vitest. An error means that it could not run.
func Vitest(req Request, stdout, stderr io.Writer) (Report, error) {
	r := Report{Failed: []string{}, Skipped: []string{}}
	vitest, err := binary(req.Root, req.Dir)
	if err != nil {
		return r, err
	}
	temp, err := os.MkdirTemp("", "devflow-vitest-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(temp)
	file := filepath.Join(temp, "report.json")

	args := []string{"run"}
	if len(req.Related) > 0 {
		// Finding no related test is a pass.
		args = append(append([]string{"related"}, req.Related...), "--run", "--passWithNoTests")
	}
	if len(req.Files) > 0 {
		// A file that the configuration does not include is a pass.
		args = append(append(args, req.Files...), "--passWithNoTests")
		for _, f := range req.Exclude {
			args = append(args, "--exclude="+escapeGlob(f))
		}
	}
	if req.Shard != "" {
		args = append(args, "--shard="+req.Shard)
	}
	args = append(args, "--reporter=default", "--reporter=json", "--outputFile.json="+file)
	cmd := exec.Command(vitest, append(args, req.Args...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = req.Dir, stdout, stderr
	runErr := cmd.Run()
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return r, runErr
	}

	data, err := os.ReadFile(file)
	var out output
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err != nil || out.Success == nil {
		r.Problem = "Vitest wrote no report"
		return r, nil
	}
	found := 0
	for _, f := range out.TestResults {
		name := f.Name
		if rel, err := filepath.Rel(req.Dir, f.Name); err == nil {
			name = filepath.ToSlash(rel)
		}
		failed := len(r.Failed)
		for _, a := range f.AssertionResults {
			found++
			switch a.Status {
			case "passed":
				r.Tests++
			case "failed":
				r.Tests++
				r.Failed = append(r.Failed, name+" > "+a.FullName)
			default: // skipped, pending, todo
				r.Skipped = append(r.Skipped, name+" > "+a.FullName)
			}
		}
		if f.Status == "failed" && len(r.Failed) == failed {
			r.Failed = append(r.Failed, name)
		}
	}
	slices.Sort(r.Failed)
	slices.Sort(r.Skipped)
	switch {
	case len(r.Failed) > 0:
		r.Problem = "tests failed"
	case runErr != nil:
		r.Problem = "Vitest failed without a failed test: " + runErr.Error()
	case !*out.Success:
		r.Problem = "Vitest reported no success"
	case len(req.Related) == 0 && len(req.Files) == 0 && found == 0:
		r.Problem = "a run of every test found no test"
	}
	return r, nil
}
