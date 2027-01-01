// Package gitrepo reads the git repository that devflow runs in.
package gitrepo

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			err = errors.New(msg)
		}
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return stdout.Bytes(), nil
}

// Root returns the top directory of the working tree containing dir.
func Root(dir string) (string, error) {
	out, err := git(dir, "rev-parse", "--show-toplevel")
	return strings.TrimRight(string(out), "\r\n"), err
}

// Head returns the commit checked out in dir.
func Head(dir string) (string, error) {
	out, err := git(dir, "rev-parse", "--verify", "HEAD")
	return strings.TrimSpace(string(out)), err
}

// FileAt reads the file at name, relative to the repository root, as of ref.
// found is false if the ref exists and has no such file.
func FileAt(root, ref, name string) (data []byte, found bool, err error) {
	out, err := git(root, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return nil, false, fmt.Errorf("git ref %q not found", ref)
	}
	commit := strings.TrimSpace(string(out))
	entry, err := git(root, "ls-tree", "--full-tree", commit, "--", name)
	if err != nil || len(entry) == 0 {
		return nil, false, err
	}
	if !bytes.HasPrefix(entry, []byte("100")) {
		return nil, false, fmt.Errorf("%s at %q is not a regular file", name, ref)
	}
	data, err = git(root, "cat-file", "blob", commit+":"+name)
	return data, err == nil, err
}
