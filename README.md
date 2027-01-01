# devflow

Go, Node 저장소가 함께 쓰는 검사와 workflow 입니다. 지금은 Go 검사를 지원합니다.

`devflow plan` 이 검사의 대상을 묶음으로 나누고, `devflow run` 이 묶음 하나를 실행하고, `devflow gate` 가 계획과 결과를 비교합니다.

## 설치

```sh
go install github.com/lablup/devflow/cmd/devflow@main
```

## 설정

저장소 루트의 `.devflow.yaml` 입니다.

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

| 키 | 필수 | 내용 |
|---|---|---|
| `version` | 예 | `1` |
| `repo.merge_bases` | 아니오 | 문자열 목록 |
| `repo.required_checks` | 아니오 | 문자열 목록 |
| `checks.<이름>` | 아니오 | 검사. 이름은 영문자나 숫자로 시작하고 영문자, 숫자, `.`, `_`, `-` 로 100자까지입니다. 대소문자만 다른 이름은 함께 쓸 수 없습니다 |
| `checks.<이름>.kind` | 예 | `go` |
| `checks.<이름>.dir` | 아니오 | 모듈 디렉터리. 기본 `.`, 저장소 안이어야 합니다 |
| `checks.<이름>.packages` | 아니오 | `go list` 패턴. 기본 `["./..."]` |
| `checks.<이름>.args` | 아니오 | `go test` 에 더하는 인자 |

모르는 키, 중복 키, 잘못된 형식과 값은 `.devflow.yaml:줄:칸: 메시지` 로 모두 알립니다. YAML 문법 오류의 칸은 항상 1 입니다.

Go 코드에서는 `github.com/lablup/devflow/config` 패키지로 읽습니다.

## 명령

```sh
devflow plan --check <이름> [--config-ref <git ref>] [--records <디렉터리>] [--all] [--out <파일>]
devflow run --plan <파일> --group <이름> --out <파일> [--config-ref <git ref>]
devflow gate --plan <파일> --results <디렉터리>
devflow record --plan <파일> --results <디렉터리> --records <디렉터리>
```

- `--config-ref`: 그 ref 의 `.devflow.yaml` 을 읽습니다. PR 에서는 머지 base 를 지정합니다. ref 가 없으면 에러이고, ref 에 파일이 없는 경우만 작업 트리의 파일을 쓰고 stderr 로 알립니다.
- `plan`: 모든 패키지를 묶음 하나(`1`)로 냅니다. 패턴에 맞는 패키지가 없으면 에러입니다. `--records` 는 기록의 형식만 확인합니다.
- `run`: 계획의 commit 이 checkout 되어 있어야 합니다. `go test` 의 출력은 stdout 에 냅니다. 실패가 있어도 결과 파일을 쓴 후 1 로 끝납니다.
- `gate`: 계획의 모든 대상에 `pass` 결과가 정확히 하나 있어야 통과합니다. 결과 디렉터리는 하위 디렉터리까지 `*.json` 을 모두 읽습니다. 묶음이 0개인 계획은 결과 없이 통과합니다.
- `record`: `<디렉터리>/<검사 이름>.json` 을 읽어 다시 씁니다. 파일이 없으면 빈 기록을 씁니다. 항목은 아직 더하지 않습니다.

| 종료 코드 | 뜻 |
|---|---|
| 0 | 통과 |
| 1 | 검사 실패 |
| 2 | 사용법, 설정, 입력 에러 |

## JSON 형식

모르는 필드가 있는 파일은 에러입니다.

### 계획

```json
{
  "version": 1,
  "check": "unit",
  "commit": "<commit>",
  "reason": "every target selected",
  "groups": [
    {"name": "1", "targets": [{"name": "example.com/example/calc", "hash": "", "estimate_seconds": 0}]}
  ],
  "recorded": []
}
```

`recorded` 는 통과 기록으로 건너뛴 대상입니다. `hash`, `estimate_seconds`, `recorded` 는 아직 비어 있습니다.

### 결과

```json
{
  "version": 1,
  "check": "unit",
  "commit": "<commit>",
  "group": "1",
  "targets": [
    {"name": "example.com/example/calc", "result": "pass", "seconds": 0.2, "failed_tests": [], "skipped_tests": []}
  ]
}
```

`result` 는 `pass`, `fail` 입니다. 테스트 파일이 없는 패키지는 `pass`, 빌드 실패는 `fail` 입니다. 결과를 받지 못한 대상은 적지 않습니다.

### 기록

```json
{
  "version": 1,
  "check": "unit",
  "entries": {"<hash>": {"target": "example.com/example/calc", "passed_at": "2027-01-01T00:00:00Z", "commit": "<commit>"}},
  "timings": {"example.com/example/calc": 0.2}
}
```
