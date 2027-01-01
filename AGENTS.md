# devflow

Check tooling shared by repositories. Usage and formats are in `README.md`.

## Layout

| Path | Content |
|---|---|
| `config/` | reads `.devflow.yaml`. Public package imported by other repositories |
| `cmd/devflow/` | executable. No logic |
| `internal/cli/` | commands, one file each, and exit codes |
| `internal/plan/` | plan format (`plan.go`), target selection (`select.go`), grouping (`group.go`) |
| `internal/result/` | result format |
| `internal/gate/` | compares the plan with the results |
| `internal/record/` | pass record format |
| `internal/inputs/` | target hashes, test log checks |
| `internal/golang/` | `go list`, `go test -json` |
| `internal/gitrepo/` | git reads |
| `internal/jsonfile/` | JSON file reads and writes |
| `lint/devflow/` | golangci-lint module plugin `devflow`. 다른 저장소가 import 하는 공개 패키지 |
| `lint/rules/` | plugin 의 analyzer. analyzer 마다 파일 하나. 공개 패키지 |
| `testdata/example/` | example module of the end-to-end tests |

## Rules

- This is a public repository. Keep internal addresses, private IPs, internal links and local paths out of code, test data, commits, pull requests and CI logs.
- Do not write real token or password values, not even in examples and test data.
- Do not add configuration keys for features that are not implemented.
- A change to the public API of `config`, a JSON format or an exit code updates `README.md`. An incompatible format change raises `version`.
- Empty lists in JSON are `[]`, not `null`.
- `run` takes its settings from the plan only.
- `gate` does not pass a target it could not verify.
- A target whose inputs cannot all be known is not recorded. A change to when a target is not recorded updates "Pass records" in `README.md`.
- Values of environment variables go into hashes only, never into output, logs or JSON.
- Write code, comments, error messages, commits and pull requests in concise English.
- Pin external actions to a commit.
- The required CI check is named `ci`.

## Lint 규칙 추가

1. `lint/rules/<이름>.go` 에 `*analysis.Analyzer` 를 돌려주는 생성자 함수를 둡니다. 생성된 파일은 건너뛰고, 메시지에 대신 쓸 방법을 적습니다.
2. `lint/devflow` 의 `BuildAnalyzers` 에 더합니다. 설정이 필요한 경우 `settings` 에 키를 더하고 `New` 에서 검사합니다.
3. `lint/rules/testdata/src/<이름>/` 에 `// want` 주석을 둔 예를 만들고 `analysistest` 테스트를 더합니다. 찾지 않아야 하는 경우도 넣습니다.
4. `README.md` 의 Lint 절에 규칙, 예외, 설정을 적습니다.

golangci-lint 본체는 의존성에 더하지 않습니다.

## Checks

```sh
gofmt -l .
go vet ./...
go test ./...
```
