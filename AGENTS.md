# devflow

저장소들이 함께 쓰는 검사 도구입니다. 사용법과 형식은 `README.md` 에 있습니다.

## 구조

| 경로 | 내용 |
|---|---|
| `config/` | `.devflow.yaml` 읽기. 다른 저장소가 import 하는 공개 패키지 |
| `cmd/devflow/` | 실행 파일. 로직을 두지 않음 |
| `internal/cli/` | 명령. 명령마다 파일 하나, 종료 코드 |
| `internal/plan/` | 계획 형식(`plan.go`), 대상 선택(`select.go`), 묶음 나누기(`group.go`) |
| `internal/result/` | 결과 형식 |
| `internal/gate/` | 계획과 결과의 비교 |
| `internal/record/` | 통과 기록 형식 |
| `internal/golang/` | `go list`, `go test -json` |
| `internal/gitrepo/` | git 읽기 |
| `internal/jsonfile/` | JSON 파일 읽기, 쓰기 |
| `testdata/example/` | 끝까지 실행하는 테스트의 예제 모듈 |

## 규칙

- 공개 저장소입니다. 코드, 테스트 데이터, 커밋, PR, CI 로그에 내부 주소, 사설 IP, 내부 링크, 로컬 경로를 넣지 않습니다.
- 토큰, 비밀번호의 실제 값을 예제와 테스트 데이터에도 쓰지 않습니다.
- 구현하지 않은 기능의 설정 키를 넣지 않습니다.
- `config` 의 공개 API, JSON 형식, 종료 코드를 바꾸는 경우 `README.md` 를 같이 고칩니다. 호환되지 않는 형식 변경은 `version` 을 올립니다.
- JSON 의 빈 목록은 `null` 이 아니라 `[]` 입니다.
- `gate` 는 확인하지 못한 대상을 통과로 보지 않습니다.
- 코드, 주석, 에러 메시지, 커밋, PR 은 영어로 간결하게 씁니다.
- 외부 action 은 커밋으로 고정합니다.
- CI 의 필수 검사 이름은 `ci` 입니다.

## 확인

```sh
gofmt -l .
go vet ./...
go test ./...
```
