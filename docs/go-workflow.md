# Go workflow

`.github/workflows/go.yml` 은 `.devflow.yaml` 의 검사 하나를 계획, 묶음마다의 실행, 판정 순서로 돌리는 재사용 workflow 입니다. 검사와 계획의 형식은 [`README.md`](../README.md) 를 따릅니다.

## 호출

```yaml
name: test

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read

jobs:
  unit:
    uses: lablup/devflow/.github/workflows/go.yml@<commit>
    with:
      check: unit
      db-image: postgres:17
      env: |
        DATABASE_URL=postgres://postgres@localhost:5432/postgres?sslmode=disable
```

- workflow 는 커밋으로 고정해 호출합니다. `devflow` 명령도 같은 커밋에서 빌드합니다.
- 권한은 `contents: read` 만 사용하고 비밀 값은 받지 않습니다.
- 한 실행에서 같은 검사는 한 번만 호출합니다. artifact 이름이 검사 이름으로 정해집니다.
- `job.workflow_sha` 를 사용하므로 GitHub Enterprise Server 에서는 동작하지 않습니다.

## 입력

| 입력 | 기본값 | 내용 |
|---|---|---|
| `check` | 필수 | `.devflow.yaml` 의 검사 이름 |
| `prepare` | 없음 | 계획, 실행, 컴파일 전에 실행하는 준비 명령 |
| `fetch-depth` | `1` | checkout 의 깊이. `0` 은 전체 이력 |
| `test-command` | `devflow run ...` | 묶음 하나를 실행하고 `DEVFLOW_RESULT` 파일을 쓰는 명령 |
| `verify-command` | 없음 | 판정이 통과한 후 결과를 확인하는 명령. 실패하면 판정 job 이 실패합니다 |
| `db-image` | 없음 | 실행 job 의 PostgreSQL 이미지. 빈 값이면 DB 를 띄우지 않습니다 |
| `env` | 없음 | 한 줄에 하나인 `이름=값`. 로그에 남으므로 비밀 값은 넣지 않습니다 |
| `all` | `false` | 통과 기록을 무시합니다 |
| `go-version-file` | `go.mod` | Go 버전을 읽는 파일. 루트에 `go.mod` 가 없는 저장소는 지정합니다 |
| `runs-on` | `ubuntu-latest` | runner label |
| `timeout-minutes` | `30` | job 마다의 시간 제한 |

명령은 저장소 루트에서 `bash -eo pipefail` 로 실행하고 `devflow` 는 `PATH` 에 있습니다.

| 명령 | 환경 변수 |
|---|---|
| `test-command` | `DEVFLOW_PLAN`(계획 파일), `DEVFLOW_GROUP`(묶음 이름), `DEVFLOW_RESULT`(결과 파일) |
| `verify-command` | `DEVFLOW_PLAN`, `DEVFLOW_RESULTS`(결과 파일의 디렉터리) |

`env` 는 준비 명령, 계획, 실행, 컴파일, 확인에 적용합니다. 판정 job 은 `prepare` 를 실행하지 않습니다.

## job

| job | 실행 조건 | 하는 일 |
|---|---|---|
| `plan` | 늘 | 통과 기록을 복원하고 `devflow plan` 을 실행합니다. PR 은 base 커밋의 `.devflow.yaml` 을 읽습니다 |
| `run` | 묶음이 있는 경우 | 묶음마다 `test-command` 를 실행하고 결과를 artifact 로 올립니다. 한 묶음이 실패해도 나머지는 계속합니다 |
| `gate` | 늘 | `devflow gate` 를 실행하고 출력을 job 요약에 적습니다. 계획이 없거나 앞 job 이 실패, 취소된 경우에도 실패합니다 |
| `record` | 기본 브랜치의 PR 이 아닌 실행, 계획 성공 | 테스트가 실패해도 `devflow record` 를 실행하고 통과 기록을 저장합니다 |
| `build cache` | 기본 브랜치의 PR 이 아닌 실행, 계획 성공 | 검사의 모든 패키지를 계획의 `args` 로 컴파일하고 빌드 캐시를 저장합니다. 테스트는 실행하지 않습니다 |

PR 의 `.devflow.yaml` 변경은 머지 후 적용됩니다. base 에 파일이 없으면 PR 의 파일을 읽고, 파일은 있는데 검사가 없으면 계획이 실패합니다.

DB 는 `postgres` 사용자, 비밀번호 없음(`POSTGRES_HOST_AUTH_METHOD=trust`), `localhost:5432` 입니다.

필수 검사로 지정하는 check 이름은 `<호출하는 job 이름> / gate` 입니다.

## 통과 기록과 캐시

| 캐시 | key | 저장 | 복원 |
|---|---|---|---|
| 통과 기록 | `devflow-records:<check>:<run id>-<attempt>` | `record` | `plan`, `record` 가 가장 최근 것 |
| 빌드와 module | `devflow-go:<os>-<arch>:<check>:<sha>` | `build cache` | 모든 job 이 가장 최근 것 |

- `setup-go` 의 캐시는 끕니다.
- 동시에 끝난 기본 브랜치의 실행은 뒤에 저장한 기록이 남습니다. 빠진 기록의 패키지는 다시 실행됩니다.

## Fork PR

- `pull_request` 로 호출하면 비밀 값 없이 실행됩니다.
- `record` 와 `build cache` 는 실행하지 않습니다. PR 실행이 만든 캐시는 GitHub 이 그 PR 의 범위로 제한하므로 기본 브랜치의 캐시는 바뀌지 않습니다.
- `pull_request_target` 으로는 호출하지 않습니다. PR 의 코드가 아닌 base 를 checkout 합니다.

## 예제

`.github/workflows/example.yml` 이 루트 `.devflow.yaml` 의 `example` 검사(`testdata/example`)로 `go.yml` 을 호출합니다. `go.yml`, `example.yml`, `.devflow.yaml` 이 바뀐 PR 과 `main` push 에서만 실행합니다.
