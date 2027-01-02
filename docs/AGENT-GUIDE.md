# narak-go AI 에이전트 핸드북

이 문서는 AI 에이전트가 `narak-go` 저장소를 즉시 이해하고 활용하도록 만든 독립형 안내서다. `nk` CLI(명령줄 인터페이스) 실행과 Go 공개 API 호출 방법을 다룬다. MCP(Model Context Protocol) 서버 연동, 지원 포맷, 기여 절차도 함께 정리한다.

---

## 1. 프로젝트 개요 및 핵심 원칙

`narak-go`는 한글, 오피스, ODF, PDF, RTF, HTML 문서를 변환하는 순수 Go 엔진이다. HWP·HWPX·DOCX·XLSX·PPTX·ODT·ODS·ODP 등을 마크다운이나 다른 문서로 바꾼다. 향후 Rust로 1:1에 가깝게 포팅할 것을 전제로 설계했다.

| 원칙 | 설명 |
| :--- | :--- |
| `nk` CLI 명칭 고정 | 통합 CLI 바이너리 이름은 항상 `nk`(Windows는 `nk.exe`)다. Go 모듈명이 `narak`이더라도 명령과 문서에서 `narak`으로 쓰지 않는다. |
| 순수 Go 표준 라이브러리 | `go.mod`에 외부 모듈(`require`)을 추가하지 않는다. CGO(`import "C"`)와 핵심 엔진의 외부 바이너리 호출을 금지한다. |
| 오프라인 빌드 보장 | `GOPROXY=off GOSUMDB=off` 폐쇄망 환경에서 빌드, 테스트, 검증 게이트가 모두 통과한다. |
| 내용 우선 포맷·DRM 감지 | `internal/detect`가 확장자보다 매직 바이트와 컨테이너 내부 구조(CFB 스트림, ZIP 엔트리)를 먼저 검사한다. 확장자가 바뀐 파일도 실제 포맷으로 처리하고, DRM(Fasoo, DRMONE)이나 암호화 문서는 에러로 거부한다. |
| 공통 IR과 Codec 단일화 | 모든 양방향 포맷은 `internal/docir`의 공통 중간 표현(`docir.Document`)과 `docir.Codec`(`Format`, `Encode`, `Decode`) 인터페이스를 구현한다. |
| 핵심 엔진 무출력 원칙 | core 패키지는 stdout이나 stderr에 직접 쓰지 않는다. 건너뛴 작업은 결과값의 경고 목록(`Warnings`)으로 반환한다. |

---

## 2. 빠른 시작

### 2.1 오프라인 빌드

`go.mod` 기준 Go 버전은 `1.27.4`다. 로컬 Go 버전으로 네트워크 없이 `nk` 바이너리를 빌드한다.

```bash
CGO_ENABLED=0 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go build -o nk ./cmd/nk
```

Windows용 크로스 컴파일은 `GOOS`와 `GOARCH`를 지정한다.

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go build -o nk.exe ./cmd/nk
```

### 2.2 대표 명령 5가지

가장 자주 쓰는 `nk` 명령 다섯 가지다.

```bash
# 1. 단일 문서를 마크다운으로 변환 (결과: ./out/sample.hwp.md)
./nk -o ./out sample.hwp

# 2. 폴더 재귀 변환 + 압축 해제 + 이미지 추출 + YAML 메타데이터 + JSONL 로그
./nk -r -i -m -log ./out/convert.jsonl -o ./out ./docs

# 3. RAG용 청크 JSON 출력 (-F chunks)
./nk -F chunks -o ./rag sample.hwpx

# 4. 양방향 포맷 변환 (마크다운 -> HWPX)
./nk convert -t out.hwpx in.md

# 5. 내용 기반 포맷 감지 및 변환 품질 진단
./nk detect *.xls
./nk check *.pdf
```

---

## 3. `nk` CLI 전체 레퍼런스

### 3.1 하위 명령 목록

하위 명령을 생략하면 기본으로 `convert`를 실행한다. 표에 적힌 별칭도 사용할 수 있다.

| 하위 명령 | 별칭 | 역할 |
| :--- | :--- | :--- |
| `convert` | `c` | 문서나 폴더를 마크다운, HTML, 텍스트, 청크 JSON 또는 대상 포맷(`-t`)으로 변환한다. |
| `detect` | `d` | 내용 우선 방식으로 실제 포맷, 컨테이너 종류, 확장자 불일치 여부를 탭 구분으로 출력한다. |
| `check` | `k` | 임시 변환 후 글자 수와 표 개수를 세어 품질(`OK`, `SCANNED_OR_EMPTY`, `FAIL`)을 진단한다. |
| `edit` | | `-map`의 문구와 자리표시자를 바꿔 `-o`로 지정한 HWP·HWPX에 저장한다. |
| `validate` | | HWP를 읽고 HWPX의 패키지 참조와 XML 구조를 검사한다. |
| `classify` | `f` | 감지된 포맷과 규칙(`-rules`)에 따라 파일을 하위 폴더로 분류한다. |
| `version` | `--version` | `CHANGELOG.md`에 내장된 현재 버전(`nk 0.7.1` 형식)을 출력한다. |

### 3.2 주요 플래그

`nk convert`의 주요 플래그다.

| 플래그 | 별칭 | 설명 |
| :--- | :--- | :--- |
| `-out DIR` | `-o` | 변환 결과 파일을 저장할 출력 디렉터리를 지정한다. 생략하면 원본 옆에 저장한다. |
| `-recursive` | `-r` | 하위 디렉터리를 재귀 탐색하고 지원 압축 파일 내부 문서도 함께 변환한다. |
| `-images` | `-i` | 첨부 이미지를 추출해 마크다운에 연결한다. PDF 그림은 이 옵션을 켜야 저장하며, `assets/<파일명>/` 대신 마크다운 옆에 `<파일명>_img_<번호>.png` 또는 JPEG로 저장한다. |
| `-frontmatter` | `-m` | 3뎁스 분류(`category_path`), 요약, 키워드 태그를 YAML 앞머리로 붙인다. |
| `-format FMT` | `-F` | 출력 형식을 고른다. `md`(기본), `html`, `text`, `chunks`(RAG용 JSON), `json`(제목별 `sections`와 `tables`, 원문 `markdown`)을 지원한다. |
| `-anchors` | 없음 | 문단과 블록 앞에 `<!-- block: b-N -->` 앵커 주석을 넣는다. |
| `-manifest FILE` | 없음 | 저장에 성공한 문서의 메타데이터만 JSONL 색인에 기록한다. 성공한 문서가 없으면 이전 색인을 유지한다. |
| `-taxonomy FILE` | 없음 | 외부 분류 규칙 JSON 파일 경로를 지정한다. |
| `-jobs N` | `-j` | 최대 동시 워커 수를 지정한다. 기본값 `0`은 유휴 CPU 기준 자동 계산(`autoWorkers`)이다. |
| `-to FILE` | `-t` | 단일 입력 문서를 대상 파일 확장자 포맷(`.hwpx`, `.docx`, `.pdf` 등)으로 양방향 변환한다. |
| `-log FILE` | 없음 | 파일별 변환 결과와 최종 요약 레코드를 JSONL로 기록한다. |
| `-v` | 없음 | 파일별 변환 진행 상태와 최종 요약을 사람이 읽는 한 줄 형식으로 stderr에 출력한다. |
| `-ocr-url URL` | 없음 | 첨부 이미지나 스캔 PDF OCR(광학 문자 인식)용 Vision 엔드포인트 URL을 지정한다. |
| `-ocr-model NAME` | 없음 | Vision OCR 모델 이름을 지정한다. `-ocr-key-env`, `-ocr-cache`와 함께 쓴다. |
| `-ocr-max-dim N` | 2800 | OCR에 보낼 이미지의 긴 변을 N픽셀로 제한한다. `0`은 원본 크기다. 크게 보낼수록 작은 글자를 잘 읽지만 느리다. |
| `-llm-url URL` | 없음 | `-rewrite`용 OpenAI 호환 API 주소를 지정한다. (`llmgw`, vLLM, Ollama `/v1` 지원) |
| `-llm-model NAME` | 없음 | `-rewrite`에 쓸 모델이나 라우트 이름을 지정한다. 기본 키 환경변수는 `OPENCODE_LLMGW_KEY`다. |
| `-rewrite PROFILE` | 없음 | `-t`와 함께 쓰며, LLM이 원문을 재구성한 마크다운을 대상 포맷으로 쓴다. (`report`, `report-plain`, `tidy`) |
| `-rewrite-prompt FILE` | 없음 | 내장 프로파일 대신 사용자 지시문 파일로 `-rewrite`를 실행한다. |
| `-llm-md FILE` | 없음 | `-rewrite` 실행 시 LLM이 반환한 마크다운 원문을 검토용으로 별도 저장한다. |
| `-template FILE` | 없음 | `-t`에서 HWPX 표지·머리말 양식을 지정한다. `-template-fill`을 더하면 `{{slot}}`을 LLM JSON으로 채운다. |

### 3.3 양식 편집·문서 조판·구조 검사

`nk edit -map edits.json -o filled.hwpx source.hwpx`를 실행한다. JSON은 `replace`, `fields`, `label_cells`, `checkboxes`, `table_rows`, `images`를 받는다. 출력 파일을 입력과 다르게 지정하며 요청한 항목을 모두 찾았을 때 저장한다.

공문(`official`)·요약보고(`summary`)·계획보고(`plan`)·보도자료(`press`)·회의록(`minutes`)을 만들 때는 `nk compose -spec plan.json -o result.hwpx [-preview ./preview]`를 실행한다. 입력 스펙 예제는 `cmd/nk/testdata/compose/`에 있다.

오프라인 SVG·PDF 미리보기와 레이아웃 린트는 `nk preview -o ./preview [-pdf result.pdf] [-json] result.hwpx`를 실행한다.

Go에서는 `narak.ReplaceText` 또는 `narak.ApplyFormEdits`로 양식을 편집한다. 조판 생성은 `narak.Compose`·`narak.WriteComposed`, 미리보기는 `narak.AnalyzeLayout`·`narak.RenderPreview`·`narak.WritePreview`를 쓴다. `narak.InspectHWP`, `narak.ValidateHWP`, `nk validate [-json] [-strict]`은 구조 검사·레이아웃 린트와 페이지·한컴 검토 상태(`not_verified`)를 구분해 반환한다. `nk check`는 추출 글자 수와 표 수를 확인할 때 쓴다.

### 3.4 종료 코드

| 종료 코드 | 의미 |
| :--- | :--- |
| `0` | 요청한 모든 작업이 성공했다. `warn` 상태 파일이 있어도 변환 자체는 성공이므로 `0`을 반환한다. |
| `1` | 단일 파일 변환 실패, 다중 파일 중 1건 이상 실패, `-strict` 검증 오류, 잘못된 플래그 값 등 실행 오류가 발생했다. |
| `2` | 인자 없이 `nk`를 실행해 사용법을 출력하고 종료했다. |

### 3.5 JSONL 로그 스키마 (`-log`) 및 `warn` 해석법

`-log <path>`는 변환한 파일마다 `kind: "file"` 레코드 한 줄을 쓰고, 실행 끝에 `kind: "summary"` 레코드 한 줄을 쓴다. `-v`는 같은 내용을 stderr에 한 줄씩 출력한다.

```json
{"kind":"file","ts":"2026-12-22 09:10:01.120","path":"docs/a.hwp","rel":"a.hwp","format":"hwp","status":"ok","elapsed_ms":85,"out":"out/a.hwp.md","out_bytes":4120}
{"kind":"file","ts":"2026-12-22 09:10:01.145","path":"docs/fake.hwp","rel":"fake.hwp","format":"text","status":"warn","warnings":["detect: content is text, extension .hwp"],"elapsed_ms":2,"out":"out/fake.hwp.md","out_bytes":320}
{"kind":"summary","ts":"2026-12-22 09:10:01.150","total":2,"ok":1,"warn":1,"fail":0,"elapsed_ms":115}
```

| 필드 | 대상 | 설명 |
| :--- | :--- | :--- |
| `kind` | 공통 | `"file"` 또는 `"summary"`다. |
| `ts` | 공통 | 로컬 시각 문자열(`YYYY-MM-DD HH:MM:SS.mmm`)이다. |
| `path`, `rel` | `file` | 원본 경로와 상대 경로다. 압축 파일 내부 문서는 `<압축파일>::<문서>` 형식으로 기록한다. |
| `format` | `file` | 확장자가 아니라 내용으로 감지한 실제 포맷 이름이다. |
| `status` | `file` | `"ok"`(정상), `"warn"`(일부 건너뜀), `"fail"`(변환 실패) 중 하나다. |
| `warnings` | `file` | `status`가 `"warn"`일 때만 포함한다. 패키지 접두어(`detect:`, `pdf:`, `hwp:`)와 건너뛴 사유를 담는다. |
| `error` | `file` | `status`가 `"fail"`일 때만 포함한다. |
| `elapsed_ms`, `out`, `out_bytes` | `file` | 소요 시간(밀리초), 출력 파일 경로, 출력 파일 크기(바이트)다. |
| `total`, `ok`, `warn`, `fail`, `elapsed_ms` | `summary` | 전체 파일 수, 상태별 건수, 총 소요 시간(밀리초)이다. |

에이전트는 `status: "warn"`을 실패로 간주하지 않는다. `warnings` 배열로 확장자 위장, PDF 이미지 누락, 지운 PDF 머리말·꼬리말·쪽번호, HWP `BinData` 오류를 확인한다. 필요하면 사용자에게 알리거나 후속 OCR을 실행한다.

---

## 4. Go 라이브러리 공개 API (`narak` 패키지)

외부 Go 모듈은 `go.mod`에 로컬 경로(`replace narak => ../narak-go`)를 두고 루트 패키지 `narak`을 임포트한다. `narakconvert` 패키지는 하위 호환용으로 유지한다.

### 4.1 공개 타입 및 함수 시그니처

`narak.go`와 `version.go`가 제공하는 공개 API 목록이다.

```go
// 재노출 IR 타입
type Document = docir.Document
type PageDef  = docir.PageDef
type Image    = docir.Image
type Section  = docir.Section
type Block    = docir.Block
type Paragraph = docir.Paragraph
type Table    = docir.Table
type Cell     = docir.Cell
type Codec    = docir.Codec

// 공개 함수
func ToMarkdown(path string) (string, error)
func Read(path string) (*Document, error)
func Write(dst string, doc *Document) error
func Convert(src, dst string) error
func WriteMarkdown(dst, md string) error
func WriteMarkdownWithTemplate(dst, tplPath, md string, vars map[string]string) error
func Compose(spec ComposeSpec) (*Document, error)
func WriteComposed(dst string, spec ComposeSpec) error
func ApplyFormEdits(input []byte, plan FormEditPlan) ([]byte, FormEditSummary, error)
func InspectHWP(input []byte) (ValidationReport, error)
func AnalyzeLayout(doc *Document) LayoutReport
func RenderPreview(doc *Document) ([]string, LayoutReport)
func WritePreview(outDir, srcPath string) ([]string, LayoutReport, error)
func CodecFor(pathOrExt string) (Codec, error)
func Version() string
```

| 함수 | 동작 |
| :--- | :--- |
| `ToMarkdown(path)` | 지원 문서를 마크다운 문자열로 변환한다. 빈 출력은 에러로 반환한다. |
| `Read(path)` | 문서를 공통 IR(`*Document`)로 읽는다. 내용 감지로 실제 포맷을 고르며 DRM·암호화 문서는 거부한다. |
| `Write(dst, doc)` | `*Document`를 `dst` 확장자의 양방향 포맷으로 인코딩해 저장한다. |
| `Convert(src, dst)` | `src`를 읽어 `dst` 포맷으로 변환한다. `.hwp`에서 `.hwpx`로 갈 때는 전용 직접 변환(`hwpx.ConvertFromHWP`)을 사용한다. |
| `WriteMarkdown(dst, md)` | 마크다운 문자열을 IR로 파싱해 `dst` 확장자 포맷으로 쓴다. |
| `WriteMarkdownWithTemplate(dst, tplPath, md, vars)` | 마크다운을 HWPX 템플릿(`tplPath`)에 병합하고 `vars` 슬롯을 치환해 `.hwpx`로 저장한다. |
| `CodecFor(pathOrExt)` | 파일 경로 또는 확장자(`.hwpx`, `.hwp`, `.docx`, `.pdf` 등)에 맞는 양방향 `Codec`을 반환한다. |
| `Version()` | 내장된 `CHANGELOG.md`의 첫 번째 릴리스 버전 문자열을 반환한다. |

### 4.2 사용 예시

```go
package main

import (
	"fmt"
	"log"

	"narak"
)

func main() {
	fmt.Println("narak version:", narak.Version())

	// 1. 임의 지원 문서를 마크다운 문자열로 읽기
	md, err := narak.ToMarkdown("sample.hwp")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(md)

	// 2. 마크다운을 HWPX 문서로 생성
	if err := narak.WriteMarkdown("out.hwpx", "# 검토 결과\n\n이상 없음.\n"); err != nil {
		log.Fatal(err)
	}

	// 3. 양방향 포맷 간 변환 (HWPX -> DOCX)
	if err := narak.Convert("out.hwpx", "out.docx"); err != nil {
		log.Fatal(err)
	}

	// 4. 템플릿 병합으로 HWPX 생성
	vars := map[string]string{"PROJECT_NAME": "자료실 구축"}
	if err := narak.WriteMarkdownWithTemplate("report.hwpx", "cover.hwpx", md, vars); err != nil {
		log.Fatal(err)
	}
}
```

---

## 5. MCP 서버 (`cmd/mcp-convert`, `cmd/mcp-filedel`)

`narak-go`는 stdio(표준 입출력) JSON-RPC 방식의 MCP 서버 두 개를 제공한다. 프로토콜 버전은 `2025-06-18`이다. 두 서버 모두 `-root` 플래그로 지정한 허용 디렉터리 밖의 경로 접근을 거부한다.

### 5.1 빌드 및 실행

```bash
# 빌드
CGO_ENABLED=0 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go build -o mcp-convert ./cmd/mcp-convert
CGO_ENABLED=0 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go build -o mcp-filedel ./cmd/mcp-filedel

# 실행 (-root 생략 시 현재 작업 디렉터리)
./mcp-convert -root /path/to/docs
./mcp-filedel -root /path/to/workspace
```

`mcp-convert`의 `out_dir`도 `-root` 안이어야 하고 상대 경로는 루트 기준이다. 루트 밖을 가리키는 심볼릭 링크는 거부한다. Fasoo DRM 해제 도구는 도구 인자로 받지 않고 서버를 실행할 때 `-unlock-tool <경로>`로 지정한다.

`mcp-convert`는 stdout을 JSON-RPC 통신 전용으로 쓴다. 도구 호출마다 stderr에 JSON 한 줄을 남긴다. 로그에는 `ts`, `tool`, `path`, `result`, `elapsed_ms`만 기록하며 문서 본문은 남기지 않는다.

`mcp-filedel`은 `-root` 폴더 자체를 지우지 않는다. 루트 밖으로 이어지는 심볼릭 링크 안의 파일은 거부하고, 링크를 지우면 링크만 없어진다. 루트 안의 폴더를 가리키더라도 절대 경로로 만든 링크는 따라가지 않는다.

### 5.2 제공 도구 명세

| 서버 | 도구 이름 | 파라미터 | 반환 형식 (JSON) |
| :--- | :--- | :--- | :--- |
| `mcp-convert` | `convert_pdf` | `path`(필수, `.pdf`), `out_dir`(선택) | `{"source": "...", "format": "markdown", "markdown": "...", "output": "..."}` (`output`은 `out_dir` 지정 시) |
| `mcp-convert` | `convert_office` | `path`(필수, `.xlsx`/`.xlsm`/`.xls`), `out_dir`(선택) | `{"source": "...", "format": "markdown", "markdown": "...", "output": "..."}` (`output`은 `out_dir` 지정 시) |
| `mcp-filedel` | `file_delete` | `path`(필수), `recursive`(선택, boolean, 디렉터리 삭제 시 `true` 필요) | `{"deleted": "...", "directory": false}` |
| `mcp-filedel` | `file_exists` | `path`(필수) | `{"path": "...", "exists": true}` |

### 5.3 에이전트 MCP 설정 예시

Claude Desktop이나 MCP 지원 클라이언트 설정 파일에 아래처럼 등록한다.

```json
{
  "mcpServers": {
    "narak-convert": {
      "command": "/path/to/mcp-convert",
      "args": ["-root", "/path/to/docs"]
    },
    "narak-filedel": {
      "command": "/path/to/mcp-filedel",
      "args": ["-root", "/path/to/workdir"]
    }
  }
}
```

---

## 6. 지원 포맷 매트릭스

기준일은 `2026-12-22`다. 아래 표는 실제 코드(`narak.go`, `internal/markdown/markdown.go`, 각 포맷 패키지)를 기준으로 정리한 지원 범위다.

### 6.1 양방향 포맷 (10종)

`narak.Read`와 `narak.Write`, `narak.Convert`에서 읽기·쓰기를 모두 지원한다. 모든 `Codec`은 `docir.VerifyRoundTrip` 테스트로 결정적 출력과 멱등성을 검증한다.

| 포맷 | 확장자 | 구현 패키지 | 주요 추출·변환 기능 |
| :--- | :--- | :--- | :--- |
| HWP 5.0 | `.hwp`, `.hwt` | `internal/hwp` | 본문, 문단 번호·글머리표, 양식 개체, 수식, 병합 표, 중첩 표, 다단, 머리말·꼬리말, 각주·미주, 글상자, 인라인 이미지, 배포용(`ViewText`) 복호화. `.hwpx` 직접 변환 지원. Markdown 출력에서는 머리말·꼬리말과 숨은 설명을 뺀다 |
| HWPX | `.hwpx`, `.hwtx` | `internal/hwpx` | 본문, 문단 번호·글머리표, 병합·중첩 표, 머리말·꼬리말, 각주·미주, 글상자, 수식, 양식 개체, 이미지, 템플릿 병합. Markdown 출력에서는 머리말·꼬리말과 숨은 설명을 뺀다 |
| HWPML | `.hml`, `.hwpml` | `internal/hwpml` | 본문 문단, 병합 표, 머리말·꼬리말, 각주·미주, 이미지 대체 텍스트 |
| DOCX | `.docx` (`.docm` 읽기 포함) | `internal/docx` | 제목, 문단, 하이퍼링크, 목록, 병합 표, 머리말·꼬리말, 각주·미주, 주석(코멘트), 글상자, 첨부 이미지 |
| XLSX | `.xlsx`, `.xlsm` | `internal/xlsx` | 시트별 다중 영역 병합 표 분리, 셀 수식 값·불리언, 하이퍼링크, 셀 메모, 차트 표 추출, 첨부 이미지 |
| PPTX | `.pptx`, `.pptm` | `internal/pptx` | 슬라이드 본문, 병합 표, 차트 데이터, SmartArt 텍스트, 발표자 노트, 첨부 이미지 |
| PDF | `.pdf` | `internal/pdf` | 읽기: PDF 1.5+ `/ObjStm`, Predictor 12, CMap 캐시, 혼재 이미지, 목차(북마크), 2단 배치. 쓰기: 한글 CID 글꼴, 표·이미지 배치, `/NarakIR` 왕복 보존 |
| ODT | `.odt` | `internal/odf` | 제목, 문단, 목록, 병합·반복 셀 표, 주석, 첨부 이미지 |
| RTF | `.rtf` | `internal/rtf` | CP949/유니코드 한글 디코딩, 문단, 표, 각주 |
| Markdown | `.md`, `.markdown` | `internal/docir` | 제목(`#`~`######`), 목록(4단계), 인용(`>`), 코드 블록, GFM 표 파싱 및 렌더링 |

### 6.2 읽기 전용 포맷 (8종)

마크다운 변환(`nk convert`, `narak.ToMarkdown`)과 일부 IR 읽기(`narak.Read`: HWP 3.0, HTML, EML)를 지원한다.

| 포맷 | 확장자 | 구현 패키지 | 주요 추출 기능 |
| :--- | :--- | :--- | :--- |
| HWP 3.0 | `.hwp` (3.0 시그니처) | `internal/hwp3` | 3.0 바이너리 문단, 개요 번호, 병합 표, 머리말·꼬리말 추출 (`narak.Read` 지원) |
| DOC | `.doc` | `internal/doc` | CFB(Compound File Binary) 컨테이너 내 FIB(File Information Block)와 Piece Table 기반 본문·표 추출 |
| XLS | `.xls` | `internal/xls` | BIFF 바이너리 시트, CP949 한글 인코딩, 병합 표, 셀 메모, 하이퍼링크, 차트 |
| PPT | `.ppt` | `internal/ppt` | 바이너리 슬라이드 본문 텍스트, 발표자 노트 추출 |
| ODS | `.ods` | `internal/odf` | 시트, 반복 행·열과 병합 셀 표, 주석 추출 |
| ODP | `.odp` | `internal/odp` | 슬라이드 제목·목록·표, 발표자 노트, 첨부 이미지 추출 |
| HTML | `.html`, `.htm` | `internal/html` | 구조화 제목, 문단, 목록, 인용, 코드, 병합 표, `data:` 이미지. `class="slide"`/`deck-slide` 덱은 장마다 구역 분리 (`narak.Read` 지원) |
| 이메일 | `.eml` | `internal/eml` | 순수 Go RFC 5322/MIME 파서. 헤더(RFC 2047/2231), Base64/QP, multipart, HTML 본문, 첨부/인라인 이미지, 중첩 `message/rfc822` (`narak.Read` 지원) |
| 평문·CSV | `.txt`, `.csv`, `.sh`, `.xml` | `internal/markdown` | 인코딩 감지(`internal/textenc`) 기반 텍스트·CSV 렌더링 |

### 6.3 압축 포맷 (5종) 및 DRM·암호화 정책

| 구분 | 포맷 / 대상 | 처리 방식 |
| :--- | :--- | :--- |
| 순수 Go 압축 해제 | `.zip`(CP949 파일명 포함), `.tar`, `.tar.gz`, `.gz` | `cmd/internal/archive`가 `-r` 옵션 실행 시 외부 도구 없이 해제해 내부 지원 문서를 변환한다. |
| 순수 Go 압축 해제 | `.7z` | Copy, LZMA, LZMA2, Deflate, BZip2 단일 코덱과 솔리드 압축을 지원한다. 암호화, 복합 필터는 오류로 반환한다. |
| DRM·암호화 거부 | Fasoo DRM, DRMONE, OOXML 암호화, 암호 설정 문서 | 핵심 엔진과 `nk`는 변환하지 않고 `*detect.Error`로 거부한다. 예외는 배포용 HWP(`ViewText` 복호화)와 `mcp-convert`를 `-unlock-tool`로 실행했을 때다. |

---

## 7. 코드 수정·기여 에이전트 체크리스트

코드를 수정하거나 새 기능을 추가하는 AI 에이전트는 아래 체크리스트를 순서대로 실행한다.

### 7.1 커밋 전 필수 검증 명령

```bash
# 1. 온라인에서 기준 브랜치를 갱신할 때만 실행한다.
# git fetch origin main

# 2. PAE 단일 검증 게이트 실행 (gofmt -> vet -> build -> test+coverage -> rulecheck -> mutation)
# 로컬 기본값은 origin/main이며 없으면 로컬 main을 사용한다.
./scripts/buildcheck.sh

# 3. AGENTS.md 와 AGENTS.yaml 동기화 검증 (구성요소·경로·명령 변경 시)
bun run ./scripts/bun/check-agents-yaml.ts
```

빠른 반복 개발 중에는 `go run ./scripts/go/buildcheck -skip-test -skip-mutation`을 쓸 수 있다. 커밋 전에는 반드시 전체 게이트를 통과해야 한다.

### 7.2 Rust 포팅 규칙 (R1~R9)과 영역별 import 제한

`scripts/go/rulecheck`가 AST(추상 구문 트리) 수준에서 아래 규칙을 자동 판정한다.

| 규칙 | 검사 내용 | 적용 대상 |
| :--- | :--- | :--- |
| `R1` | `go.mod`에 외부 `require`가 없다. | 저장소 전체 |
| `R2` | `import "C"`(CGO)를 쓰지 않는다. | 저장소 전체 |
| `R3` | 영역별 허용 표준 라이브러리 목록 밖 패키지를 임포트하지 않는다. | `core`, `adapter` |
| `R4` | `init()` 함수를 선언하지 않는다. | 전체 비테스트 파일 |
| `R5` | `any`·`interface{}`와 일반 type switch를 쓰지 않는다. (`xml.*` 토큰, 제네릭 `[T any]`, adapter JSON-RPC 제외) | `core` |
| `R6` | `panic`을 호출하지 않는다. 불변식 위반도 에러로 반환한다. | `core`, `adapter` |
| `R8` | `err.Error()` 문자열 비교(`==`, `strings.Contains`)로 에러를 판별하지 않는다. `errors.Is`/`errors.As`를 쓴다. | `core`, `adapter` |
| `R9` | 반환값이 모두 `nil`인 `return nil, nil`을 쓰지 않는다. | `core`, `adapter` |

영역별 표준 라이브러리 허용 범위는 아래와 같다.

| 영역 | 패키지 위치 | 허용 범위 (비테스트 파일) |
| :--- | :--- | :--- |
| `core` | 루트 `narak`, `narakconvert`, `internal/` 포맷·IR·감지·분류 패키지 | 기본 std 22종(`bufio`, `bytes`, `embed`, `encoding/binary`, `encoding/hex`, `errors`, `fmt`, `io`, `io/fs`, `iter`, `math`, `os`, `path`, `path/filepath`, `sort`, `strconv`, `strings`, `sync`, `time`, `unicode`, `unicode/utf16`, `unicode/utf8`)과 컨테이너 7종(`archive/zip`, `compress/flate`, `compress/zlib`, `encoding/xml`, `image`, `image/color`, `image/png`) |
| `adapter` | `internal/convertmcp`, `internal/filedel`, `internal/gitea` | `core` 허용분 + `encoding/json`, `net/http`, `net/url`, `os/exec` |
| `tool` | `cmd/`, `scripts/` | Go 표준 라이브러리 전부 |

`scripts/go/rulecheck/baseline.list`는 동결 상태다. 새 위반(`NEW`)이나 허용 개수 증가(`GROWN`)는 실패한다. 기존 위반을 고쳤는데 목록을 줄이지 않은 경우(`STALE`)도 실패하므로 실제 값에 맞춰 낮춘다. 게이트 파일(`scripts/go/rulecheck/**`, `scripts/go/buildcheck/**`, `AGENTS.md`, `.gitlab-ci.yml`)은 이슈가 명시적으로 요구할 때만 수정한다.

### 7.3 민감정보 검사 프라이버시 훅

새 클론에서 작업할 때는 로컬 Git 훅을 설치한다.

```bash
./scripts/install-privacy-hooks.sh
```

`pre-commit`과 `pre-push` 훅은 `scripts/bun/privacy-hook.ts`로 추가된 줄의 개인정보, 회사 식별자, 인증정보를 검사한다. 바이너리 파일은 사람 리뷰 후 `scripts/privacy-binary-allow.list`에 SHA-256 해시를 등록한 항목만 통과한다. `--no-verify`로 훅을 우회하지 않는다.
