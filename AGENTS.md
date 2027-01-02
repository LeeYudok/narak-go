# AGENTS.md

> **기계 판독용 정보는 `AGENTS.yaml`** — 구성요소 그래프(`nodes`/`edges`), `commands`, `env_keys`, `policies`, `known_issues` 등. 작업 전 이 파일을 먼저 읽고, 구성요소·경로·명령·환경변수가 바뀌면 이 문서와 **함께** 갱신한다. 두 파일이 어긋나면 실제 코드·파일시스템을 확인해 둘 다 고친다. 고친 뒤엔 `bun run ./scripts/bun/check-agents-yaml.ts` 로 검증한다. 날짜·버전 값은 항상 따옴표로 감싼다. 문서 현행화는 `dok3-docs-sync` 를 쓴다.

이 저장소(`narak-go`)에서 작업하는 모든 에이전트와 개발자는 아래 개발 표준을 반드시 준수한다.

`narak-go`는 순수 Go + zero-dependency로 개발하고, 이후 Rust로 포팅한다. 모든 코드는 Rust로 1:1에 가깝게 옮길 수 있게 작성한다. 규칙에 없는 상황에서도 이 목적에 맞게 판단한다.

## 1. 순수 Go 표준 라이브러리 원칙 (필수)

- **외부 Go 모듈 추가 금지**: `go.mod`에 어떤 외부 의존성(`require`)도 추가하지 않는다. 모든 기능은 **Go 표준 라이브러리만** 사용해 구현한다.
- **CGO 금지**: `import "C"`를 사용하지 않으며, `CGO_ENABLED=0` 환경에서도 Windows/macOS/Linux 크로스 컴파일이 가능해야 한다.
- **핵심 기능의 외부 바이너리 의존 금지**: 문서 파싱·변환·생성·감지 등 핵심 엔진은 외부 프로그램 호출 없이 순수 Go 코드로 직접 구현한다.
- **폐쇄망(오프라인) 빌드 보장**: 모든 변경 사항은 `GOPROXY=off GOSUMDB=off` 환경에서 빌드·테스트가 통과해야 한다.

### 1.1 표준 라이브러리 사용 범위

Rust `std`에 대응물이 없는 패키지는 쓰는 곳을 좁힌다. 패키지 위치에 따라 허용 범위가 다르다. 허용 목록 방식이므로 표에 없는 패키지는 쓸 수 없다.

<!-- link:ref narak-go#rust-port-imports sha256=e6cd75d86d05576e -->
| 영역 | 위치 | 허용 (비테스트 파일 기준) |
| :--- | :--- | :--- |
| **core** (핵심 엔진) | 아래 두 영역을 뺀 전부: 루트 `narak`, `narakconvert`, `internal/` 의 포맷·IR·감지·분류·인코딩 패키지. 새 디렉터리도 기본은 core | `bufio`, `bytes`, `embed`, `encoding/binary`, `encoding/hex`, `errors`, `fmt`, `io`, `io/fs`, `iter`, `math`, `os`, `path`, `path/filepath`, `sort`, `strconv`, `strings`, `sync`, `time`, `unicode`, `unicode/utf16`, `unicode/utf8` + 포맷 컨테이너 `archive/zip`, `compress/flate`, `compress/zlib`, `encoding/xml`, `image`, `image/color`, `image/png` |
| **adapter** (I/O 어댑터) | `internal/convertmcp`, `internal/filedel`, `internal/gitea` | core 허용분 + `encoding/json`, `net/http`, `net/url`, `os/exec` |
| **tool** (도구) | `cmd/`, `scripts/` | 표준 라이브러리 전부 |

- **판정은 `scripts/go/rulecheck`가 한다.** 이 표의 원본은 `scripts/go/rulecheck/check.go`의 `classify`·`coreImports`·`adapterImports`다. 표를 바꾸면 코드도 같이 바꾼다.
    - 원본 블록과 이 표는 연결 지도(LeeYudok/skills `dok3-linkmap`)로 이어져 있다. 원본을 바꾸면 이 표 위 `link:ref` 의 해시가 어긋나 `linkcheck` 가 실패한다. 표를 원본에 맞춘 뒤 `linkcheck stamp` 로 해시를 갱신한다.
- 기존 위반은 `scripts/go/rulecheck/baseline.list`에 사유와 함께 승인 목록으로 둔다. 같은 파일에서 여러 번 나오는 위반은 `xN`으로 허용 개수를 적는다.
    - baseline 밖의 위반이나 허용 개수 초과는 실패한다(NEW).
    - 코드를 고쳐 사라졌거나 개수가 줄었는데 목록이 그대로면 실패한다(STALE). 목록을 실제 값으로 낮춘다.
    - **baseline 은 동결이다.** 기준 브랜치보다 항목이 늘거나 허용 개수가 커지면 실패한다(GROWN, `rulecheck -prev`). baseline 은 레거시 부채 전용이고 줄어들기만 한다.
    - 예외는 규칙을 새로 도입할 때 그 규칙의 기존 위반을 한 번 등록하는 경우뿐이다. baseline 의 `@rules` 줄은 검사기가 구현한 규칙 목록과 정확히 같아야 하고, 기준 브랜치 baseline 의 `@rules`에 없던 규칙만 이 예외를 받는다.
    - 새 예외가 정말 필요하면 baseline 이 아니라 `check.go`의 허용 목록이나 규칙을 바꾸고, MR 에서 사람 리뷰를 받는다.
- 포맷 컨테이너 패키지는 Rust 포팅 시 직접 구현하거나 대체 구현으로 교체할 지점이다. 사용 범위를 넓히지 않는다.
    - ZIP 엔트리 쓰기는 `docir.AddZipEntry`를 거친다.
    - XML 이스케이프는 `docir.EscapeXML`을 거친다.
- core 에 표 밖의 패키지(`encoding/json`, `net/http`, `regexp`, `reflect`, `unsafe`, `math/rand`, `crypto/*`, `context`, `os/exec` 등)가 꼭 필요하면 쓰기 전에 사용자에게 묻는다.

## 2. Rust 포팅 대비 코딩 규칙

새로 작성하는 코드와 수정하는 함수에 적용한다. 기존 코드는 수정하는 범위에서만 맞추고, 규칙 정리만을 목적으로 한 일괄 리팩터링은 이슈를 따로 만든 뒤 진행한다.

`[R5]`처럼 표시한 규칙은 rulecheck 가 판정한다(core·adapter 대상, tool 제외). 표시가 없는 규칙은 리뷰에서 판정한다.

### 2.1 데이터와 소유권 (→ 소유권·빌림)

- 순환 참조를 만들지 않는다. 트리·그래프는 슬라이스 + 인덱스(ID)로 관리한다 (→ `Vec` + 인덱스).
- 같은 데이터를 여러 곳에서 포인터로 공유하지 않는다. 소유자는 하나다.
- 읽기 전용 인자와 변경하는 인자를 구분한다 (→ `&T` / `&mut T`).
- 제로값이 유효한 상태라고 가정해야 하는 타입은 생성자 함수(`NewXxx`)를 둔다.

### 2.2 에러 (→ `Result<T, E>` + `enum`)

- 패키지별 커스텀 에러 타입을 두고, 종류는 `Kind` 상수로 구분한다.
- 에러 판별은 `errors.Is`/`errors.As`로 한다.
- 에러 판별에 `err.Error()` 문자열을 비교하지 않는다(`==`, `strings.Contains` 등). `[R8]`
- core·adapter 에서 `panic`을 쓰지 않는다. 불변식 위반도 에러로 반환한다. `[R6]` `recover`로 제어 흐름을 만들지 않는다.

### 2.3 없음 표현 (→ `Option<T>`)

- `nil`을 "값 없음"의 의미로 쓰지 않는다. `(value, ok bool)` 등 명시적 표현을 쓴다.
- 결과가 전부 `nil`인 return(`return nil, nil`)을 쓰지 않는다. `[R9]`

### 2.4 타입 (→ trait / enum)

- core 에서 `interface{}`/`any` 타입과 type switch를 쓰지 않는다. 종류가 정해진 값은 `Kind` 태그 + 구조체로 표현한다 (→ `enum`). `[R5]`
    - 허용: 모든 case 가 `xml.*` 타입인 type switch(`encoding/xml` Token API), 제네릭 제약 `[T any]`, adapter 의 JSON-RPC 페이로드.
- 인터페이스는 메서드 1~3개로 작게 유지한다 (→ trait). `docir.Codec`(`Format`, `Encode`, `Decode`)이 기준이다.
- 제네릭은 단순하게 쓰고 복잡한 제약을 두지 않는다.
- 구조체 임베딩을 남용하지 않는다. 필드로 명시적으로 보유한다.
- struct tag는 I/O 어댑터의 직렬화 타입에만 쓴다. 핵심 엔진은 `encoding/xml` 토큰 스트림을 직접 처리한다.

### 2.5 동시성 (→ `std::thread` + `mpsc`)

- 공유 상태 대신 채널로 메시지를 전달한다.
- 고루틴을 대량 생성하지 않는다. 고정 개수 워커 풀을 쓴다(§3 `autoWorkers` + 세마포어).
- 뮤텍스가 필요하면 보호 대상과 함께 한 구조체에 모은다 (→ `Arc<Mutex<T>>`).
- 종료 신호는 done 채널로 단순하게 처리한다.

### 2.6 구조

- 전역 변수와 `init()`을 쓰지 않는다. `init()` 금지는 모든 영역의 비테스트 파일에 적용되며 rulecheck R4 가 판정한다.
    - 전역 변수 예외: `//go:embed` 템플릿, 시그니처·매핑 표처럼 초기화 후 변경하지 않는 패키지 수준 값 (→ `static`/`const`/`include_bytes!`). 이런 값을 런타임에 수정하지 않는다.
- 순수 로직(파싱·변환)과 I/O(파일·네트워크·프로세스)를 분리한다. `Codec`의 `Encode`/`Decode`는 `[]byte`를 주고받고 파일을 직접 열지 않는다.
- core 는 stdout·stderr 에 직접 쓰거나 로그를 남기지 않는다. 건너뛴 작업(풀지 못한 이미지, 읽지 못한 스트림, 확장자와 다른 내용 등)은 조용히 버리지 말고 결과값의 경고 목록(예: `markdown.Report.Warnings`, `hwp.Document.Warnings`)으로 돌려준다. 로그는 tool·adapter(`cmd/nk`의 `-log`·`-v`, `cmd/mcp-convert`의 stderr)가 남긴다.
- 핵심 엔진은 정규식 대신 수동 파싱(`strings.Split`, 상태 머신)을 쓴다.
- 직렬화가 새로 필요하면 길이 접두사 바이너리나 줄 단위 텍스트처럼 직접 파싱하는 포맷을 우선한다.

### 2.7 테스트

- 입력/출력 기반 테이블 테스트를 위주로 작성한다.
- 테스트 입력·기대값은 가능하면 `testdata/`에 원본 파일 또는 텍스트로 두어 Rust 테스트에서 재사용할 수 있게 한다.

## 3. 아키텍처 및 확장성 표준

- 전체 포맷의 Markdown 변환 경로는 `internal/markdown`에서 관리한다.
- `cmd/internal/archive`는 7z의 Copy, LZMA, LZMA2, Deflate, BZip2 단일 코덱을 순수 Go로 해제한다. 암호화나 복합 필터는 오류로 반환한다.
- 포트를 열 수 없는 환경에서도 검증하도록 CLI 테스트는 `cmd/internal/testhttp`를 직렬 테스트에서만 사용한다.

- **공통 IR 단일화**: 모든 양방향 포맷은 `internal/docir`의 `Document` IR과 `docir.Codec`(`Format`, `Encode`, `Decode`) 인터페이스를 구현한다.
- **중복 금지**: XML 이스케이프, 결정적 ZIP 엔트리 작성, 시트→테이블 변환 등 공통 로직은 `internal/docir/helpers.go`를 재사용한다.
- **공개 API 경계**: 외부 모듈(로컬 `replace narak => ../narak-go`)은 루트 패키지 `narak`(`narak.go`)을 진입점으로 사용하며, 새 포맷은 `CodecFor`에 등록한다. (`narakconvert`는 하위 호환용으로 유지)
- **CLI 바이너리 이름 엄수 (`nk` 고정)**: 이 저장소의 통합 CLI 바이너리 이름은 반드시 **`nk`** (`cmd/nk`, Windows `nk.exe`)를 사용한다. Go 모듈명이 `narak`이더라도 CLI 명령·빌드 산출물·문서·예시에서 `narak` / `narak.exe`로 임의 표기하지 않는다.
- **한글 양식 편집·구조 검사**: `nk edit -map edits.json -o 결과.hwpx 양식.hwpx` 와 `nk validate [-json] [-strict] 결과.hwpx` 를 쓴다. Go API 는 `narak.ReplaceText`, `narak.ApplyFormEdits`, `narak.ValidateHWP` 다.
- **공문·보고서 조판 생성·미리보기·검증 구분**: `nk compose -spec plan.json -o 결과.hwpx [-preview ./preview]`, `nk preview -o ./preview [-pdf 결과.pdf] 결과.hwpx`, `nk validate -json 결과.hwpx` 를 쓴다. Go API 는 `narak.Compose`, `narak.WriteComposed`, `narak.InspectHWP`, `narak.AnalyzeLayout`, `narak.RenderPreview`, `narak.WritePreview` 다.
- **골든 템플릿 내장**: 실제 오피스(공공 한글 등) 호환에 필요한 헤더·매핑 테이블은 `//go:embed`로 바이너리에 내장한다.
- **리소스 안전장치**: 대량 병렬 처리 CLI는 유휴 CPU 기반 동적 워커 제한(`autoWorkers`, 최소 1)과 세마포어 워커 풀을 유지한다.

## 4. PAE (Programmable AI Engineering) 검증 표준

- **라운드트립 멱등성 필수**: 모든 `Codec`은 `docir.VerifyRoundTrip` 테스트를 통과해야 한다(결정적 바이트 출력 + 무손실 라운드트립 + 2차 재인코딩 고정점).
- **실전 호환성 회귀 방지**: 실제 오피스 앱에서 발견된 호환성·크래시 조건은 즉시 `TestPAE_*_Spec` 테스트로 코드에 고정한다.
- **커밋 전 필수 검증**: 아래 한 줄이 통과해야 한다. CI(`.gitlab-ci.yml`)도 같은 명령만 호출한다.

```bash
go run ./scripts/go/buildcheck
```

- `buildcheck`는 gofmt 검사 → `go vet` → `CGO_ENABLED=0 go build` → 테스트와 커버리지 검사 → `rulecheck`(기준 브랜치 대비 baseline 동결 포함) → 평가기 변이 평가를 순서대로 실행한다. 하위 go 명령은 `GOPROXY=off GOSUMDB=off`로 실행한다.
    - 테스트는 `go test -coverpkg=./...`로 전체 패키지의 프로파일을 만든다. `rulecheck`는 전체와 §1.1 영역별 statement 커버리지를 검사한다.
    - 기준 브랜치는 `-base-ref`(기본 `origin/main`)다. 로컬에서 기본 원격 참조가 없으면 `refs/heads/main`으로 비교한다. CI와 명시적으로 지정한 참조는 대체하지 않는다. 두 참조가 모두 없으면 `git fetch origin main`을 하거나 검증 가능한 기준 커밋을 `-base-ref`로 지정한다.
    - 빠른 반복용으로 `-skip-test`, `-skip-mutation`을 쓸 수 있지만 커밋 전에는 전체를 돌린다.
- `rulecheck`는 R1(`go.mod` require 없음), R2(`import "C"` 없음), R3(§1.1 영역별 import), R4(`init()` 없음), R5(`any`·`interface{}`·type switch), R6(`panic`), R8(에러 문자열 비교), R9(전부 `nil`인 return)를 판정한다. 종료 코드는 0 PASS, 1 FAIL, 2 검사 불능이다. `go test ./...`의 `TestRepoConforms`도 같은 검사를 하므로 테스트 단계에서도 막힌다.
- 검사기 자체의 신뢰성은 §5 의 자체 테스트와 변이 평가가 보장한다.
- §2 규칙 중 rulecheck 가 판정하지 않는 항목(소유권, 에러 타입 설계, 전역 변수, 동시성 등)은 리뷰에서 판정한다. 전역 변수 규칙은 불변 테이블과 일반 전역 변수를 문법만으로 구분할 수 없어 기계 판정에서 뺐다. §2 를 어긴 코드를 새로 넣었다면 고치고, 불가피하면 이유를 MR 본문에 적는다.
- 오프라인 셸에서는 `./scripts/buildcheck.sh`를 실행한다. `go.mod`의 최소 버전을 충족하는 Go를 PATH, 로컬 설치 경로, 모듈 캐시에서 찾아 다운로드 없이 같은 검사를 실행한다. 호환 버전이 하나도 없으면 사전에 설치해야 한다.

### 4.1 HWP·HWPX 뷰어 후보

원본 HWP와 `nk`가 만든 HWPX를 같은 렌더러, 버전, 글꼴과 배율에서 비교한다. 쪽수 외에 쪽번호, 홀수·짝수 머리말과 꼬리말, 구역 간 상속, 표의 셀 병합과 그림·글상자 위치를 확인한다. 아래 후보는 로컬 검증 도구로 사용한다.

| 후보 | 검증에 쓸 범위 |
| --- | --- |
| [rhwp](https://github.com/edwardkim/rhwp) | HWP·HWPX 페이지 렌더링. `@rhwp/core`의 쪽수와 SVG를 Chrome 헤드리스에서 비교할 수 있다. |
| [ClassingHWP](https://github.com/ClassingHWP/classinghwp/blob/main/web/README.md) | HWP·HWPX를 별도 C++·Skia/WASM 엔진으로 렌더링한다. 뷰어의 `ready`와 `pageCount`를 이용해 쪽수와 화면을 교차 검증한다. |
| [jhwpx.js](https://github.com/damulhan/jhwpx.js) | HWP·HWPX를 브라우저에서 열어 본문과 표를 대조한다. HWP 파싱에 `hwpxjs`를 사용하므로 rhwp와 비교할 때 파서 계보가 겹친다. |
| [hwpxjs](https://github.com/ssabro/hwpxjs) | HWP 5.0 파싱과 HWPX 매니페스트·섹션 순서·병합 셀·이미지 참조를 대조한다. 머리말·꼬리말·각주는 본문 흐름에 펼쳐 출력하므로 해당 개체의 쪽 배치 비교에는 한계가 있다. |
| [hwp.js](https://github.com/hahnlee/hwp.js) | HWP 5.x 원본의 브라우저 미리보기와 일부 본문·표 확인에 쓴다. HWPX 입력은 지원하지 않는다. |
| [LibreOffice + H2Orestart](https://github.com/ebandal/H2Orestart) | HWP·HWPX를 헤드리스로 PDF에 출력해 전체 쪽수와 페이지 배치를 대조한다. |
| [한컴오피스 Web](https://www.hancom.co.kr/product/solution/webOffice) · [사이냅 문서뷰어](https://www.synapsoft.co.kr/documentviewer/) | 구축된 환경이 있다면 HWP·HWPX 표시 결과를 추가로 대조한다. 한컴 호환성 판정에는 한컴에서 직접 확인한 결과를 기록한다. |

브라우저 간 차이가 재현되면 원본 레코드와 결과 HWPX XML을 대조한다. 회귀 테스트에는 재현에 필요한 구조와 참조를 고정한다. 실기·자동 검사 결과는 [HWP 계열 검증 문서](scripts/go/pae/testdata/hwp-family/README.md)에 남긴다.

## 5. 평가기 독립성

코드를 작성하는 에이전트(실행기)가 판정 기준(평가기)을 고쳐 게이트를 통과시키지 못하게 한다.

- **게이트 파일**: `scripts/go/rulecheck/**`, `scripts/go/buildcheck/**`, `AGENTS.md`, CI 설정(`.gitlab-ci.yml`, 이후 `.forgejo/workflows/**`).
    - 에이전트는 이슈가 게이트 변경을 명시적으로 요구할 때만 이 파일들을 고친다. 그 외 작업에서 게이트가 실패하면 코드를 고친다.
    - 게이트 파일을 바꾼 MR 은 사람이 리뷰하고 머지한다.
- **검사기 자체 검증**:
    - `scripts/go/rulecheck/check_test.go`: 위반 주입 탐지, baseline 승인·NEW·STALE·GROWN, 잘못된 입력 실패, 결정적 출력.
    - `go run ./scripts/go/rulecheck/mutation`: `check.go`와 `coverage.go`의 안전 장치를 하나씩 바꾼다. 자체 테스트가 모든 변이를 탐지해야 통과한다.
    - 변이 대상 코드를 바꾸면 변이 목록(`mutation/main.go`)도 같이 갱신한다. 변이 대상 문자열이 사라지면 실행기가 실패해 갱신을 강제한다.
