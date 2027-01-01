package golang

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// buildFlags are the flags of `go build` that change what is built. The value
// says whether the flag takes one. -n, which builds nothing, is not among them.
var buildFlags = map[string]bool{
	"a": false, "asan": false, "buildvcs": false, "cover": false, "linkshared": false,
	"modcacherw": false, "msan": false, "race": false, "trimpath": false,
	"asmflags": true, "buildmode": true, "compiler": true, "covermode": true, "coverpkg": true,
	"gccgoflags": true, "gcflags": true, "installsuffix": true, "ldflags": true, "mod": true,
	"modfile": true, "overlay": true, "p": true, "pgo": true, "pkgdir": true, "tags": true,
	"toolexec": true,
}

// BuildFlags picks the build flags out of the arguments of `go test`. The other
// arguments belong to the tests. GOFLAGS needs no handling: go reads it itself.
func BuildFlags(args []string) []string {
	flags := []string{}
	for i := 0; i < len(args); i++ {
		// What follows goes to the test binary.
		if args[i] == "-args" || args[i] == "--args" || args[i] == "--" {
			break
		}
		flag, found := strings.CutPrefix(args[i], "-")
		if !found {
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimPrefix(flag, "-"), "=")
		takesValue, known := buildFlags[name]
		if !known {
			continue
		}
		flags = append(flags, args[i])
		if takesValue && !hasValue && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return flags
}

// Build compiles the packages matching the patterns with the build flags among
// args, without writing what it builds. Test files are not compiled. failure
// describes a failed build and is empty when it succeeded.
func Build(dir string, patterns, args []string, stdout, stderr io.Writer) (failure string, err error) {
	flags := BuildFlags(args)
	l, err := list(dir, flags, patterns, stderr)
	if err != nil {
		return "", err
	}
	if err := l.unmatched(patterns); err != nil {
		return "", err
	}
	// go build fails on a package of tests only that is named, not matched by
	// "...".
	names := importPaths(slices.DeleteFunc(l.packages, func(p Package) bool { return p.testOnly() }))
	if len(names) == 0 {
		return "", nil
	}
	// Without -o, a single main package is written to the directory.
	cmd := exec.Command("go", slices.Concat([]string{"build", "-o", os.DevNull}, flags, names)...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "go build: " + err.Error(), nil
	}
	if err != nil {
		return "", fmt.Errorf("go build: %w", err)
	}
	return "", nil
}
