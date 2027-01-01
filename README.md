# devflow

Shared checks for Go repositories.

`devflow plan` splits the targets of a check into groups, `devflow run` runs one group, and `devflow gate` compares the results with the plan. Targets with a pass record saved by `devflow record` are left out of the next plan.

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
- `plan`: puts targets with a record of the same hash that passed less than 7 days ago in `recorded` and the rest in one group (`1`). `--all` ignores every record.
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
  "reason": "1 targets selected, 1 skipped by pass records",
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

`recorded` lists the targets skipped because of a pass record. `record` holds the names of environment variables only. The `hash` of a target that is never recorded is `""`. `estimate_seconds` is still 0.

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

## Lint

`lint/devflow` 는 golangci-lint module plugin `devflow` 이고 analyzer 는 `lint/rules` 에 있습니다. golangci-lint 본체는 의존성에 없으며, 사용하는 저장소가 자기 lint 명령에서 plugin 을 등록합니다.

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
```

### `globalstate`

생성된 파일을 제외한 `_test.go` 파일에서 다음을 찾습니다.

- `os.Setenv`, `os.Unsetenv`, `os.Clearenv`, `os.Chdir` 호출
- `testing` 의 `Setenv`, `Chdir` 호출(`T`, `B`, `F`, `TB`)
- `slog.SetDefault`, `log.SetOutput`, `log.SetFlags`, `log.SetPrefix` 호출
- 패키지 변수(다른 패키지 포함)의 변경: 대입, 복합 대입, `++`, `--`, `range` 의 대입, 필드, 인덱스, 포인터를 거친 대입, `delete`, `clear`. 값을 되돌리는 `t.Cleanup` 안의 대입도 찾습니다
- `forbid` 에 적은 함수의 호출

찾지 않는 것:

- `init` 과 `*testing.M` 을 받는 함수(`TestMain`)의 본문. 안의 함수 리터럴도 포함합니다. `forbid` 의 함수도 같습니다
- 지역 변수와 지역 변수의 필드, 패키지 변수의 선언, `_` 대입
- `_test.go` 가 아닌 파일

타입 정보만 보고 별칭과 호출 안쪽은 따라가지 않아 다음은 찾지 못합니다.

- 지역 변수에 담은 포인터, map, slice 를 거친 패키지 변수의 변경
- 패키지 변수를 바꾸는 메서드 호출(`cache.Store(...)`)과, 패키지 변수나 그 주소를 받아 바꾸는 함수 호출(`copy`, `json.Unmarshal`)
- 호출하지 않고 값으로 넘긴 함수(`t.Cleanup(os.Clearenv)`)

### `forbid`

| Key | Required | Content |
|---|---|---|
| `func` | 예 | `example.com/pkg.Func`, `(*example.com/pkg.Type).Method`, `(example.com/pkg.Type).Method`. `types.Func.FullName` 의 형식이며 타입 매개변수는 적지 않습니다 |
| `message` | 예 | 대신 쓸 방법 |

메서드는 선언한 타입으로 적습니다. 임베딩으로 호출해도 선언한 타입의 메서드로 찾습니다. 위 목록에 이미 있는 함수를 적은 경우 `message` 를 보여줍니다. 모르는 키, 잘못된 형식, 빠진 값, 중복한 `func` 은 에러입니다.
