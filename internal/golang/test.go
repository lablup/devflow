package golang

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"

	"github.com/lablup/devflow/internal/result"
)

type event struct {
	Action  string
	Package string
	Test    string
	Elapsed float64
	Output  string
}

// Test runs `go test -json` on the packages, writing its output to stdout.
// flags are the ones go test knows that devflow adds.
//
// It returns the outcome of each package that reported one, in the order of
// packages. failure describes the failed exit of go test and is empty when it
// succeeded.
func Test(dir string, packages, flags, args []string, stdout, stderr io.Writer) (targets []result.Target, failure string, err error) {
	// Packages come before args: after a flag go test does not know, the rest
	// of the line goes to the test binary.
	cmd := exec.Command("go", slices.Concat([]string{"test", "-json"}, flags, packages, args)...)
	cmd.Dir = dir
	cmd.Stderr = stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err := cmd.Start(); err != nil {
		return nil, "", fmt.Errorf("go test: %w", err)
	}
	c := newCollector(packages)
	readErr := c.read(pipe, stdout)
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, "", fmt.Errorf("go test: %w", readErr)
	}
	var exit *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exit) {
		return nil, "", fmt.Errorf("go test: %w", waitErr)
	}
	if waitErr != nil {
		failure = "go test: " + waitErr.Error()
		if len(c.others) > 0 {
			failure += " (failed packages outside the targets: " + strings.Join(c.others, ", ") + ")"
		}
	}
	return c.targets(), failure, nil
}

type collector struct {
	packages []string
	results  map[string]*result.Target
	// others lists failed packages that are not in packages.
	others []string
}

func newCollector(packages []string) *collector {
	c := &collector{packages: packages, results: map[string]*result.Target{}}
	for _, name := range packages {
		c.results[name] = &result.Target{Name: name, FailedTests: []string{}, SkippedTests: []string{}}
	}
	return c
}

func (c *collector) read(r io.Reader, out io.Writer) error {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			var e event
			if json.Unmarshal(line, &e) != nil {
				out.Write(line)
			} else {
				io.WriteString(out, e.Output)
				c.add(e)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (c *collector) add(e event) {
	t := c.results[e.Package]
	if t == nil {
		if e.Action == "fail" && e.Test == "" && e.Package != "" {
			c.others = append(c.others, e.Package)
		}
		return
	}
	if e.Test != "" {
		switch e.Action {
		case "fail":
			t.FailedTests = append(t.FailedTests, e.Test)
		case "skip":
			t.SkippedTests = append(t.SkippedTests, e.Test)
		}
		return
	}
	switch e.Action {
	case "pass", "skip": // skip: the package has no test files
		t.Result, t.Seconds = result.Pass, e.Elapsed
	case "fail":
		t.Result, t.Seconds = result.Fail, e.Elapsed
	}
}

func (c *collector) targets() []result.Target {
	out := []result.Target{}
	for _, name := range c.packages {
		if t := c.results[name]; t.Result != "" {
			out = append(out, *t)
		}
	}
	return out
}
