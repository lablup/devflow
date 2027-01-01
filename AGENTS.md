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
| `internal/inputs/` | 대상의 해시, 테스트 로그 검사 |
| `internal/golang/` | `go list`, `go test -json` |
| `internal/gitrepo/` | git reads |
| `internal/jsonfile/` | JSON file reads and writes |
| `testdata/example/` | example module of the end-to-end tests |

## Rules

- This is a public repository. Keep internal addresses, private IPs, internal links and local paths out of code, test data, commits, pull requests and CI logs.
- Do not write real token or password values, not even in examples and test data.
- Do not add configuration keys for features that are not implemented.
- A change to the public API of `config`, a JSON format or an exit code updates `README.md`. An incompatible format change raises `version`.
- Empty lists in JSON are `[]`, not `null`.
- `run` takes its settings from the plan only.
- `gate` does not pass a target it could not verify.
- 입력을 모두 알 수 없는 대상은 기록하지 않습니다. 기록하지 않는 경우를 바꾸면 `README.md` 의 "통과 기록" 절을 고칩니다.
- 환경 변수의 값은 해시에만 넣고 출력, 로그, JSON 에 적지 않습니다.
- Write code, comments, error messages, commits and pull requests in concise English.
- Pin external actions to a commit.
- The required CI check is named `ci`.

## Checks

```sh
gofmt -l .
go vet ./...
go test ./...
```
