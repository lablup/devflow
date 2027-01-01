# devflow

Shared checks for Go repositories.

The golangci-lint plugin that finds changes of global state in tests is described in [`lint/README.md`](lint/README.md).

`devflow plan` splits the targets of a check into groups, `devflow run` runs one group, and `devflow gate` compares the results with the plan. Targets with a pass record saved by `devflow record` are left out of the next plan.

The reusable workflow that Go repositories call is described in [`docs/go-workflow.md`](docs/go-workflow.md).

## Install

```sh
go install github.com/lablup/devflow/cmd/devflow@main
```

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
      tools:
        node: [node, --version]
      allow_skips: [example.com/example/calc.TestSkipped]
    split:
      max_groups: 4
      target_minutes: 7
```

| Key | Required | Content |
|---|---|---|
| `version` | yes | `1` |
| `repo.merge_bases` | no | list of strings |
| `repo.required_checks` | no | list of strings |
| `checks.<name>` | no | a check. The name starts with a letter or digit and has up to 100 letters, digits, `.`, `_` or `-`. Names cannot differ only in case |
| `checks.<name>.kind` | yes | `go` |
| `checks.<name>.dir` | no | module directory. Default `.`, inside the repository |
| `checks.<name>.packages` | no | `go list` patterns, each matching at least one package. Default `["./..."]` |
| `checks.<name>.args` | no | arguments added to `go test` |
| `checks.<name>.always` | no | `go list` patterns. Matching targets always run and are never recorded. A pattern matching no package is an error |
| `checks.<name>.record.env` | no | environment variable names. Their values are hashed |
| `checks.<name>.record.files` | no | globs of files relative to the repository root; `*` stays within one directory. The paths and content are hashed. A glob matching no regular file is an error |
| `checks.<name>.record.tools` | no | for each tool name, the command (list of strings) that prints its version. It runs at the repository root and its output is hashed. A failing command is an error |
| `checks.<name>.record.allow_skips` | no | tests that may be skipped in a recorded pass, as `<import path>.<test name>`; a subtest is `TestA/sub` |
| `checks.<name>.split.max_groups` | no | largest number of groups, an integer of 1 or more. Default `4` |
| `checks.<name>.split.target_minutes` | no | run time a group aims at, in minutes, more than 0. Default `7` |

Unknown keys, duplicate keys and invalid types or values are all reported as `.devflow.yaml:line:column: message`. The location of a YAML syntax error is approximate.

Go code reads the file with the `github.com/lablup/devflow/config` package.

## Commands

```sh
devflow plan --check <name> [--config-ref <git ref>] [--records <dir>] [--all] [--input <name>=<value>]... [--out <file>]
devflow run --plan <file> --group <name> --out <file>
devflow gate --plan <file> --results <dir>
devflow record --plan <file> --results <dir> --records <dir>
```

- `--config-ref`: reads `.devflow.yaml` of that ref. A pull request gives its merge base. A missing ref is an error; only if the ref has no file is the working tree file read, with a notice on stderr.
- `plan`: puts targets with a record of the same hash that passed less than 7 days ago in `recorded` and splits the rest into groups ("Groups" below). `--all` ignores the pass records (`entries`) but still uses `timings`.
- `--input`: hashes a value the results depend on, such as a database image. It is written into the plan, so do not give secrets.
- `run`: runs what the plan says without reading `.devflow.yaml`. The commit of the plan must be checked out. The `go test` output goes to stdout, followed by one line per target that is not recorded, with the reason. On failure it writes the result file, then exits 1. It adds `-count=1` and `-exec` to `go test`, and gives the tests a temporary directory of their own, removed afterwards.
- `gate`: passes only if every planned target has exactly one `pass` result and no result has an `error`. It reads every `*.json` below the results directory. A plan without groups passes without results.
- `record`: saves in `<dir>/<check>.json` the hash of each target that passed with an empty `not_recorded`, dated at the start of its run. It removes the hashes of planned targets that failed or have no result, and entries older than 7 days or dated in the future. It updates the `timings` of every passed target. A result with an `error` saves no hash. A result of another check or commit is an error.
- Run `record` on the default branch only.

| Exit code | Meaning |
|---|---|
| 0 | passed |
| 1 | check failed |
| 2 | usage, configuration or input error |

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

The sha256, per target, of the following. Modification times and absolute paths are left out.

- relative paths and content of the sources, tests, embedded files and the whole `testdata` of the package
- sources and embedded files of dependencies, including those of tests, that are in the module or replaced by a local path
- module path and version, with replacements, of the other dependencies
- `go.mod`, `go.sum`, `go.work`, `go.work.sum`, `vendor/modules.txt`, `default.pgo`
- devflow version (the digest of the executable for an unknown or modified build), Go version, the `go env` values that affect a build, `GODEBUG`
- `args`, the values of the `record` variables, files, tool outputs, `allow_skips` and `--input` values

### Targets not recorded

A target whose inputs cannot all be known is not recorded.

- targets matching `always`
- targets that cannot be hashed: a package or dependency that does not load, a symbolic link to a directory in `testdata`, `-overlay`, `-modfile`, `-toolexec`, `-pgo=<file>`, a `GOFLAGS` that cannot be split
- failed targets, and targets whose hash before the run differs from the plan
- targets with a skipped test that is not in `allow_skips`
- targets without a test log: `-exec` in `args` or `GOFLAGS`, `-c`, another OS or architecture, Windows, a `TestMain` that does not call `m.Run`
- targets that read an environment variable not in `record.env`, other than `TMPDIR`, `GOTMPDIR`, `PWD` and `GODEBUG`
- targets that read a path outside the hashed files, their own `testdata`, GOROOT, the module cache and the temporary directory of the run. Listing a directory and looking for a missing file count as reads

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

### Plan

```json
{
  "version": 2,
  "check": "unit",
  "commit": "<commit>",
  "reason": "1 targets selected, 1 skipped by pass records; 1 groups (estimated 0.00 min in total, target 7 min per group, at most 4 groups)",
  "kind": "go",
  "dir": ".",
  "args": [],
  "record": {
    "env": ["DATABASE_URL"],
    "files": [],
    "tools": {"node": ["node", "--version"]},
    "allow_skips": [],
    "inputs": {"db": "postgres:17"}
  },
  "groups": [
    {"name": "1", "targets": [{"name": "example.com/example/calc", "hash": "<sha256>", "estimate_seconds": 0}]}
  ],
  "recorded": ["example.com/example/greet"]
}
```

`recorded` lists the targets skipped because of a pass record. `record` holds the names of environment variables only. The `hash` of a target that is never recorded is `""`. `estimate_seconds` is the expected run time in seconds.

### Result

```json
{
  "version": 2,
  "check": "unit",
  "commit": "<commit>",
  "group": "1",
  "started_at": "2027-01-01T00:00:00Z",
  "targets": [
    {"name": "example.com/example/calc", "result": "pass", "seconds": 0.2, "failed_tests": [], "skipped_tests": [], "not_recorded": ""}
  ],
  "error": ""
}
```

`not_recorded` says why the pass is not recorded, or is `""`. It names repository-relative paths and variable names only. `started_at` is when `run` started.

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
