# devflow

Check tooling shared by repositories. Usage and formats are in `README.md`.

## Layout

| Path | Content |
|---|---|
| `config/` | reads `.devflow.yaml`. Public package imported by other repositories |
| `cmd/devflow/` | executable. No logic |
| `internal/cli/` | commands, one file each, and exit codes |
| `internal/plan/` | plan format (`plan.go`), target selection (`select.go`), grouping (`group.go`) |
| `internal/scope/` | 바뀐 파일이 고르는 패키지와 `changed.files` 규칙. 파일과 git 을 읽지 않는다 |
| `internal/result/` | result format |
| `internal/gate/` | compares the plan with the results |
| `internal/record/` | pass record format |
| `internal/inputs/` | target hashes, test log checks |
| `internal/golang/` | `go list`, `go test -json`, `go build` |
| `internal/gitrepo/` | git reads |
| `internal/jsonfile/` | JSON file reads and writes |
| `lint/` | golangci-lint module plugin `devflow` and its analyzers. Public packages imported by other repositories. Rules and how to add one: `lint/README.md` |
| `testdata/example/` | example module of the end-to-end tests |
| `.github/workflows/go.yml` | reusable workflow that Go repositories call: `docs/go-workflow.md` |
| `.github/workflows/example.yml`, `.devflow.yaml` | run `go.yml` on the example module |
| `docs/` | usage documents |

## Rules

- This is a public repository. Keep internal addresses, private IPs, internal links and local paths out of code, test data, commits, pull requests and CI logs.
- Do not write real token or password values, not even in examples and test data.
- Do not add configuration keys for features that are not implemented.
- A change to the public API of `config`, a JSON format or an exit code updates `README.md`. An incompatible format change raises `version`.
- Empty lists in JSON are `[]`, not `null`.
- `run` 과 `build` 는 설정을 계획에서만 읽는다.
- 무엇을 실행할지 알 수 없는 변경은 모든 대상을 실행한다.
- The same input gives the same plan, without empty groups. "Groups" in `README.md` describes the calculation.
- `gate` does not pass a target it could not verify.
- A target whose inputs cannot all be known is not recorded. A change to when a target is not recorded updates "Pass records" in `README.md`.
- Values of environment variables go into hashes only, never into output, logs or JSON.
- Write code, comments, error messages, commits and pull requests in concise English.
- Pin external actions to a commit.
- The required CI check is named `ci`.

## Checks

```sh
gofmt -l .
go vet ./...
go test ./...
```
