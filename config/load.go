package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lablup/devflow/internal/gitrepo"
)

// Load reads the configuration of the repository at root.
//
// With an empty ref the working tree file is read. Otherwise the file of that
// git ref is read; if the ref exists but has no file, the working tree file is
// read and fallback is true.
func Load(root, ref string) (cfg *Config, fallback bool, err error) {
	var data []byte
	found := false
	if ref != "" {
		data, found, err = gitrepo.FileAt(root, ref, FileName)
		if err != nil {
			return nil, false, err
		}
		fallback = !found
	}
	if !found {
		data, err = os.ReadFile(filepath.Join(root, FileName))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fallback, fmt.Errorf("%s not found at the repository root", FileName)
		}
		if err != nil {
			return nil, fallback, err
		}
	}
	cfg, err = Parse(data)
	return cfg, fallback, err
}
