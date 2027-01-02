# Lint

`lint/devflow` is the golangci-lint module plugin `devflow`, and its analyzers are in `lint/rules`: `globalstate`, `deferrelease`, `resultcount`, `blankimport`, `concretetype`, `packagevar`, `goroutine`, `anyuse`, `siblingimport`, `layerimport`. Every analyzer runs unless `disable` lists it. golangci-lint is not a dependency: the lint command of a repository registers the plugin.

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
          concretetype:
            types: [internal/store/..., internal/clients/...]
            assembly: [internal/server/app]
            remaining:
              - package: internal/api/user
                uses: ["Handler: internal/store/user.Store"]
          siblingimport:
            groups:
              - dir: internal/domain
                shared: [entity, errcode]
            test_suffixes: [test, storetest]
          disable:
            - resultcount
```

| Setting | Content |
|---|---|
| `disable` | names of the analyzers that do not run. Unknown and repeated names are errors |
| `forbid` | functions that tests must not call ("`forbid`" below) |
| `blankimport.allow` | import paths that may be imported with `_` ("`blankimport`" below) |
| `concretetype` | implementation packages and the violations left ("`concretetype`" below) |
| `packagevar.embed` | directories whose `//go:embed` variables are allowed ("`packagevar`" below) |
| `goroutine.allow` | directories that may start goroutines ("`goroutine`" below) |
| `anyuse.check`, `anyuse.allow` | checked directories and those that may use `any` ("`anyuse`" below) |
| `siblingimport` | directories of features that must not import each other ("`siblingimport`" below) |
| `layerimport.config` | configuration file of the layer files ("`layerimport`" below) |

Every analyzer skips generated files. `deferrelease`, `resultcount`, `blankimport`, `packagevar` and `siblingimport` check test files too, and so does `layerimport` unless `test_files` is `unchecked`; `concretetype`, `goroutine` and `anyuse` do not. All of them check main packages.

## Directory settings

`packagevar.embed`, `goroutine.allow`, `anyuse.check`, `anyuse.allow`, `concretetype.types` and `concretetype.assembly` are lists of directories:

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

## `concretetype`

Reports a struct field, parameter or result that uses an implementation type of another package, so that the using package defines the interface it needs.

An implementation type is a struct with an exported method (including pointer receivers and methods of embedded fields), defined in a package of `types`. Interfaces, structs without exported methods and types that are not structs are not. Aliases are resolved, and a generic type counts as its declaration.

Checked are the type expressions of the fields (embedded ones too) of every struct type, and of the parameters and results of every function type: functions, methods, function literals, function types and interface methods. This includes names inside pointers, slices, maps, channels and type arguments.

Not checked: receivers, the package that defines the type, the `assembly` packages, test files and generated files.

| Key | Content |
|---|---|
| `types` | packages that define implementation types. Nothing is reported if empty |
| `assembly` | packages that construct and connect the implementations |
| `remaining` | violations that are not fixed yet: `package` is one directory, `uses` are `<declaration>: <directory>.<type>` |

Directories are written as in "Directory settings" above; `package` and the directory of a use are one directory, without `/...`. Invalid directories or forms, missing values, and a repeated `package` or use are errors. `remaining` is a list because golangci-lint lowercases map keys of settings and splits them at `.`.

The declaration is the enclosing top level one: the type, function or variable name (the first of several), or `<receiver type>.<method>`. Copy it with the type from the report into `remaining`; one entry covers every such position in the declaration.

The entries of a package without a violation are reported together, with the lines to delete, at the package clause of its first product file. Entries for an `assembly` package, or for types the package defines itself, are reported this way. Entries of a package that is not checked (removed, renamed, excluded from the run, or with test files only) are never reported. Neither are those of a package with a product Go file that build constraints leave out of the run, as its uses are not seen; new violations in the other files are still reported.

golangci-lint keeps one report per line by default (`issues.uniq-by-line`), so of several violations on a line, such as `func New(a *store.A, b *store.B)`, only one shows. Set it to false to see all of them:

```yaml
issues:
  uniq-by-line: false
```

Missed:

- types of local variables, package variables and constants, composite literals, type assertions and conversions
- type parameter constraints
- a type behind another name: `type P = *store.Store`, `type List []*store.Store`, `type Local store.Store`, or a struct of an unlisted package that embeds an implementation
- inferred types that are not written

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

## `siblingimport`

Reports, at the import line, an import of a package of another feature of the same group. A group is a directory; each directory directly below it is one feature, and the packages below that directory belong to the feature. Test files are checked; generated files are not.

| Key | Content |
|---|---|
| `groups[].dir` | the directory of a group, relative to the module root, without `/...`. Required |
| `groups[].shared` | names of directories directly below `dir` that every feature may import |
| `test_suffixes` | suffixes of the names of test-support packages |

Nothing is reported if `groups` is empty. A missing `dir`, a repeated one, and a `shared` or `test_suffixes` value that is empty, repeated or has a `/` are errors.

- The package of `dir` itself belongs to no feature: it must not import the features, and every package may import it.
- Packages of the `shared` directories are not checked.
- Imports of packages of other groups, of no group and of other modules are not reported.
- Of nested groups the innermost one applies to a package.

A test-support package is a package below a feature directory whose last element is the feature name followed by one of `test_suffixes`: with the suffix `storetest`, `session/sessionstoretest` of the feature `session`. Only test files and other test-support packages may import it from another feature; its own feature imports it freely. A name that only ends in a suffix (`latest`) does not make one.

## `layerimport`

Puts the packages of a module into boxes and reports a package in no box or in two, and an import that the boxes refuse. The only setting is `layerimport.config`, the configuration file relative to the module root (a clean path, no `..`). Nothing is reported if it is empty.

```yaml
linters:
  settings:
    custom:
      devflow:
        type: module
        settings:
          layerimport:
            config: arch/layers.yaml
```

The package `lint/layers` reads the files and judges an import (`Load`, `Map.Of`, `Map.Import`) for other checks, and checks a whole module ("The whole module" below).

### Configuration file

Unknown keys are errors.

| Key | Content |
|---|---|
| `root` | checked directory, relative to the module root; default `.`. Packages outside it and imports that leave it are not checked |
| `dir` | directory of the layer files, relative to the directory of the configuration file; default that directory |
| `layers` | names of the layers from the top one to the bottom one. Required |
| `servers` | names of the servers. If set, the `server` and `servers` values of the layer files must be among them |
| `test_layer` | layer of the helpers of tests, one of `layers`. Its boxes come before every other box, have no import limit and may be imported by every test file |
| `test_files` | `checked` (default) or `unchecked`: the imports of test files are not judged |

### Layer files

Every `*.yaml` of `dir` except the configuration file is a layer file. Unknown keys are errors. A file has a `layer` with boxes, or a `server` without boxes (the description of a server, which this check does not use).

```yaml
title: {en: Entry layer}
layer: entry
boxes:
  - id: web
    label: {en: HTTP handlers}
    packages: ["web/**"]
    imports: [logic]
    test_imports: [store]
    isolated: true
violations:
  - {from: web/legacy, to: store/user, reason: goes away with the legacy page}
```

| Key | Content |
|---|---|
| `title`, `label` | optional texts by language |
| `layer`, `server` | one of the two |
| `boxes[].id` | name of the box, unique over all files |
| `boxes[].packages` | package paths under `root`: `*` stands for a part of one element, `**` for any number of elements, `.` is the root itself |
| `boxes[].imports` | boxes the packages may import; `"*"` is every other box. A package may always import its own box unless it is isolated |
| `boxes[].test_imports` | boxes the test files may import besides `imports`; `"*"` is every other box |
| `boxes[].isolated` | refuses imports between different packages of the box, parents and children included. Test files may import them if `test_imports` has the id of the box; `imports` must not have it |
| `boxes[].servers`, `state`, `calls` | servers that use the box; `planned` or `deprecated`; boxes called through a port. A call allows no import |
| `violations` | imports that the boxes refuse and that are not fixed yet. `from` and `to` are one package path under `root` each, without wildcards; `reason` is required; repeated entries are errors |

When patterns of several boxes match a package, the most specific one wins: a box of `test_layer`, then an exact path, then the longer path before the first wildcard. Two boxes of the same rank are a failure. The root package needs no box if it only has `doc.go` files without declarations and imports. A package without a box is reported on itself, not on its importers. Generated files are not checked.

### The whole module

The analyzer sees one package at a time and skips generated files. `layers.CheckModule(moduleRoot, config)` reads every package under `root` and returns these problems, each as `file:line: message`, by file and line:

| Problem | Position |
|---|---|
| an import that the boxes refuse, in any file, generated ones too | the import |
| a package in no box or in two, one with generated files only included | the first file of the package |
| a box without a package; `deprecated` boxes count like others | the box in its layer file |
| a `planned` box with a package | the box in its layer file |
| a violation whose import no file has, or that is allowed now | the entry in its layer file |

- A box has a package only if the package is in the box by the rule of the most specific pattern above.
- The imports are read from the source, without the go command, so files that build tags or the operating system leave out are checked too. Symbolic links to the module root or to `root` are followed, links below `root` are not.
- Not read: `testdata`, `vendor`, directories and files whose name begins with `.` or `_`, directories with their own `go.mod`, directories that an `ignore` directive of `go.mod` names (`./x` from the module root, `x` at any depth), and files whose only build constraint is `ignore`.
- A violation stays while its import is there and one of its two packages is not in exactly one box.
- The root package needs no box if its files that are not generated are `doc.go` files without declarations and imports. If all its files are generated, they have to be such files.

A file that cannot be read is an error, not a problem. Call it from a test of the repository:

```go
func TestLayers(t *testing.T) {
	root, err := layers.ModuleRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	problems, err := layers.CheckModule(root, "arch/layers.yaml") // layerimport.config
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}
```

### Version and cache

golangci-lint keys its result cache on the version of the lint command when there is one, and does not see the layer files. `layers.Version` appends the hash of the executable and the hash of the configuration and layer files, so a change of either gives new results. It finds the module from the working directory.

```go
func main() {
	register.Plugin(devflow.Name, devflow.New)
	version, err := layers.Version("v2.15.0", "arch/layers.yaml") // the golangci-lint version and layerimport.config
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	if err := commands.Execute(commands.BuildInfo{Version: version}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
}
```

The hash of the executable should not change from commit to commit or between checkouts, or the cache is not reused. Build with `go build -trimpath -buildvcs=false` (or `go run -trimpath -buildvcs=false`). `go build` without `-buildvcs=false` records the commit, and without `-trimpath` the directory. `go tool` records no commit but keeps the directory even with `-trimpath` in `GOFLAGS`, so its hash differs between checkouts.

## Adding a rule

1. Add a constructor that returns an `*analysis.Analyzer` in `lint/rules/<name>.go`. Take the files from `sourceFiles`, which leaves out generated files, and say in the message what to do instead.
2. Add it to `analyzers` in `lint/devflow`; `disable` takes its `Name`. If it needs settings, add a key to `settings` and check it in `New`.
3. Add examples with `// want` comments in `lint/rules/testdata/src/<name>/` and an `analysistest` test. Include cases that must not be reported.
4. Describe the rule, its exceptions and settings in this document.

Do not add golangci-lint as a dependency.
