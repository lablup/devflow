# devflow

Go 와 Node 저장소가 함께 쓰는 검사다.

The golangci-lint plugin that finds changes of global state in tests is described in [`lint/README.md`](lint/README.md).

`devflow plan` splits the targets of a check into groups, `devflow run` runs one group, and `devflow gate` compares the results with the plan. Targets with a pass record saved by `devflow record` are left out of the next plan. With the scope of changed files ("Changed scope"), `devflow build` builds every package.

The reusable workflow that Go repositories call is described in [`docs/go-workflow.md`](docs/go-workflow.md).

Node 저장소가 호출하는 workflow 는 [`docs/node-workflow.md`](docs/node-workflow.md) 에 있다.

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
| `checks.<name>` | no | a check. The name starts with a letter or digit and has up to 100 letters, digits, `.`, `_` or `-`. Names cannot differ only in case |
| `checks.<name>.kind` | yes | `go` or `node` |
| `checks.<name>.dir` | no | module directory. Default `.`, inside the repository |
| `checks.<name>.packages` | no | `go list` patterns, each matching at least one package. Default `["./..."]` |
| `checks.<name>.args` | no | arguments added to `go test` |
| `checks.<name>.always` | no | `go list` patterns. Matching targets always run and are never recorded. A pattern matching no package is an error |
| `checks.<name>.record.env` | no | environment variable names. Their values are hashed |
| `checks.<name>.record.files` | no | globs of files relative to the repository root; `*` stays within one directory. The paths and content are hashed. A glob matching no regular file is an error |
| `checks.<name>.record.tools` | no | for each tool name, the command (list of strings) that prints its version. It runs at the repository root and its output is hashed. A failing command is an error |
| `checks.<name>.record.allow_skips` | no | tests that may be skipped in a recorded pass, as `<import path>.<test name>`; a subtest is `TestA/sub` |
| `checks.<name>.changed.files` | no | rules for changed files that belong to no target. The first rule that matches a file applies |
| `checks.<name>.changed.files[].match` | yes | globs relative to the repository root, at least one. `**` is a whole path element standing for any number of directories, at the end for everything below. Other elements use the `path.Match` syntax |
| `checks.<name>.changed.files[].run` | yes | `all` (every target), `none` or a list of `go list` patterns, at least one, without `all` and `none` |
| `checks.<name>.split.max_groups` | no | largest number of groups, an integer of 1 or more. Default `4` |
| `checks.<name>.split.target_minutes` | no | run time a group aims at, in minutes, more than 0. Default `7` |

### Node 검사

`kind: node` 는 `dir`, `changed.files` 와 아래 키만 쓴다. 다른 kind 의 키를 쓰면 에러다. `commands` 와 `vitest` 중 하나는 있어야 한다.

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

| 키 | 필수 | 내용 |
|---|---|---|
| `dir` | 아니오 | 패키지 디렉터리. 기본 `.` |
| `commands.<name>` | 아니오 | 명령(문자열 목록). shell 없이 `dir` 에서 실행한다. 이름은 검사 이름의 규칙을 따르고 `vitest` 는 쓸 수 없다 |
| `vitest.args` | 아니오 | Vitest 에 더하는 인자 |
| `vitest.shards` | 아니오 | 전체 실행의 묶음 수. 1 에서 256, 기본 `1`. 테스트 파일 수보다 크면 Vitest 가 실패한다 |
| `changed.files` | 아니오 | Go 와 같은 형식이다. `run` 은 `all` 과 `none` 만 쓴다 |

Unknown keys, duplicate keys and invalid types or values are all reported as `.devflow.yaml:line:column: message`. The location of a YAML syntax error is approximate.

Go code reads the file with the `github.com/lablup/devflow/config` package.

## Commands

```sh
devflow plan --check <name> [--scope <all|changed>] [--base <git ref>] [--config-ref <git ref>] [--records <dir>] [--all] [--input <name>=<value>]... [--out <file>]
devflow run --plan <file> --group <name> --out <file>
devflow build --plan <file> --out <file>
devflow gate --plan <file> --results <dir>
devflow record --plan <file> --results <dir> --records <dir>
```

- `--config-ref`: reads `.devflow.yaml` of that ref. A pull request gives its base commit. A missing ref is an error; only if the ref has no file is the working tree file read, with a notice on stderr.
- `plan`: puts targets with a record of the same hash that passed less than 7 days ago in `recorded` and splits the rest into groups ("Groups" below). `--all` ignores the pass records (`entries`) but still uses `timings`.
- `--scope`: the default `all` is every target. `changed` needs `--base` and keeps the targets of "Changed scope". `--base` is for `changed` only.
- `--input`: hashes a value the results depend on, such as a database image. It is written into the plan, so do not give secrets.
- `run`: runs what the plan says (node: "Node 의 계획과 실행") without reading `.devflow.yaml`. The commit of the plan must be checked out. The `go test` output goes to stdout, followed by one line per target that is not recorded, with the reason. On failure it writes the result file, then exits 1. It adds `-count=1` and `-exec` to `go test`, and gives the tests a temporary directory of their own, removed afterwards.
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

The changed files of `plan --scope changed --base <ref>` are the commit difference from the merge base of `<ref>` and HEAD to HEAD. A rename is a deletion and an addition. Uncommitted changes are not seen. It is an error if there is no merge base, as in a shallow clone.

Files of a package:

- the `.go` files directly in its directory, the files `go list` reports as its sources, its embedded files and the files below its `testdata`. A file of several packages belongs to all of them.
- the files that symbolic links among these lead to, inside the repository, with everything below a linked directory. The package with the link is selected wherever the target is. A file that is only reached through a link also follows `changed.files`, and without a matching rule every target runs.
- a deleted file also belongs to the packages it belonged to at the merge base. A removed target selects no target, only the build. If the packages of the merge base cannot be listed, every target runs.

`go list` runs with the build flags of `args`.

A file that belongs to no package (`go.mod`, `go.sum`, nested modules, files outside the module and so on), or to a package that is not a target of the check, follows the first matching rule of `changed.files`. If one such file matches no rule, every target runs. It is an error if a `go list` pattern of a matching rule matches no package.

The selected targets are those of the changed packages, those the rules pick and those of `always`. Pass records and grouping then apply. Packages that depend on a changed package are not selected. `reason` gives the scope and the numbers selected, or, when every target runs, the first 3 files that caused it and how many more.

## Node 의 계획과 실행

- 대상은 명령마다 하나(대상 이름은 명령 이름), Vitest 는 shard 마다 하나(`vitest`, shard 가 여럿이면 `vitest:<i>/<n>`)다.
- 묶음은 명령을 모은 것 하나와 shard 마다 하나이고, `1` 부터 번호를 붙인다.
- 해시가 없고 통과 기록을 쓰지 않는다. `--records`, `--all` 은 영향이 없다.
- `run` 은 계획만 읽는다. 명령은 종료 코드로 판정한다.
- Vitest 는 `dir` 에서 위로 올라가며 찾은 `node_modules/.bin/vitest` 를 실행하고 `default` 와 `json` reporter 를 쓴다.
- Vitest 대상은 아래 경우에 실패한다: 실패한 테스트나 읽지 못한 파일이 있는 경우, Vitest 가 실패로 끝난 경우(처리되지 않은 에러 포함), 보고 파일이 없는 경우, 전체 실행에서 테스트가 하나도 없는 경우.

### Node 의 changed scope

명령은 늘 모두 실행한다. Vitest 는 바뀐 파일에 따라 정하고, 아래 순서로 먼저 맞는 항목을 따른다.

1. 모두 실행: lockfile, `package.json`, `pnpm-workspace.yaml`, `.npmrc`, `.pnpmfile.cjs`, `tsconfig*.json`, Vite 와 Vitest 설정, Node 버전 파일, `.devflow.yaml`.
2. `changed.files` 의 첫 번째로 맞는 규칙: `all` 은 모두 실행, `none` 은 그 파일을 무시한다.
3. 모두 실행: JS, TS 소스가 아닌 파일, 삭제되거나 이름이 바뀐 파일, symbolic link.
4. 모두 실행: `dir` 밖의 파일과 `dir` 안의 다른 패키지(`package.json` 이 있는 하위 디렉터리)의 파일.
5. 모두 실행: Vite, Vitest 설정이 문자열로 가리키는 파일과 그 파일이 다시 가리키는 파일.
6. 나머지 소스는 `vitest related --run` 으로 관련 테스트만 실행한다(shard 없이 대상 하나). 관련 테스트가 없으면 통과다.

남은 소스가 없으면 Vitest 대상이 없다.

Vitest 의 `related` 는 테스트 파일에서 시작해 정적 import 와 문자열로 적은 dynamic import 를 따라간다(`setupFiles` 포함). 아래는 따라가지 못하므로 `run: all` 규칙을 적는다.

- 변수가 든 dynamic import 로만 읽는 파일
- 테스트가 `fs` 등으로 읽는 소스
- 설정이 계산한 경로나 alias 로만 가리키는 파일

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

The plan and result formats are version `4`.

계획의 `node` 는 `kind: node` 에만 있다. `args`, `build`, `record` 의 목록은 비어 있다.

```json
"node": {
  "commands": {"lint": ["pnpm", "lint"]},
  "vitest": {"args": [], "shards": 1, "related": ["react/src/a.ts"]}
}
```

`vitest` 는 Vitest 를 쓰지 않는 검사에서 `null` 이다. `related` 는 저장소 루트 기준의 바뀐 소스이고, `[]` 는 모든 테스트다.

결과의 Vitest 대상에는 `tests`(실행한 테스트 수)가 있다. `failed_tests`, `skipped_tests` 는 `<dir 기준 파일> > <테스트 이름>` 이고, 실패한 테스트 없이 실패한 파일은 파일 이름만 적는다.

### Plan

```json
{
  "version": 4,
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
    "inputs": {"db": "postgres:17"}
  },
  "groups": [
    {"name": "1", "targets": [{"name": "example.com/example/calc", "hash": "<sha256>", "estimate_seconds": 0}]}
  ],
  "recorded": ["example.com/example/greet"]
}
```

`recorded` lists the targets skipped because of a pass record. `record` holds the names of environment variables only. The `hash` of a target that is never recorded is `""`. `estimate_seconds` is the expected run time in seconds.

`build` holds the `go list` patterns that `devflow build` builds: the `packages` of the check with `changed`, `[]` with `all`.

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
