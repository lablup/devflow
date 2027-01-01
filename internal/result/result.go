// Package result defines the outcome of running one group of a plan.
package result

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/lablup/devflow/internal/jsonfile"
)

// Version is the result format version.
const Version = 4

// Target results.
const (
	Pass = "pass"
	Fail = "fail"
)

// File is the output of `devflow run` or `devflow build`.
type File struct {
	Version int    `json:"version"`
	Check   string `json:"check"`
	Commit  string `json:"commit"`
	Group   string `json:"group"`
	// StartedAt is when the run started.
	StartedAt time.Time `json:"started_at"`
	Targets   []Target  `json:"targets"`
	// Build is Pass or Fail in the result of `devflow build`, which has no
	// group and no targets. It is empty otherwise.
	Build string `json:"build"`
	// Error is why the run failed when no target did. It is empty otherwise.
	Error string `json:"error"`
}

// Target is the outcome of one target.
type Target struct {
	Name         string   `json:"name"`
	Result       string   `json:"result"`
	Seconds      float64  `json:"seconds"`
	FailedTests  []string `json:"failed_tests"`
	SkippedTests []string `json:"skipped_tests"`
	// Tests is the number of tests that ran, for a Vitest target only.
	Tests *int `json:"tests,omitempty"`
	// NotRecorded is why the pass cannot be recorded, or empty.
	NotRecorded string `json:"not_recorded"`
}

// Named is a result file with the path it was read from.
type Named struct {
	Path string
	File
}

// ReadDir loads every *.json file below dir. A missing dir has no results.
func ReadDir(dir string) ([]Named, error) {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var files []Named
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		f := Named{Path: path}
		if err := jsonfile.Read(path, &f.File); err != nil {
			return err
		}
		if f.Version != Version {
			return fmt.Errorf("%s: unsupported result version %d", path, f.Version)
		}
		if f.Build != "" && (f.Build != Pass && f.Build != Fail || f.Group != "" || len(f.Targets) > 0) {
			return fmt.Errorf("%s: invalid build result", path)
		}
		for _, t := range f.Targets {
			if t.Result != Pass && t.Result != Fail {
				return fmt.Errorf("%s: target %q has unknown result %q", path, t.Name, t.Result)
			}
		}
		files = append(files, f)
		return nil
	})
	return files, err
}
