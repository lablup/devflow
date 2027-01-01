// Package gitrepo reads the git repository that devflow runs in.
package gitrepo

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func git(dir string, args ...string) ([]byte, error) {
	return gitEnv(dir, nil, args...)
}

// gitEnv runs git with variables added to the environment.
func gitEnv(dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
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

// Uncommitted reports whether the working tree or the index differs from HEAD,
// untracked files included.
func Uncommitted(root string) (bool, error) {
	out, err := git(root, "status", "--porcelain", "--untracked-files=normal")
	return len(out) > 0, err
}

func resolveCommit(root, ref string) (string, error) {
	out, err := git(root, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("git ref %q not found", ref)
	}
	return strings.TrimSpace(string(out)), nil
}

// MergeBase returns the merge base of ref and HEAD.
func MergeBase(root, ref string) (string, error) {
	commit, err := resolveCommit(root, ref)
	if err != nil {
		return "", err
	}
	out, err := git(root, "merge-base", commit, "HEAD")
	if err != nil {
		return "", fmt.Errorf("no merge base of %q and HEAD (a shallow clone lacks history): %w", ref, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Change is a file that differs between two commits.
type Change struct {
	Path    string // relative to the repository root
	Deleted bool
}

// Changes lists the files that differ between two commits. A rename is a
// deletion and an addition.
func Changes(root, from, to string) ([]Change, error) {
	out, err := git(root, "diff-tree", "-r", "-z", "--no-renames", "--name-status", "--end-of-options", from, to)
	if err != nil {
		return nil, err
	}
	// Status and path alternate, each ended by NUL.
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	var changes []Change
	for i := 0; i+1 < len(fields); i += 2 {
		changes = append(changes, Change{Path: fields[i+1], Deleted: fields[i] == "D"})
	}
	return changes, nil
}

// Files lists the regular files of the commit, relative to the repository root.
// Symbolic links and submodules are not among them.
func Files(root, commit string) ([]string, error) {
	out, err := git(root, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", commit)
	if err != nil {
		return nil, err
	}
	var files []string
	// Each entry is "<mode> <type> <object>\t<path>", ended by NUL.
	for entry := range strings.SplitSeq(string(out), "\x00") {
		if meta, name, ok := strings.Cut(entry, "\t"); ok && strings.HasPrefix(meta, "100") {
			files = append(files, name)
		}
	}
	return files, nil
}

// Export writes the files of the commit below dir, leaving the index and the
// working tree of the repository alone.
func Export(root, commit, dir string) error {
	index, err := os.MkdirTemp("", "devflow-index-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(index)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(index, "index")}
	if _, err := gitEnv(root, env, "read-tree", commit); err != nil {
		return err
	}
	_, err = gitEnv(root, env, "checkout-index", "--all", "--prefix="+dir+string(filepath.Separator))
	return err
}

// FileAt reads the file at name, relative to the repository root, as of ref.
// found is false if the ref exists and has no such file.
func FileAt(root, ref, name string) (data []byte, found bool, err error) {
	commit, err := resolveCommit(root, ref)
	if err != nil {
		return nil, false, err
	}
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
