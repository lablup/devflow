package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"

	"github.com/lablup/devflow/internal/inputs"
)

// testExec is the command that `go test -exec` runs each test binary with.
const testExec = "test-exec"

// testExecCommand replaces itself with the test binary, asking it to write the
// test log of the package it runs in.
func testExecCommand(_ env, args []string) error {
	if len(args) < 2 {
		return errors.New("usage: devflow test-exec <log directory> <test binary> [args]")
	}
	// go test runs it in the package directory.
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	logFlag := "-test.testlogfile=" + inputs.LogPath(args[0], dir)
	return syscall.Exec(args[1], slices.Concat([]string{args[1], logFlag}, args[2:]), os.Environ())
}

// execFlag is the `go test` flag that wraps test binaries with testExec.
func execFlag(logDir string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	words := []string{self, testExec, logDir}
	for i, w := range words {
		quote := "'"
		if strings.Contains(w, quote) {
			quote = `"`
		}
		if strings.Contains(w, quote) {
			return "", fmt.Errorf("cannot quote a path with both kinds of quotes")
		}
		words[i] = quote + w + quote
	}
	return "-exec=" + strings.Join(words, " "), nil
}
