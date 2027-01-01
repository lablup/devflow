# Lint

`lint/devflow` 는 golangci-lint module plugin `devflow` 이고 analyzer 는 `lint/rules` 에 있습니다. golangci-lint 본체는 의존성에 없으며, 사용하는 저장소가 자기 lint 명령에서 plugin 을 등록합니다.

```go
package main

import (
	"fmt"
	"os"

	"github.com/golangci/golangci-lint/v2/pkg/commands"
	"github.com/golangci/plugin-module-register/register"

	"github.com/lablup/devflow/lint/devflow"
)

func main() {
	register.Plugin(devflow.Name, devflow.New)
	if err := commands.Execute(commands.BuildInfo{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
}
```

`.golangci.yml`:

```yaml
version: "2"
linters:
  enable:
    - devflow
  settings:
    custom:
      devflow:
        type: module
        settings:
          forbid:
            - func: time.Sleep
              message: wait on a channel
            - func: (*example.com/app/db.Pool).Reset
              message: open a pool of its own
```

## `globalstate`

생성된 파일을 제외한 `_test.go` 파일에서 다음을 찾습니다.

- `os.Setenv`, `os.Unsetenv`, `os.Clearenv`, `os.Chdir` 호출
- `testing` 의 `Setenv`, `Chdir` 호출(`T`, `B`, `F`, `TB`)
- `slog.SetDefault`, `log.SetOutput`, `log.SetFlags`, `log.SetPrefix` 호출
- 패키지 변수(다른 패키지 포함)의 변경: 대입, 복합 대입, `++`, `--`, `range` 의 대입, 필드, 인덱스, 포인터를 거친 대입, `delete`, `clear`. 값을 되돌리는 `t.Cleanup` 안의 대입도 찾습니다
- `forbid` 에 적은 함수의 호출

찾지 않는 것:

- `init` 과 `*testing.M` 을 받는 함수(`TestMain`)의 본문. 안의 함수 리터럴도 포함합니다. `forbid` 의 함수도 같습니다
- 지역 변수와 지역 변수의 필드, 패키지 변수의 선언, `_` 대입
- `_test.go` 가 아닌 파일

타입 정보만 보고 별칭과 호출 안쪽은 따라가지 않아 다음은 찾지 못합니다.

- 지역 변수에 담은 포인터, map, slice 를 거친 패키지 변수의 변경
- 패키지 변수를 바꾸는 메서드 호출(`cache.Store(...)`)과, 패키지 변수나 그 주소를 받아 바꾸는 함수 호출(`copy`, `json.Unmarshal`)
- 호출하지 않고 값으로 넘긴 함수(`t.Cleanup(os.Clearenv)`)

## `forbid`

| Key | Required | Content |
|---|---|---|
| `func` | 예 | `example.com/pkg.Func`, `(*example.com/pkg.Type).Method`, `(example.com/pkg.Type).Method`. `types.Func.FullName` 의 형식이며 타입 매개변수는 적지 않습니다 |
| `message` | 예 | 대신 쓸 방법 |

메서드는 선언한 타입으로 적습니다. 임베딩으로 호출해도 선언한 타입의 메서드로 찾습니다. 위 목록에 이미 있는 함수를 적은 경우 `message` 를 보여줍니다. 모르는 키, 잘못된 형식, 빠진 값, 중복한 `func` 은 에러입니다.

## 규칙 추가

1. `lint/rules/<이름>.go` 에 `*analysis.Analyzer` 를 돌려주는 생성자 함수를 둡니다. 생성된 파일은 건너뛰고, 메시지에 대신 쓸 방법을 적습니다.
2. `lint/devflow` 의 `BuildAnalyzers` 에 더합니다. 설정이 필요한 경우 `settings` 에 키를 더하고 `New` 에서 검사합니다.
3. `lint/rules/testdata/src/<이름>/` 에 `// want` 주석을 둔 예를 만들고 `analysistest` 테스트를 더합니다. 찾지 않아야 하는 경우도 넣습니다.
4. 이 문서에 규칙, 예외, 설정을 적습니다.

golangci-lint 본체는 의존성에 더하지 않습니다.
