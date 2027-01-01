# devflow

Shared checks for Go repositories.

`devflow plan` 은 check 의 대상을 묶음으로 나누고, `devflow run` 은 묶음 하나를 실행하고, `devflow gate` 는 결과를 계획과 비교합니다. `devflow record` 가 저장한 통과 기록이 있는 대상은 다음 계획에서 빠집니다.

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
| `checks.<name>.always` | no | `go list` 패턴 목록. 맞는 대상은 늘 실행하고 기록하지 않습니다. 맞는 패키지가 없는 패턴은 에러입니다 |
| `checks.<name>.record.env` | no | 환경 변수 이름. 값이 해시에 들어갑니다 |
| `checks.<name>.record.files` | no | 저장소 루트 기준 파일 glob(`*` 는 디렉터리 하나 안에서만 맞습니다). 맞는 파일의 경로와 내용이 해시에 들어갑니다 |
| `checks.<name>.record.tools` | no | 도구 이름마다 버전을 출력하는 명령(문자열 목록). 저장소 루트에서 실행하고 출력이 해시에 들어갑니다. 명령이 실패하면 에러입니다 |
| `checks.<name>.record.allow_skips` | no | 건너뛰어도 기록할 테스트(`<import path>.<테스트 이름>`, subtest 는 `TestA/sub`) |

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
- `plan`: 통과한 지 7일이 안 된 같은 해시의 기록이 `--records` 에 있는 대상은 `recorded` 에 넣고, 나머지를 묶음 하나(`1`)에 넣습니다. `--all` 은 모든 기록을 무시합니다.
- `--input`: 결과가 의존하는 값(DB 이미지 등)을 해시에 넣습니다. 계획에 적히므로 비밀 값은 넣지 않습니다.
- `run`: `.devflow.yaml` 을 읽지 않고 계획대로 실행합니다. 계획의 commit 이 checkout 되어 있어야 합니다. `go test` 출력은 stdout 에 나오고, 끝에 기록하지 않는 대상과 이유가 대상마다 한 줄씩 나옵니다. 실패한 경우 결과 파일을 쓴 후 1 로 끝납니다. `go test` 에는 `-count=1` 과 `-exec` 를 더합니다.
- `gate`: passes only if every planned target has exactly one `pass` result and no result has an `error`. It reads every `*.json` below the results directory. A plan without groups passes without results.
- `record`: 통과했고 `not_recorded` 가 빈 대상의 해시를 `<dir>/<check>.json` 에 저장하고, 실패한 대상의 해시는 삭제하고, 7일이 지난 항목을 지웁니다. 통과한 모든 대상의 `timings` 를 갱신합니다. `error` 가 있는 결과에서는 해시를 저장하지 않습니다. 결과의 check 나 commit 이 계획과 다르면 에러입니다.
- `record` 는 기본 브랜치에서만 실행합니다.

| Exit code | Meaning |
|---|---|
| 0 | passed |
| 1 | check failed |
| 2 | usage, configuration or input error |

## 통과 기록

### 해시

대상마다 아래 내용의 sha256 입니다. 수정 시각과 절대 경로는 넣지 않습니다.

- 대상 패키지의 소스, 테스트, embed 파일과 `testdata` 전체의 상대 경로와 내용
- 의존 패키지(테스트 의존 포함) 중 모듈 안이거나 로컬 경로로 `replace` 한 것의 소스와 embed 파일
- `go.mod`, `go.sum`, `go.work`, `go.work.sum`, `vendor/modules.txt`, `default.pgo`
- devflow 버전(알 수 없거나 수정된 빌드는 실행 파일의 해시), Go 버전과 빌드에 영향을 주는 `go env` 값, `GODEBUG`
- `args`, `record` 의 환경 변수 값, 파일, 도구 출력, `--input` 값

### 기록하지 않는 대상

입력을 모두 알 수 없는 대상은 기록하지 않습니다.

- `always` 에 맞는 대상
- 해시를 만들 수 없는 대상: 로드할 수 없는 패키지나 의존, 디렉터리를 가리키는 `testdata` 의 symlink, `-overlay`, `-modfile`, `-toolexec`, `-pgo=<파일>`
- 실패한 대상, 실행 전에 다시 계산한 해시가 계획과 다른 대상
- `allow_skips` 에 없는 건너뛴 테스트가 있는 대상
- 테스트 로그를 얻지 못한 대상: `args` 나 `GOFLAGS` 의 `-exec`, `-c`, 다른 OS 나 아키텍처 대상, Windows, `m.Run` 을 호출하지 않는 `TestMain`
- `record.env` 에 없는 환경 변수를 읽은 대상. `TMPDIR`, `GOTMPDIR`, `PWD`, `GODEBUG` 는 예외입니다
- 해시에 든 파일, 자기 `testdata`, GOROOT, 모듈 캐시, 임시 디렉터리 밖의 경로를 읽은 대상. 디렉터리 목록 읽기와 없는 파일 확인도 같습니다

### 확인하지 못하는 입력

아래 입력은 테스트 로그에 남지 않습니다. 결과가 여기에 의존하는 패키지는 `record.env`, `record.files`, `record.tools` 에 적거나 `always` 에 넣습니다.

- `m.Run` 이전에 읽는 것: 패키지 변수 초기화, `init`, `TestMain` 의 앞부분
- 테스트가 실행한 다른 프로세스가 읽는 것
- `os.Environ`, `syscall`, cgo 로 읽는 것
- 네트워크와 DB 의 상태, 현재 시각
- cgo 와 asm 이 패키지 디렉터리 밖에서 include 하는 파일, 시스템 라이브러리, C 컴파일러 버전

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

`recorded` 는 통과 기록 때문에 뺀 대상입니다. `record` 에는 환경 변수의 이름만 적습니다. 기록하지 않는 대상의 `hash` 는 `""` 입니다. `estimate_seconds` 는 아직 0 입니다.

### Result

```json
{
  "version": 2,
  "check": "unit",
  "commit": "<commit>",
  "group": "1",
  "targets": [
    {"name": "example.com/example/calc", "result": "pass", "seconds": 0.2, "failed_tests": [], "skipped_tests": [], "not_recorded": ""}
  ],
  "error": ""
}
```

`not_recorded` 는 기록하지 않는 이유이고, 기록할 수 있으면 `""` 입니다. 이유에는 저장소 상대 경로와 변수 이름만 적습니다.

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

형식 버전이 다른 기록 파일은 빈 기록으로 보고 stderr 로 알립니다.
