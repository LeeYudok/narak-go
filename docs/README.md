# narak-go 문서 안내

`narak-go`는 순수 Go 표준 라이브러리로 만든 오피스 문서 변환 엔진과 `nk` CLI 도구 모음이다. AI 에이전트와 개발자가 60초 안에 `nk`를 빌드하고 문서를 변환하도록 핵심 규칙과 문서 지도를 정리한다.

## 반드시 지켜야 할 규칙

아래 네 가지는 `narak-go` 저장소에서 예외 없이 지킨다.

| 규칙 | 내용 | 근거 |
| :--- | :--- | :--- |
| CLI 명칭 고정 | 통합 CLI 바이너리 이름은 항상 `nk`(Windows는 `nk.exe`)로 쓴다. `narak`으로 부르지 않는다. | `AGENTS.md` 3절 |
| 표준 라이브러리 전용 | `go.mod`에 외부 의존성(`require`)을 넣지 않는다. CGO(`import "C"`)도 금지한다. | `AGENTS.md` 1절 |
| 오프라인 빌드 보장 | 모든 빌드와 테스트는 `GOPROXY=off GOSUMDB=off` 환경에서 통과해야 한다. | `AGENTS.md` 1절 |
| 단일 게이트 검증 | 코드를 고친 뒤에는 `go run ./scripts/go/buildcheck`를 통과해야 한다. | `AGENTS.md` 4절 |

## 60초 빠른 시작

폐쇄망이나 로컬 환경에서 `nk` 바이너리를 빌드하고 주요 기능을 실행한다. Go 버전은 `go.mod` 기준 `1.27.4`다.

```bash
# 1. 오프라인 단일 바이너리 빌드
CGO_ENABLED=0 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go build -o nk ./cmd/nk

# 2. 버전 확인
./nk --version

# 3. 단일 문서를 마크다운으로 변환
./nk -o ./out sample.hwp

# 4. 폴더 재귀 변환 (압축 해제, 이미지 추출, 메타데이터, JSONL 로그 포함)
./nk -r -i -m -log ./out/convert.jsonl -o ./out ./docs

# 5. 내용 기반 포맷 감지 및 변환 품질 점검
./nk detect sample.xls
./nk check sample.pdf
```

## 문서 지도

필요한 작업에 따라 아래 문서를 먼저 읽는다.

| 문서 | 언제 읽나 |
| :--- | :--- |
| [AGENT-GUIDE.md](AGENT-GUIDE.md) | AI 에이전트가 `nk` CLI, Go 공개 API, MCP 서버, 지원 포맷, 기여 규칙을 한 번에 파악할 때 |
| [QUALITY.md](QUALITY.md) | 포맷별 품질 점수의 기준을 보거나 변환 수정 전후의 점수를 비교할 때 |
| [REAL-SAMPLE-VERIFICATION.md](REAL-SAMPLE-VERIFICATION.md) | 실전 문서 샘플별 변환 결과와 검증 수치를 확인할 때 |
| [../AGENTS.md](../AGENTS.md) | 순수 Go 원칙, Rust 포팅 대비 코딩 규칙(R1~R9), PAE(Programmable AI Engineering) 검증 기준을 확인할 때 |
| [../AGENTS.yaml](../AGENTS.yaml) | 기계 판독용 구성요소 그래프, 명령 목록, 환경변수 키, 정책을 조회할 때 |
| [../README.md](../README.md) | 프로젝트 개요, 디렉터리 구조, 크로스 컴파일을 볼 때 |
