package layers

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// Version returns base with a hash of the running executable and a hash of the configuration
// file and the layer files. config is relative to the module root, the nearest directory with a
// go.mod from the working directory up.
//
// A lint command passes it as the version of golangci-lint. golangci-lint salts its cache with
// the version alone when there is one, so both a change of the code and a change of the layer
// files have to change it.
func Version(base, config string) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return version(base, config, ".", executable)
}

func version(base, config, workDir, executable string) (string, error) {
	root, err := ModuleRoot(workDir)
	if err != nil {
		return "", err
	}
	_, _, sources, err := read(root, config)
	if err != nil {
		return "", err
	}
	code := sha256.New()
	f, err := os.Open(executable)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(code, f); err != nil {
		return "", err
	}
	data := sha256.New()
	for _, s := range sources {
		// The length keeps the bytes of one file apart from the name of the next.
		data.Write(fmt.Appendf(nil, "%s %d\n", s.path, len(s.raw)))
		data.Write(s.raw)
	}
	return base + "+bin." + hex.EncodeToString(code.Sum(nil)) + ".layers." + hex.EncodeToString(data.Sum(nil)), nil
}
