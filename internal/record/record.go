// Package record stores which targets have passed, and how long they took.
package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/lablup/devflow/internal/jsonfile"
)

// Version is the record format version.
const Version = 1

// File is the record of one check, stored at <dir>/<check>.json.
type File struct {
	Version int    `json:"version"`
	Check   string `json:"check"`
	// Entries is keyed by target hash.
	Entries map[string]Entry `json:"entries"`
	// Timings holds seconds per target name.
	Timings map[string]float64 `json:"timings"`
}

// Entry is one recorded pass.
type Entry struct {
	Target   string    `json:"target"`
	PassedAt time.Time `json:"passed_at"`
	Commit   string    `json:"commit"`
}

// Path returns the record file of a check. check must be a valid check name.
func Path(dir, check string) string {
	return filepath.Join(dir, check+".json")
}

// Read loads the record of a check. A missing file is an empty record.
func Read(dir, check string) (*File, error) {
	path := Path(dir, check)
	var f File
	err := jsonfile.Read(path, &f)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		f = File{Version: Version, Check: check}
	case err != nil:
		return nil, err
	case f.Version != Version:
		return nil, fmt.Errorf("%s: unsupported record version %d", path, f.Version)
	case f.Check != check:
		return nil, fmt.Errorf("%s: record is for check %q", path, f.Check)
	}
	if f.Entries == nil {
		f.Entries = map[string]Entry{}
	}
	if f.Timings == nil {
		f.Timings = map[string]float64{}
	}
	return &f, nil
}

// Write stores the record in dir.
func Write(dir string, f *File) error {
	return jsonfile.Write(Path(dir, f.Check), f)
}
