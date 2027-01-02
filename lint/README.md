# Lint

`lint/devflow` is the golangci-lint module plugin `devflow`, and its analyzers are in `lint/rules`: `globalstate`, `deferrelease`, `resultcount`, `blankimport`, `packagevar`, `goroutine`, `anyuse`. Every analyzer runs unless `disable` lists it. golangci-lint is not a dependency: the lint command of a repository registers the plugin.

```go
package main

import (
	"fmt"
	"os"

	"github.com/golangci/golangci-lint/v2/pkg/commands"
	"github.com/golangci/plugin-module-register/register"

	"github.com/lablup/devflow/lint/devflow"
)

func main() {
	register.Plugin(devflow.Name, devflow.New)
	if err := commands.Execute(commands.BuildInfo{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
}
```

`.golangci.yml`:

```yaml
version: "2"
linters:
  enable:
    - devflow
  settings:
    custom:
      devflow:
        type: module
        settings:
          goroutine:
            allow: [internal/run]
          anyuse:
            check: [internal/..., cmd/...]
            allow: [internal/api]
          forbid:
            - func: time.Sleep
              message: wait on a channel
            - func: (*example.com/app/db.Pool).Reset
              message: open a pool of its own
          blankimport:
            allow:
              - example.com/driver
          disable:
            - resultcount
```

| Setting | Content |
|---|---|
| `disable` | names of the analyzers that do not run. Unknown and repeated names are errors |
| `forbid` | functions that tests must not call ("`forbid`" below) |
| `blankimport.allow` | import paths that may be imported with `_` ("`blankimport`" below) |
| `packagevar.embed` | directories whose `//go:embed` variables are allowed ("`packagevar`" below) |
| `goroutine.allow` | directories that may start goroutines ("`goroutine`" below) |
| `anyuse.check`, `anyuse.allow` | checked directories and those that may use `any` ("`anyuse`" below) |

Every analyzer skips generated files. `deferrelease`, `resultcount`, `blankimport` and `packagevar` check test files too; `goroutine` and `anyuse` do not. All of them check main packages.

## Directory settings

`packagevar.embed`, `goroutine.allow`, `anyuse.check` and `anyuse.allow` are lists of directories:

- relative to the module root, with `/` as the separator; `.` is the root
- a directory matches only itself; with `/...` at the end it matches itself and everything below it (`./...` is every directory)
- an external test package (`_test`) has the directory of the package it tests
- absolute paths, `..`, `*`, unclean paths and repeated entries are errors

## `globalstate`

Reports the following in `_test.go` files, except generated ones.

- calls of `os.Setenv`, `os.Unsetenv`, `os.Clearenv`, `os.Chdir`
- calls of `Setenv` and `Chdir` of `testing` (`T`, `B`, `F`, `TB`)
- calls of `slog.SetDefault`, `slog.SetLogLoggerLevel`, `log.SetOutput`, `log.SetFlags`, `log.SetPrefix`, and of `SetOutput`, `SetFlags`, `SetPrefix` directly on `log.Default()`
- writes to package variables, including those of other packages: assignment, compound assignment, `++`, `--`, `range` assignment, writes through a field, index or pointer, `delete`, `clear`. Assignments in a `t.Cleanup` that restores the value are reported too
- calls of the `forbid` functions

Not reported:

- the bodies of `init` and of functions and function literals that take a `*testing.M` (`TestMain`), including the function literals inside them. This applies to `forbid` functions too
- local variables and their fields, declarations of package variables, assignments to `_`
- files other than `_test.go`

Only type information is used, and neither aliases nor called functions are followed, so these are missed:

- writes to a package variable through a pointer, map or slice held in a local variable
- `SetOutput`, `SetFlags`, `SetPrefix` on `log.Default()` held in a local variable
- method calls that change a package variable (`cache.Store(...)`), and function calls that take a package variable or its address and change it (`copy`, `json.Unmarshal`)
- functions passed as values without being called (`t.Cleanup(os.Clearenv)`)

## `forbid`

| Key | Required | Content |
|---|---|---|
| `func` | yes | `example.com/pkg.Func`, `(*example.com/pkg.Type).Method` or `(example.com/pkg.Type).Method`, as `types.Func.FullName` prints it, without type parameters |
| `message` | yes | what to do instead |

Name a method by the type that declares it; calls through embedding are found too. A method written without parentheses (`example.com/pkg.Type.Method`) cannot be told apart from a package path: it is accepted and matches nothing. For a function already in the list above, `message` replaces the built-in one. Unknown keys, invalid forms, missing values and a repeated `func` are errors.

## `packagevar`

Reports every package variable, in test files too, except:

- a variable named `Err...` whose value is a call written `errors.New(...)` or `fmt.Errorf(...)`; every name of the line must qualify
- a `//go:embed` variable in a directory of `embed`. Without `embed`, embed variables are reported too

The error constructors are matched by the written form, not by type, so an import of `errors` or `fmt` under another name is reported, and another package imported as `errors` or `fmt` is not. Assignments to an allowed variable are not reported (`globalstate` reports them in tests).

## `goroutine`

Reports, in files other than test files and in packages outside `allow`:

- `go` statements
- calls written `x.Go(f)` or `x.TryGo(f)` with one argument of a function type, such as those of `sync.WaitGroup` and `errgroup.Group`

The second form does not tell what the callee does: one that starts no goroutine is reported too. Missed: `Go` methods with more arguments, `time.AfterFunc`, `context.AfterFunc`, and any other function that starts a goroutine itself.

## `anyuse`

Reports `any` and `interface{}` (an interface with no method and no type set) in files other than test files. `check` lists the checked directories, every package if empty. `allow` lists the packages that may use `any`, such as those at the boundary of an API that takes or returns it.

Not reported: a generic constraint that is `any` or `interface{}` itself, the parameter of a method `Scan(any) error`, and a name `any` that the code declares.

Only what is written is checked, so these are missed: an alias of `any` declared in an unchecked or allowed package, and values whose type is `any` without the word, such as an element of a `map[string]any` of another package or an argument of a `...any` parameter.

## `deferrelease`

Reports the following.

- a call of `Unlock`, `RUnlock`, `Close`, `Rollback`, `Release` or of a cancel function outside `defer`
- `Lock` or `RLock` whose next statement is not the deferred `Unlock` or `RUnlock` of the same receiver
- a cancel function of `context.WithCancel`, `WithTimeout`, `WithDeadline`, `WithCancelCause` whose next statement is not `defer cancel()`

Not reported:

- a release call on a field of the receiver in a method named `Close` or `Stop`
- a cancel function that the function returns, assigns to a field or puts in a composite literal, without its `defer`
- calls in a function literal that is deferred or passed to a method named `Cleanup`

Only the syntax is used, so these are missed:

- releases under other names (`Stop`, `Done`, `Free`), and `TryLock`, `TryRLock`
- method values called later (`unlock := mu.Unlock; unlock()`), and arguments of a deferred call (`defer log(c.Close())`)
- cancel functions of other constructors (`WithTimeoutCause`, `signal.NotifyContext`), of `context` imported under another name, and of `var ctx, cancel = ...`
- a labeled `Lock`
- function literals outside function declarations (package variables)

Names alone decide, so these are reported although nothing may leak:

- any method with a release name, whatever it does
- a release in a function literal that is returned or called later
- a call of any function with the name of a cancel function of the same file

## `resultcount`

Reports a function, function literal, function type or interface method with three or more results, unless they are `(T, bool, error)`. Signatures that another package dictates, such as an implementation of `net.PacketConn`, are reported too. `bool` and `error` are compared by name, so an alias of them is reported.

## `blankimport`

Reports `import _ "pkg"` unless `blankimport.allow` lists the import path exactly; subpackages of a listed path are not allowed by it. Without `allow` every blank import is reported. Empty and repeated values are errors.

## Adding a rule

1. Add a constructor that returns an `*analysis.Analyzer` in `lint/rules/<name>.go`. Take the files from `sourceFiles`, which leaves out generated files, and say in the message what to do instead.
2. Add it to `analyzers` in `lint/devflow`; `disable` takes its `Name`. If it needs settings, add a key to `settings` and check it in `New`.
3. Add examples with `// want` comments in `lint/rules/testdata/src/<name>/` and an `analysistest` test. Include cases that must not be reported.
4. Describe the rule, its exceptions and settings in this document.

Do not add golangci-lint as a dependency.
