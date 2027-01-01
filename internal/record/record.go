// Package record stores which targets have passed, and how long they took.
package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/lablup/devflow/internal/jsonfile"
)

// Version is the record format version.
const Version = 1

// TTL is how long a recorded pass counts.
const TTL = 7 * 24 * time.Hour

// Expired reports whether the entry does not count at now: it is too old, or
// dated after now.
func (e Entry) Expired(now time.Time) bool {
	return now.Sub(e.PassedAt) >= TTL || e.PassedAt.After(now)
}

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

// Read loads the record of a check. A missing file is an empty record, and so
// is a file of another format version, which is reported on notice.
func Read(dir, check string, notice io.Writer) (*File, error) {
	path := Path(dir, check)
	empty := File{Version: Version, Check: check}
	var f File
	var header struct {
		Version int `json:"version"`
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		f = empty
	case err != nil:
		return nil, err
	case json.Unmarshal(data, &header) == nil && header.Version != Version:
		fmt.Fprintf(notice, "devflow: ignoring the %s record of format version %d\n", check, header.Version)
		f = empty
	default:
		if err := jsonfile.Read(path, &f); err != nil {
			return nil, err
		}
		if f.Check != check {
			return nil, fmt.Errorf("%s: record is for check %q", path, f.Check)
		}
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
