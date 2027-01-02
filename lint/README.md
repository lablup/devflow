# Lint

`lint/devflow` is the golangci-lint module plugin `devflow`, and its analyzers are in `lint/rules`. golangci-lint is not a dependency: the lint command of a repository registers the plugin.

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
          forbid:
            - func: time.Sleep
              message: wait on a channel
            - func: (*example.com/app/db.Pool).Reset
              message: open a pool of its own
          concretetype:
            types: [internal/store/..., internal/clients/...]
            assembly: [internal/server/app]
            remaining:
              - package: internal/api/user
                uses: ["Handler: internal/store/user.Store"]
```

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

Directories are relative to the module root and match exactly; with `/...` at the end, `types` and `assembly` include everything below. Invalid directories or forms, missing values, and a repeated `package` or use are errors. `remaining` is a list because golangci-lint lowercases map keys of settings and splits them at `.`.

The declaration is the enclosing top level one: the type, function or variable name (the first of several), or `<receiver type>.<method>`. Copy it with the type from the report into `remaining`; one entry covers every such position in the declaration.

An entry without a violation is reported with the line to delete, at the package clause of the first product file. Entries for an `assembly` package, or for types the package defines itself, are reported this way. Entries of a package that is not checked (removed, renamed, excluded from the run, or with test files only) are never reported.

Missed:

- types of local variables, package variables and constants, composite literals, type assertions and conversions
- type parameter constraints
- a type behind another name: `type P = *store.Store`, `type List []*store.Store`, `type Local store.Store`, or a struct of an unlisted package that embeds an implementation
- inferred types that are not written

## Adding a rule

1. Add a constructor that returns an `*analysis.Analyzer` in `lint/rules/<name>.go`. Skip generated files and say in the message what to do instead.
2. Add it to `BuildAnalyzers` in `lint/devflow`. If it needs settings, add a key to `settings` and check it in `New`.
3. Add examples with `// want` comments in `lint/rules/testdata/src/<name>/` and an `analysistest` test. Include cases that must not be reported.
4. Describe the rule, its exceptions and settings in this document.

Do not add golangci-lint as a dependency.
