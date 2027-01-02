# devflow

Shared checks for Go and Node repositories.

The golangci-lint plugin with the shared lint rules is described in [`lint/README.md`](lint/README.md).

`devflow plan` splits the targets of a check into groups, `devflow run` runs one group, and `devflow gate` compares the results with the plan. Targets with a pass record saved by `devflow record` are left out of the next plan. With the scope of changed files ("Changed scope"), `devflow build` builds every package, except for a check of `scope: tests`.

The reusable workflow that Go repositories call is described in [`docs/go-workflow.md`](docs/go-workflow.md).

The reusable workflow that Node repositories call is described in [`docs/node-workflow.md`](docs/node-workflow.md).

The ESLint plugin with the folder direction rule is described in [`eslint/README.md`](eslint/README.md).

`devflow lint-config` compares the `.golangci.yml` and the golangci-lint version of a repository with the shared lint rules: [`docs/lint-rules.md`](docs/lint-rules.md).

## Install

```sh
go install github.com/lablup/devflow/cmd/devflow@main
```

## Commit hook

To check the format of staged Go files before each commit in a clone of this repository:

```sh
git config core.hooksPath .githooks
```

## Before a pull request

In a repository with a `.devflow.yaml`, commit your changes and run the default checks:

```sh
devflow verify
```

The tools that the checks run, such as the Node dependencies, have to be installed.

## Configuration

`.devflow.yaml` at the repository root.

```yaml
version: 1
repo:
  merge_bases: [main]
  required_checks: [ci]
checks:
  unit:
    kind: go
    dir: .
    packages: [./...]
    args: [-race]
    always: [./e2e/...]
    record:
      env: [DATABASE_URL]
      files: [schema/*.sql]
      outside: [~/.pgpass, /var/run/postgresql, /tmp]
      tools:
        node: [node, --version]
      allow_skips: [example.com/example/calc.TestSkipped]
    changed:
      files:
        - {match: [go.mod, go.sum], run: all}
        - {match: ["**/*.md"], run: none}
        - {match: ["schema/**"], run: [./db/...]}
    split:
      max_groups: 4
      target_minutes: 7
```

| Key | Required | Content |
|---|---|---|
| `version` | yes | `1` |
| `repo.merge_bases` | no | list of strings |
| `repo.required_checks` | no | list of strings |
| `lint.exceptions.<rule>` | no | why the repository does not follow that shared lint rule, a non-empty string. Rule names: [`docs/lint-rules.md`](docs/lint-rules.md), checked by `lint-config` |
| `checks.<name>` | no | a check. The name starts with a letter or digit and has up to 100 letters, digits, `.`, `_` or `-`. Names cannot differ only in case |
| `checks.<name>.kind` | yes | `go`, `node` or `command` |
| `checks.<name>.dir` | no | module directory. Default `.`, inside the repository |
| `checks.<name>.default` | no | `true` or `false`. Marks a default check. If no check has `true`, every check is a default check |
| `checks.<name>.scope` | no | `tests`, `packages` or `all`: what `plan --scope changed` selects ("Changed scope"). Default `packages`. No effect on `--scope all` |
| `checks.<name>.packages` | no | `go list` patterns, each matching at least one package. Default `["./..."]` |
| `checks.<name>.args` | no | arguments added to `go test` |
| `checks.<name>.always` | no | `go list` patterns. Matching targets always run and are never recorded. A pattern matching no package is an error |
| `checks.<name>.record.env` | no | environment variable names. Their values are hashed |
| `checks.<name>.record.files` | no | globs of files relative to the repository root; `*` stays within one directory. The paths and content are hashed. A glob matching no regular file is an error |
| `checks.<name>.record.tools` | no | for each tool name, the command (list of strings) that prints its version. It runs at the repository root and its output is hashed. A failing command is an error |
| `checks.<name>.record.allow_skips` | no | tests that may be skipped in a recorded pass, as `<import path>.<test name>`; a subtest is `TestA/sub` |
| `checks.<name>.record.outside` | no | paths outside the repository that tests may read: absolute, or `~` or starting with `~/`, without `..`. Taken literally, not as globs ("Paths outside the repository") |
| `checks.<name>.changed.files` | no | rules for changed files that belong to no target. The first rule that matches a file applies |
| `checks.<name>.changed.files[].match` | yes | globs relative to the repository root, at least one. `**` is a whole path element standing for any number of directories, at the end for everything below. Other elements use the `path.Match` syntax |
| `checks.<name>.changed.files[].run` | yes | `all` (every target), `none` or a list of `go list` patterns, at least one, without `all` and `none` |
| `checks.<name>.split.max_groups` | no | largest number of groups, an integer of 1 or more. Default `4` |
| `checks.<name>.split.target_minutes` | no | run time a group aims at, in minutes, more than 0. Default `7` |

The keys from `packages` on are for `kind: go`; `changed.files` is also for `node`.

### Node checks

A `kind: node` check takes `dir`, `default`, `scope`, `changed.files` and the keys below. A key of another kind is an error. It needs `commands` or `vitest`.

```yaml
checks:
  web:
    kind: node
    dir: react
    commands:
      lint: [pnpm, lint]
      typecheck: [pnpm, typecheck]
    vitest:
      args: [--silent]
      shards: 2
    changed:
      files:
        - {match: ["docs/**"], run: none}
```

| Key | Required | Content |
|---|---|---|
| `dir` | no | package directory. Default `.` |
| `commands.<name>` | no | command (list of strings), run in `dir` without a shell. The name follows the rule of check names and cannot be `vitest` |
| `vitest.args` | no | arguments added to Vitest |
| `vitest.shards` | no | number of shards of a run of every test, 1 to 256. Default `1`. Vitest fails if it exceeds the number of test files |
| `changed.files` | no | same format as for Go. `run` is `all` or `none` only |

### Command checks

A `kind: command` check runs one command on the files it names.

```yaml
checks:
  lint:
    kind: command
    dir: .
    command: [golangci-lint, run]
    files: ["**/*.go"]
    exclude: ["**/testdata/**"]
    pass: packages
```

It takes `dir`, `default`, `scope` (`packages` or `all`) and the keys below. A key of another kind and `changed` are errors.

| Key | Required | Content |
|---|---|---|
| `command` | yes | command (list of strings, not empty), run in `dir` without a shell |
| `files` | yes | globs of the target files, at least one. Relative to the repository root, with the syntax of `changed.files[].match` |
| `exclude` | no | globs of files that are not targets |
| `pass` | yes | arguments added to `command`: `files` the target files, `packages` the directories of those files, `none` no argument |

- The target files are the tracked files of HEAD below `dir` that match `files` and not `exclude`. Symbolic links and submodules are not files.
- Arguments are relative to `dir`, sorted, without duplicates and start with `./`; `dir` itself is `.`.
- With `plan --scope changed` and `scope: packages`, only the changed target files count. A deleted file is never passed with `files`; with `packages` its directory is passed if it still has a target file; with `none` it runs the command.
- With `--scope all` or `scope: all`, every target file counts.
- The plan has one target named as the check, in group `1`, or no group if there is nothing to pass (`none`: no target file). Then nothing runs and `gate` passes.
- The command passes with exit code 0. The target has no hash and there are no pass records. `--records` and `--all` have no effect.
- A change to a file that does not match `files`, such as the configuration of the tool, does not select any file.

Unknown keys, duplicate keys and invalid types or values are all reported as `.devflow.yaml:line:column: message`. The location of a YAML syntax error is approximate.

Go code reads the file with the `github.com/lablup/devflow/config` package.

## Commands

```sh
devflow plan --check <name> [--scope <all|changed>] [--base <git ref>] [--config-ref <git ref>] [--records <dir>] [--all] [--input <name>=<value>]... [--out <file>]
devflow run --plan <file> --group <name> --out <file>
devflow build --plan <file> --out <file>
devflow gate --plan <file> --results <dir>
devflow record --plan <file> --results <dir> --records <dir>
devflow verify [--base <git ref>] [<check>...]
devflow lint-config [--config <file>] [--go-mod <file>]
```

- `lint-config`: compares `--config` (default `.golangci.yml` at the repository root, otherwise relative to the working directory) and the golangci-lint version of `--go-mod` (default the nearest `go.mod` from the working directory up to the repository root, otherwise relative to the working directory) with the shared lint rules, with `lint.exceptions` of the working tree `.devflow.yaml` if there is one. It exits 1 if a rule is not followed or an exception is not needed ([`docs/lint-rules.md`](docs/lint-rules.md)).
- `--config-ref`: reads `.devflow.yaml` of that ref. A pull request gives its base commit. A missing ref is an error; only if the ref has no file is the working tree file read, with a notice on stderr.
- `plan`: puts targets with a record of the same hash that passed less than 7 days ago in `recorded` and splits the rest into groups ("Groups" below). `--all` ignores the pass records (`entries`) but still uses `timings`.
- `--scope`: the default `all` is every target. `changed` needs `--base` and keeps the targets of "Changed scope". `--base` is for `changed` only.
- `verify`: runs the named checks, or without names the default checks (`DefaultChecks` of the `config` package), one after another, with the working tree `.devflow.yaml`. A repeated name runs once; an unknown one is an error before anything runs.
  For each check it does `plan --scope changed`, `run` of every group, `build` if the plan has something to build and `gate`. It neither reads nor writes pass records. A failure or an error does not stop the other checks.
  It prints the name and the `reason` of each check, and at the end `passed`, `failed` or `error` for each. It exits 2 if any check has an error, else 1 if any failed.
  Without `--base` it compares with `origin/<branch>` of `repo.merge_bases`, which must then hold exactly one branch. Uncommitted changes, untracked files included, do not affect what is selected; a notice on stderr says so.
- `--input`: hashes a value the results depend on, such as a database image. It is written into the plan, so do not give secrets.
- `run`: runs what the plan says (node: "Node plans and runs", command: "Command checks") without reading `.devflow.yaml`. The commit of the plan must be checked out. The `go test` output goes to stdout, followed by one line per target that is not recorded, with the reason. On failure it writes the result file, then exits 1. It adds `-count=1` and `-exec` to `go test`, and gives the tests a temporary directory of their own, removed afterwards.
- `build`: builds the `build` patterns of the plan with `go build`, without reading `.devflow.yaml`, and writes a result file. The commit of the plan must be checked out. A plan with an empty `build` is an error. Nothing that is built is kept (`-o` is the null device).
  Of `args` it uses the build flags before `-args` only (`-race`, `-msan`, `-asan`, `-tags`, `-mod`, `-trimpath`, `-gcflags`, `-ldflags`, `-cover` and so on), not test flags or `-n`. Test files are not compiled, and packages of test files only are skipped.
- `gate`: passes only if every planned target has exactly one `pass` result and no result has an `error`. A plan with a non-empty `build` also needs exactly one passed build result; with an empty one, a build result fails. It reads every `*.json` below the results directory. A plan without groups and with an empty `build` passes without results.
- `record`: saves in `<dir>/<check>.json` the hash of each target that passed with an empty `not_recorded`, dated at the start of its run. It removes the hashes of planned targets that failed or have no result, and entries older than 7 days or dated in the future. It updates the `timings` of every passed target. A result with an `error` saves no hash. A result of another check or commit is an error.
- Run `record` on the default branch only.

| Exit code | Meaning |
|---|---|
| 0 | passed |
| 1 | check failed |
| 2 | usage, configuration or input error |

## Changed scope

The `scope` of a check decides what `plan --scope changed` selects:

| `scope` | Selected |
|---|---|
| `packages` (default) | as described below and in "Changed scope of Node checks" and "Command checks" |
| `tests` | only the tests that were added or changed ("Changed tests"). An error for `kind: command` |
| `all` | every target. The build of a Go check is the same as with `packages`, and the base is not read. `reason` names the scope of the check |

The changed files of `plan --scope changed --base <ref>` are the commit difference from the merge base of `<ref>` and HEAD to HEAD. A rename is a deletion and an addition. Uncommitted changes are not seen. It is an error if there is no merge base, as in a shallow clone.

Files of a package:

- the `.go` files directly in its directory, the files `go list` reports as its sources, its embedded files and the files below its `testdata`. A file of several packages belongs to all of them.
- the files that symbolic links among these lead to, inside the repository, with everything below a linked directory. The package with the link is selected wherever the target is. A file that is only reached through a link also follows `changed.files`, and without a matching rule every target runs.
- a deleted file also belongs to the packages it belonged to at the merge base. A removed target selects no target, only the build. If the packages of the merge base cannot be listed, every target runs.

`go list` runs with the build flags of `args`.

A file that belongs to no package (`go.mod`, `go.sum`, nested modules, files outside the module and so on), or to a package that is not a target of the check, follows the first matching rule of `changed.files`. If one such file matches no rule, every target runs. It is an error if a `go list` pattern of a matching rule matches no package.

The selected targets are those of the changed packages, those the rules pick and those of `always`. Pass records and grouping then apply. Packages that depend on a changed package are not selected. `reason` gives the scope and the numbers selected, or, when every target runs, the first 3 files that caused it and how many more.

### Changed tests

With `scope: tests`, code that is not a test selects nothing, and `always` and `changed.files` do not apply. Tests that use a changed function or helper are not looked for. Without a changed test there is no target and `gate` passes.

Go:

- Selected are the functions that `go test -run` runs (`Test*`, `Fuzz*` and `Example*` with expected output, without `TestMain`) of changed `_test.go` files that are new or whose source differs from the merge base. Functions are compared per package (directory and package name), so a function moved unchanged to another file of the package is not selected. A change of the comment above a function does not count.
- Only targets of the check and the test files that the build flags of `args` compile count.
- The target lists the names in `tests`. `run` tests each such package on its own with a `-run` that matches exactly those names, replacing any `-run` of `args`.
- `build` is `[]` and the `hash` is `""`. `record` changes neither the pass records nor the `timings` of the target.

Vitest:

- Selected are the added and changed files of the package in `dir` itself (not of a nested package) that are named `*.test.*` or `*.spec.*` and are JS or TS sources, not deleted files or symbolic links. They run without shards; without one there is no Vitest target. The commands of the check still run.
- A file outside the `include` of the Vitest configuration does not run, and a run that finds no test passes.
- A test that is compiled only now, by a changed build tag or file name, is not selected if its function is unchanged.
- A positional argument in `vitest.args` is another file filter, so tests that did not change run too.
- Vitest takes a file argument as a part of a path, so `run` excludes the other tracked files of `dir` whose path contains a selected one (`a.test.tsx` for `a.test.ts`). A path that a selected file ends with is not excluded. This does not work if the configuration sets `root` or `dir` to another directory, or for untracked files: these may run too.

## Node plans and runs

- Each command is a target with its name. Each Vitest shard is a target, `vitest`, or `vitest:<i>/<n>` with several shards.
- The commands form one group and each shard another, numbered from `1`.
- Targets have no hash and there are no pass records. `--records` and `--all` have no effect.
- `run` reads the plan only. A command passes by its exit code.
- Vitest is `node_modules/.bin/vitest`, looked up from `dir` upwards, run in `dir` with the `default` and `json` reporters.
- A Vitest target fails on a failed test or a file that cannot be loaded, if Vitest exits with a failure (unhandled errors included), without a report, or if a run of every test finds no test.

### Changed scope of Node checks

Every command always runs. With `scope: packages` the Vitest tests depend on the changed files; the first matching item applies to a file.

1. Every test: lockfiles, `package.json`, `pnpm-workspace.yaml`, `tsconfig*.json`, Vite and Vitest configurations, `*.config.{js,ts,cjs,mjs,cts,mts}`, files whose name starts with `.` and files below a `__mocks__` directory, at any depth.
2. The first matching rule of `changed.files`: `all` runs every test, `none` ignores the file.
3. Every test: a file that is not a JS or TS source, a deleted or renamed file, a symbolic link.
4. Every test: a file outside `dir`, or of another package inside it (a subdirectory with a `package.json`).
5. Every test: a file that the Vite or Vitest configuration names in a string literal, and the files that such a file names in turn.
6. Otherwise `vitest related --run` runs the related tests only (one target, no shards). Finding no related test is a pass.

Without such a source there is no Vitest target.

`vitest related` follows static imports and dynamic imports of a string literal from the test files, `setupFiles` included. It does not follow the following; write a `run: all` rule for them.

- files read only by a dynamic import with a variable
- sources that tests read with `fs` and the like
- sources read only by an import with a query, such as `?raw` or `?worker`
- files that the configuration names only by a computed path or an alias

## Groups

`plan` picks the number of groups from past run times and divides the targets.

- The estimate of a target (`estimate_seconds`) is its value in `timings` of the `--records` record.
- A timing below 0 or above 86400 seconds counts as missing.
- A target without a timing gets the median of the selected targets that have one; if none has, the median of all `timings`; else 0.
- The number of groups is `min(max_groups, ceil(total estimate / target_minutes))`, at least 1 with targets and at most the number of targets.
- Targets go, longest first, into the group with the smallest total. Equal times go by name, equal totals to the earlier group. Empty groups are filled first.
- Groups are numbered from `1`, and their targets are sorted by name. The same input gives the same plan.
- Without selected targets `groups` is `[]`.
- `reason` gives the number of groups, the total estimate, the target time and the limit.
- The tests of one package are not split.

## Pass records

### Storing

Save the records from the default branch only. Each run saves the whole directory under a new cache key, and a run restores the most recent one. A fixed key would not save removals.

A record file of another format version is read as empty, with a notice on stderr.

### Hash

The sha256, per target, of the following. Modification times and absolute paths are left out, except for `record.outside`: its paths as written and where their links lead outside the home directory.

- relative paths and content of the sources, tests, embedded files and the whole `testdata` of the package
- sources and embedded files of dependencies, including those of tests, that are in the module or replaced by a local path
- module path and version, with replacements, of the other dependencies
- `go.mod`, `go.sum`, `go.work`, `go.work.sum`, `vendor/modules.txt`, `default.pgo`
- devflow version (the digest of the executable for an unknown or modified build), Go version, the `go env` values that affect a build, `GODEBUG`
- `args`, the values of the `record` variables, files, tool outputs, `allow_skips` and `--input` values
- each path of `record.outside` as written, its state and where its links lead ("Paths outside the repository")

### Targets not recorded

A target whose inputs cannot all be known is not recorded.

- targets matching `always`
- targets of changed tests (`scope: tests`), of which only some tests run
- targets that cannot be hashed: a package or dependency that does not load, a symbolic link to a directory in `testdata`, `-overlay`, `-modfile`, `-toolexec`, `-pgo=<file>`, a `GOFLAGS` that cannot be split
- failed targets, and targets whose hash before the run differs from the plan
- targets with a skipped test that is not in `allow_skips`
- targets without a test log: `-exec` in `args` or `GOFLAGS`, `-c`, another OS or architecture, Windows, a `TestMain` that does not call `m.Run`
- targets that read an environment variable not in `record.env`, other than `TMPDIR`, `GOTMPDIR`, `PWD` and `GODEBUG`
- targets that read a path outside the hashed files, their own `testdata`, GOROOT, the module cache, the temporary directory of the run and the paths of `record.outside`. Listing a directory and looking for a missing file count as reads
- every target of a check with a path in `record.outside` that cannot be read, is a link that leads nowhere or goes through one, or is neither a regular file nor a directory (a socket, a device)

### Paths outside the repository

`record.outside` lists paths outside the repository that tests may read in a recorded pass. The paths that pgx reads, for example:

```yaml
record:
  env: [HOME, PGHOST]
  outside:
    - ~/.pgpass
    - ~/.postgresql/postgresql.crt
    - ~/.postgresql/postgresql.key
    - ~/.postgresql/root.crt
    - /var/run/postgresql
    - /private/tmp
    - /tmp
```

- The hash takes each path without expanding `~`, and its state: the content and executable bits of a regular file, that it is a directory, or that it does not exist. A changed state runs the targets again.
- If the path or a directory on the way is a link, the hash also takes where it leads, written with `~` below the home directory.
- `~` is the home directory (`HOME`) of the user running `plan` and `run`. If it is unknown, a check with a `~` path is an error.
- Only the exact path is allowed, by its written name and by the one with links resolved (`/tmp` is `/private/tmp` on macOS).
- `stat` and `open` of a missing path are allowed.
- A directory allows `stat` only. A test that lists it, or reads a path below it that is not listed, is not recorded. Neither is one that opens a directory it made at a missing path.
- A path inside the repository is an error: use `record.files`.
- Listing a path allows no environment variable. Put the ones the tests read, such as `HOME` and `PGHOST`, in `record.env`.
- The values of `record.env` are hashed. With `HOME` there, different home directories give different hashes, whatever the state of the paths.

### Inputs that are not seen

The test log does not list the following. For a package whose result depends on one, use `record.env`, `record.files`, `record.tools` or `always`.

- reads before `m.Run`: package variables, `init`, the start of `TestMain`
- a directory changed before `m.Run`, when the same relative path exists in the package directory
- reads of other processes that a test starts
- reads through `os.Environ`, `syscall` or cgo
- repository files read through a symbolic link in the temporary directory that is removed during the run
- the state of the network and databases, the current time
- files that cgo or asm include from outside the package directory, system libraries, the C compiler version

## JSON formats

A file with an unknown field is an error.

The plan format is version `5`, the result format version `4`.

`node` is set for `kind: node` only and `command` for `kind: command` only; their `args`, `build` and `record` lists are empty.

```json
"node": {
  "commands": {"lint": ["pnpm", "lint"]},
  "vitest": {"args": [], "shards": 1, "related": ["react/src/a.ts"]}
}
```

```json
"command": {"command": ["golangci-lint", "run"], "args": ["./calc", "./greet"]}
```

`command.args` are the arguments added to `command.command`, relative to `dir`; `[]` without arguments.

`vitest` is `null` for a check without Vitest. `related` lists the changed sources relative to the repository root; `[]` means every test, unless `files` is set. `files`, present with changed tests only, lists the test files that run, relative to the repository root.

A Vitest target of a result has `tests`, the number of tests that ran. Its `failed_tests` and `skipped_tests` are `<file relative to dir> > <test name>`; a file that failed without a failed test is listed by its name alone.

### Plan

```json
{
  "version": 5,
  "check": "unit",
  "commit": "<commit>",
  "reason": "1 targets selected, 1 skipped by pass records; 1 groups (estimated 0.00 min in total, target 7 min per group, at most 4 groups)",
  "kind": "go",
  "dir": ".",
  "args": [],
  "build": [],
  "record": {
    "env": ["DATABASE_URL"],
    "files": [],
    "tools": {"node": ["node", "--version"]},
    "allow_skips": [],
    "inputs": {"db": "postgres:17"},
    "outside": ["~/.pgpass", "/tmp"]
  },
  "groups": [
    {"name": "1", "targets": [{"name": "example.com/example/calc", "hash": "<sha256>", "estimate_seconds": 0}]}
  ],
  "recorded": ["example.com/example/greet"]
}
```

A Go target of changed tests also has `tests`, the names of the only tests that run.

`recorded` lists the targets skipped because of a pass record. `record` holds the names of environment variables only, and `outside` as configured, without expanding `~`. The `hash` of a target that is never recorded is `""`. `estimate_seconds` is the expected run time in seconds.

`build` holds the `go list` patterns that `devflow build` builds: the `packages` of the check with `changed`, `[]` with `all` and with `scope: tests`.

### Result

```json
{
  "version": 4,
  "check": "unit",
  "commit": "<commit>",
  "group": "1",
  "started_at": "2027-01-01T00:00:00Z",
  "targets": [
    {"name": "example.com/example/calc", "result": "pass", "seconds": 0.2, "failed_tests": [], "skipped_tests": [], "not_recorded": ""}
  ],
  "build": "",
  "error": ""
}
```

`not_recorded` says why the pass is not recorded, or is `""`. It names repository-relative paths and variable names only. `started_at` is when `run` started.

The result of `devflow build` has `group` `""`, `targets` `[]` and `build` `pass` or `fail`. The result of `run` has `build` `""`. `record` does not record build results.

`result` is `pass` or `fail`. A package without test files is `pass`, a build failure is `fail`. A target without a result is left out. `error` says why `go test` failed when no target failed or is missing.

### Record

```json
{
  "version": 1,
  "check": "unit",
  "entries": {"<hash>": {"target": "example.com/example/calc", "passed_at": "2027-01-01T00:00:00Z", "commit": "<commit>"}},
  "timings": {"example.com/example/calc": 0.2}
}
```
