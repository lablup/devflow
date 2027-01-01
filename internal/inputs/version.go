package inputs

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"sync"
)

// devflowVersion identifies the running devflow: its build information, or the
// digest of the executable when that does not identify the source.
var devflowVersion = sync.OnceValues(func() (string, error) {
	if info, ok := debug.ReadBuildInfo(); ok {
		version := info.Main.Version
		if version == "(devel)" {
			version = ""
		}
		revision, modified := "", strings.HasSuffix(version, "+dirty")
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				revision = s.Value
			case "vcs.modified":
				modified = modified || s.Value == "true"
			}
		}
		// Only a build of the devflow module describes devflow.
		if info.Main.Path == "github.com/lablup/devflow" && !modified && version+revision != "" {
			return version + " " + revision, nil
		}
	}
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("executable %x", h.Sum(nil)), nil
})
