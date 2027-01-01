# Node workflow

`.github/workflows/node.yml` 은 `kind: node` 검사 하나를 실행하는 재사용 workflow 다. plan, 묶음별 run, gate 순서다. 검사와 계획의 형식은 [`README.md`](../README.md) 를 따른다.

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
  web:
    uses: lablup/devflow/.github/workflows/node.yml@<commit>
    with:
      check: web
      scope: changed
```

- workflow 는 커밋으로 고정한다. `devflow` 는 같은 커밋에서 빌드한다.
- `contents: read` 만 필요하고 secret 을 받지 않는다.
- artifact 이름이 검사 이름에서 나오므로 한 실행에서 검사 하나는 한 번만 호출한다.
- `job.workflow_sha` 를 쓰므로 GitHub Enterprise Server 에서는 동작하지 않는다.

## 입력

| 입력 | 기본값 | 내용 |
|---|---|---|
| `check` | 필수 | `.devflow.yaml` 의 검사 이름. `kind` 가 `node` 가 아니면 실패한다 |
| `prepare` | 없음 | 설치 후, 대상 실행 전에 저장소 루트에서 실행하는 명령(코드 생성, 빌드 등) |
| `fetch-depth` | `1` | checkout 깊이. 전체 이력은 `0` |
| `env` | 없음 | `NAME=value` 줄. 로그에 남으므로 secret 을 넣지 않는다 |
| `scope` | `all` | `changed` 는 PR 이 바꾼 파일에 따라 테스트를 고른다. PR 이 아닌 실행은 늘 `all` 이다. 다른 값은 실패한다 |
| `node-version-file` | `.nvmrc` | Node 버전을 적은 파일 |
| `package-json-file` | `package.json` | `packageManager` 로 pnpm 버전을 정하는 파일. 그 디렉터리에서 `pnpm install --frozen-lockfile` 을 실행한다 |
| `runs-on` | `ubuntu-latest` | runner label |
| `timeout-minutes` | `30` | job 마다의 제한 시간 |

## Job

| Job | 실행 조건 | 하는 일 |
|---|---|---|
| `plan` | 늘 | `devflow plan`. PR 은 base 커밋의 `.devflow.yaml` 을 읽는다. Node 를 설치하지 않는다 |
| `run` | 묶음이 있는 경우 | Node 와 pnpm 설치, `prepare`, `devflow run`, 결과 올리기. 한 묶음이 실패해도 다른 묶음은 계속한다 |
| `gate` | 늘 | `devflow gate` 결과를 job summary 에 쓴다. 계획이 없거나 앞 job 이 실패하거나 취소된 경우도 실패한다 |

- 필수 검사로 지정할 이름은 `<호출 job 이름> / gate` 다.
- base 에 `.devflow.yaml` 이 없으면 PR 의 파일을 읽는다. base 의 파일에 그 검사가 없으면 계획이 실패한다. 새 검사를 추가하는 PR 은 머지 전에 통과하지 못한다.
- 통과 기록을 쓰지 않으므로 `record` job 이 없다.
- pnpm store 는 `pnpm-lock.yaml` 의 해시를 키로 캐시한다. 기본 브랜치의 실행만 저장한다.
- `pull_request_target` 으로 호출하지 않는다. PR 의 코드가 아니라 base 를 checkout 한다.

## 예제

`.github/workflows/example-node.yml` 이 루트 `.devflow.yaml` 의 `example-react` 검사(`testdata/example-react`)를 `scope: changed` 로 호출한다.
