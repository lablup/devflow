# devflow

Check tooling shared by repositories. Usage and formats are in `README.md`.

## Layout

| Path | Content |
|---|---|
| `config/` | reads `.devflow.yaml`. Public package imported by other repositories |
| `cmd/devflow/` | executable. No logic |
| `internal/cli/` | commands, one file each, and exit codes |
| `internal/plan/` | plan format (`plan.go`), target selection (`select.go`), grouping (`group.go`) |
| `internal/scope/` | targets chosen by changed files and the `changed.files` rules, files of command checks. Reads no files and no git |
| `internal/result/` | result format |
| `internal/gate/` | compares the plan with the results |
| `internal/record/` | pass record format |
| `internal/inputs/` | target hashes, test log checks |
| `internal/golang/` | `go list`, `go test -json`, `go build`, functions of test files |
| `internal/node/` | commands of node and command checks, Vitest runs, files that the configurations name |
| `internal/gitrepo/` | git reads |
| `internal/jsonfile/` | JSON file reads and writes |
| `internal/lintconfig/` | shared lint rules and the comparison of a `.golangci.yml` with them. Documented in `docs/lint-rules.md`, whose example a test checks |
| `lint/` | golangci-lint module plugin `devflow` and its analyzers. Public packages imported by other repositories. Rules and how to add one: `lint/README.md` |
| `testdata/example/` | example module of the end-to-end tests |
| `.github/workflows/go.yml` | reusable workflow that Go repositories call: `docs/go-workflow.md` |
| `.github/workflows/example.yml`, `.devflow.yaml` | run `go.yml` on the example module |
| `.devflow.yaml` | also the default checks of this repository: `vet`, `test` |
| `.githooks/pre-commit` | gofmt check of staged Go files. Enable: "Commit hook" in `README.md` |
| `.github/workflows/node.yml` | reusable workflow that Node repositories call: `docs/node-workflow.md` |
| `testdata/example-react/`, `.github/workflows/example-node.yml` | example package of `node.yml` and its run |
| `eslint/`, `package.json` | ESLint plugin `devflow`, installed from git by the root `package.json`. Usage and rules: `eslint/README.md` |
| `.github/workflows/eslint-plugin.yml` | runs the tests of `eslint/` through `node.yml` |
| `docs/` | usage documents |

## Rules

- This is a public repository. Keep internal addresses, private IPs, internal links and local paths out of code, test data, commits, pull requests and CI logs.
- Do not write real token or password values, not even in examples and test data.
- Do not add configuration keys for features that are not implemented.
- A change to the public API of `config`, a JSON format or an exit code updates `README.md`. An incompatible format change raises `version`.
- Empty lists in JSON are `[]`, not `null`.
- `run` and `build` take their settings from the plan only.
- `go test` needs no network and no Node. Tests stand in a fake executable for Vitest.
- A change whose effect is unknown runs every target.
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

- `.githooks/pre-commit` checks the format of staged Go files only.
- The default checks of `.devflow.yaml` are `vet` (`go vet` on the packages of the Go files) and `test` (`go test`, `scope: tests`); `go run ./cmd/devflow verify` runs them on the committed changes. `example`, `example-react` and `eslint-plugin` are not default checks.
