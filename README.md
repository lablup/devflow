# devflow

Shared checks for Go repositories.

`devflow plan` splits the targets of a check into groups, `devflow run` runs one group, and `devflow gate` compares the results with the plan.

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

Unknown keys, duplicate keys and invalid types or values are all reported as `.devflow.yaml:line:column: message`. The location of a YAML syntax error is approximate.

Go code reads the file with the `github.com/lablup/devflow/config` package.

## Commands

```sh
devflow plan --check <name> [--config-ref <git ref>] [--records <dir>] [--all] [--out <file>]
devflow run --plan <file> --group <name> --out <file>
devflow gate --plan <file> --results <dir>
devflow record --plan <file> --results <dir> --records <dir>
```

- `--config-ref`: reads `.devflow.yaml` of that ref. A pull request gives its merge base. A missing ref is an error; only if the ref has no file is the working tree file read, with a notice on stderr.
- `plan`: puts every package in one group (`1`). `--records` only checks the format of the records.
- `run`: runs what the plan says without reading `.devflow.yaml`. The commit of the plan must be checked out. The `go test` output goes to stdout. On failure it writes the result file, then exits 1.
- `gate`: passes only if every planned target has exactly one `pass` result and no result has an `error`. It reads every `*.json` below the results directory. A plan without groups passes without results.
- `record`: reads `<dir>/<check>.json` and writes it back, or writes an empty record if there is none. No entries are added yet.

| Exit code | Meaning |
|---|---|
| 0 | passed |
| 1 | check failed |
| 2 | usage, configuration or input error |

## JSON formats

A file with an unknown field is an error.

### Plan

```json
{
  "version": 1,
  "check": "unit",
  "commit": "<commit>",
  "reason": "every target selected",
  "kind": "go",
  "dir": ".",
  "args": [],
  "groups": [
    {"name": "1", "targets": [{"name": "example.com/example/calc", "hash": "", "estimate_seconds": 0}]}
  ],
  "recorded": []
}
```

`recorded` lists the targets skipped because of a pass record. `hash`, `estimate_seconds` and `recorded` are still empty.

### Result

```json
{
  "version": 1,
  "check": "unit",
  "commit": "<commit>",
  "group": "1",
  "targets": [
    {"name": "example.com/example/calc", "result": "pass", "seconds": 0.2, "failed_tests": [], "skipped_tests": []}
  ],
  "error": ""
}
```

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
