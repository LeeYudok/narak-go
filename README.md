# narak-go

> **이름의 유래 — 나락(벼):** 껍질 속 알곡 한 톨도 남기지 않고 거두어들이듯, 어떤 포맷의 문서라도 본문·표·메타데이터·이미지까지 **샅샅이 추출한다**는 뜻을 담았습니다.

외부 패키지 의존성 없이 **순수 Go 표준 라이브러리**만으로 구현된 오피스 문서 → Markdown 변환 엔진 및 통합 CLI(`nk`) 도구 모음입니다.

## 주요 특징

- **Zero External Dependencies**: `go.mod`에 외부 모듈 의존성이 없으며 CGO(`import "C"`)를 사용하지 않습니다.
- **폐쇄망(오프라인) 빌드 보장**: `GOPROXY=off GOSUMDB=off` 환경에서 빌드·테스트·검증 게이트가 모두 통과합니다.
- **내용 우선 포맷·DRM 감지 (`internal/detect`)**: 확장자가 바뀌어도 매직 바이트와 컨테이너 내부(CFB 스트림, ZIP 엔트리)를 먼저 검사해 실제 포맷과 DRM(Fasoo, DRMONE)을 판별합니다.
- **압축 해제·이미지 추출·Vision OCR**: `zip`, `tar`, `tar.gz`, `gz`, `7z`를 순수 Go로 풉니다. 7z는 Copy, LZMA, LZMA2, Deflate, BZip2를 지원하며 암호화와 복합 필터는 지원하지 않습니다. 문서 내 첨부 이미지 추출(순수 Go BMP→PNG 포함)과 `llmgw`/Ollama Vision OCR(SHA-256 디스크 캐시)을 지원합니다.
- **실패·경고 추적**: 여러 파일을 변환하면 실패를 모두 보고하고 exit 1 로 끝납니다. `-log`(JSONL)·`-v`(stderr)로 파일마다 결과를 남기고, 핵심 엔진이 건너뛴 작업은 `warn` 으로 드러납니다.
- **3뎁스·교집합 택소노미 & TF-IDF 태그**: 규칙 기반 3뎁스 분류(`category_path`, `secondary_paths`), 추출 요약(`summary`), 한국어 조사·불용어 필터링 기반 `tags`, `manifest.jsonl` 색인을 생성합니다.
- **PAE 단일 검증 게이트**: `go run ./scripts/go/buildcheck`로 `gofmt → vet → build → test → coverage → rulecheck → mutation(48/48)`을 한 번에 검증합니다.

## 지원 포맷

| 분류 | 포맷 | 구현 패키지 |
| --- | --- | --- |
| 한글 | `.hwp`(5.0, 배포용 문서 포함), HWP 3.0(읽기 전용), `.hwpx`, `.hml`/`.hwpml` | `internal/hwp`, `internal/hwp3`, `internal/hwpx`, `internal/hwpml` |
| 스프레드시트 | `.xlsx`, `.xlsm`, `.xls`, `.ods`, `.csv` | `internal/xlsx`, `internal/xls`, `internal/odf` |
| 워드 / 문서 | `.docx`, `.docm`, `.doc`, `.rtf`, `.odt` | `internal/docx`, `internal/doc`, `internal/rtf`, `internal/odf` |
| 프레젠테이션 | `.pptx`, `.pptm`, `.ppt`, `.odp` | `internal/pptx`, `internal/ppt`, `internal/odp` |
| PDF | 읽기: `.pdf` (1.5+ `/ObjStm`, Predictor 12, CMap 캐시). 쓰기: 쪽 배치(한글 CID 글꼴 HYGoThic-Medium·Helvetica·Courier, 제목·목록·표·PNG/JPEG, `PageDef` 쪽 크기), 원본 IR 을 `/NarakIR` 에 함께 담아 왕복 보존 | `internal/pdf` |
| 웹 문서 | `.html`/`.htm` 읽기 전용. 제목·문단·목록·인용·코드·표(병합)·data: 그림. `class="slide"`/`deck-slide` 덱은 장마다 구역 하나 | `internal/html` |
| 이메일 | `.eml` 읽기 전용(RFC 5322 / MIME). 헤더·RFC 2047/2231·Base64/QP·multipart·HTML 본문·첨부/인라인 이미지·중첩 `message/rfc822` | `internal/eml` |
| 압축 / 이미지 | `.zip` (CP949 포함), `.tar`, `.tar.gz`, `.gz`, `.7z`, BMP→PNG | `cmd/internal/archive`, `internal/imgconv` |
| 인코딩 / 감지 | 텍스트 인코딩 변환, 내용 우선 포맷·DRM 감지 | `internal/textenc`, `internal/detect` |

DRM(Fasoo, DRMONE)·암호가 걸린 문서는 변환하지 않고 에러로 거부합니다. 배포용 HWP 는 `ViewText` 를 복호화해 읽습니다.

## 디렉터리 구조

```text
narak-go/
├── go.mod                 # module narak (외부 의존성 없음)
├── version.go             # CHANGELOG.md 기반 버전 파서 (`nk --version`)
├── CHANGELOG.md           # 버전 변경 이력
├── narak.go               # 외부 공개 진입점 API
├── narakconvert/          # 하위 호환 변환 래퍼
├── cmd/
│   ├── nk/                # 통합 CLI (`nk convert|classify|detect|check|edit|compose|preview|validate|version`)
│   ├── internal/          # CLI 전용 공통 패키지 (archive, frontmatter, imgocr, ole, rewrite)
│   ├── convert-all/       # 일괄 변환 리포트 CLI
│   ├── rewritebench/      # `-rewrite` 프롬프트·모델 비교/채점 CLI
│   ├── classify/, classify-watch/
│   └── mcp-convert/, mcp-filedel/, ...  # MCP 서버 (stdio JSON-RPC) 및 보조 CLI
├── internal/              # [core / adapter] 순수 Go 엔진 (`markdown`, `docir`, `detect`, `html`, `hwp`, `hwpx`, `pdf`, `imgconv`, 포맷 파서)
└── scripts/
    ├── go/                # PAE 게이트(`buildcheck`, `rulecheck`, `pae`, `paecorpus`)와 도구(`build-nk`, `convert`, `classify`, `testconvert`, `scriptstest`)
    └── bun/               # 확장 PAE(`pae.ts`, `pae-performance.ts`), 버전 갱신(`bump-version.ts`), 민감정보 훅(`privacy-hook.ts`), 샘플 수집(`fetch-hwp-samples.ts`)
```

## 빌드 및 검증

### 로컬 검증

GitHub Actions는 쓰지 않습니다. 커밋하기 전에 로컬에서 `buildcheck`를 실행합니다.

Rocky Linux 9.8 기본 저장소의 Go는 `go.mod`가 요구하는 버전보다 낮을 수 있으므로, `go version`을 확인하고 필요하면 공식 배포본을 설치합니다.

오프라인 환경에서는 `./scripts/buildcheck.sh`를 실행합니다. 설치된 Go 1.27.4 이상을 찾아 아래 검사를 실행합니다. 로컬에서 `origin/main`이 없으면 로컬 `main`과 비교합니다.

```bash
# PAE 단일 게이트 (gofmt → vet → build → test → rulecheck → mutation)
go run ./scripts/go/buildcheck
```

### PAE 확장 검증

```bash
bun run ./scripts/bun/pae.ts
bun run ./scripts/bun/pae.ts --corpus /path/to/reviewed-documents
```

Go와 Bun 및 Go 경합 검사를 지원하는 C 컴파일러가 설치된 환경에서 실행합니다. 기존 PAE 게이트, 데이터 경합 검사,
손상·암호화 문서 거부 테스트, 일괄 변환 및 할당량 벤치마크를 오프라인으로 실행합니다.
각 단계의 결과를 표시하고 하나라도 실패하면 종료 코드 1을 반환합니다.
공개 Go API의 포맷 간 통합 테스트와 벤치마크는 `scripts/go/pae`에 있습니다.

실제 문서는 하위 폴더에 둘 수 있습니다. 예를 들어 `report.hwp` 옆에 사람이
확인한 기대 결과 `report.hwp.want.md`를 둡니다. Go 변환 API의 결과와 비교하며,
줄바꿈 형식과 마지막 줄바꿈 한 개의 차이는 무시합니다.
문서가 없거나 기대 결과가 누락되거나 다르면 실패합니다. `--corpus`를 생략하면
이 단계는 건너뜁니다. 벤치마크는 변환당 시간과 할당량을 출력합니다.

### 버전과 변경 이력

[`CHANGELOG.md`](CHANGELOG.md)의 첫 번호가 `nk --version`에 표시됩니다.
`Unreleased`에 변경 사항을 적은 뒤 다음 명령을 실행하면 새 버전 절로 이동합니다.

```bash
bun run ./scripts/bun/bump-version.ts patch  # major 또는 minor도 가능
go run ./cmd/nk --version
```

### Git 민감정보 검사

```bash
./scripts/install-privacy-hooks.sh
```

훅은 단계별로 검사합니다. `pre-commit`은 스테이징된 변경,
`pre-push`는 푸시할 커밋의 내용·메시지와 주석 태그 메시지를 검사합니다.
새 원격 참조에서는 로컬에 기록된 해당 원격의 추적 브랜치를 기준으로 범위를 잡습니다.
검사기는 Bun과 로컬 개인정보 검사기를 사용합니다. 필요하면
`NARAK_PRIVACY_SCANNER`로 검사기 경로를 지정할 수 있습니다.
회사 식별자 패턴은 저장소 밖의 패턴 파일이나
`NARAK_COMPANY_PATTERNS`가 가리키는 파일에서 읽습니다.
민감정보 후보나 미검사 항목이 있으면 작업을 중단하며, 매칭된 값은 출력하지 않습니다.
다른 클론에서도 설치 명령을 실행해야 합니다.

### 플랫폼별 `nk` 단일 바이너리 크로스 컴파일 (`CGO_ENABLED=0`)

```bash
# Windows (amd64)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 GOPROXY=off GOSUMDB=off go build -o nk.exe ./cmd/nk

# macOS Apple Silicon (arm64)
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 GOPROXY=off GOSUMDB=off go build -o nk-darwin-arm64 ./cmd/nk

# Linux x86_64 (amd64)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOPROXY=off GOSUMDB=off go build -o nk-linux-amd64 ./cmd/nk
```

## 사용 예시 (`nk`)

```bash
# 1) 단일 파일 변환
nk -o ./output sample.hwp

# 2) 재귀 변환 + 압축 해제 + 택소노미 프론트매터 + 이미지 추출 + manifest 색인
nk -r -m -i -manifest ./output/manifest.jsonl -o ./output ./docs

# 3) 다중 출력 포맷 (md | html | text | chunks | json) 및 블록 앵커
nk -F chunks -o ./rag sample.hwpx
nk -F json -o ./rag sample.hwpx     # 제목별 구역(sections)과 표(tables)를 나눈 JSON
nk --anchors -o ./output sample.hwpx

# 4) 첨부 이미지 Vision OCR (Ollama / llmgw + SHA-256 캐시)
nk -r -i -ocr-url http://localhost:11434/api/generate -ocr-model qwen3.6:35b-a3b -ocr-cache ./ocr-cache -o ./output ./docs

# 5) 내용 기반 포맷 감지 / 품질 진단 / 폴더 자동 분류
nk d *.xls
nk k *.pdf
nk f -o ./sorted ./unclassified

# 6) 변환 로그: 파일마다 JSONL 한 줄 + 마지막 요약 줄, -v 는 같은 내용을 stderr 에 한 줄씩
nk -r -log ./output/convert.jsonl -o ./output ./docs
nk -v -o ./output ./docs

# 7) 버전 확인
nk --version
```

PDF를 마크다운으로 변환할 때 그림도 저장하려면 `nk -i -o ./output sample.pdf`를 실행한다. 그림은 마크다운 옆에 PNG나 JPEG로 저장한다. 글 없이 그림만 있는 스캔 PDF는 `-i`나 OCR 설정이 없으면 빈 결과로 처리한다. 그림 파일 없이 전사문만 얻으려면 `-ocr-url`과 `-ocr-model`을 지정하고 `-i`를 뺀다.

여러 문서를 같은 폴더에 변환할 때 출력 이름이 겹치면 `nk`가 쓰기 전에 중단한다. 서로 다른 출력 폴더를 지정해 나눠 실행하면 된다. `-log`와 `-manifest`는 입력 문서와 다른 경로로 지정한다. 변환이 일부만 성공하면 저장을 마친 문서만 새 색인에 기록하고, 모두 실패하면 기존 색인을 유지한다.

`nk -r docs.zip`은 압축 파일 옆에 결과를 남긴다. 여러 입력을 함께 처리할 때는 압축 파일별로 `docs.zip.extracted/`처럼 폴더를 만든다. `-o`를 지정하면 그 아래에 저장한다.

`-log <path>` 는 변환한 파일마다 JSONL 한 줄을 쓰고, 실행 끝에 요약 줄을 쓴다.

- 파일 레코드: `kind`(`file`), `ts`(`YYYY-MM-DD HH:MM:SS.mmm`, 로컬 시각), `path`, `rel`, `format`(내용으로 감지한 형식), `status`(`ok`|`warn`|`fail`), `error`, `warnings`, `elapsed_ms`, `out`, `out_bytes`. `error`·`warnings` 는 값이 있을 때만 쓴다.
- `warn` 은 변환은 됐지만 건너뛴 부분이 있다는 뜻이다. 예: 확장자와 내용이 다른 파일(`detect: content is text, extension .hwp`), 풀지 못한 PDF 이미지, 읽지 못한 HWP BinData, 쪽마다 되풀이돼 지운 PDF 머리말·꼬리말·쪽번호(`pdf: removed page number footer on 12 pages, first: "- 1 -"`).
- 압축 파일(`-r`)은 안의 문서마다 레코드를 쓴다. `path`·`rel` 은 `<압축파일>::<문서>` 형식이다.
- 요약 레코드: `kind`(`summary`), `ts`, `total`, `ok`, `warn`, `fail`, `elapsed_ms`.
- 파일별 줄의 순서는 병렬 처리 순서를 따르고, 요약 줄은 항상 마지막이다.

`-v` 는 같은 레코드를 사람이 읽는 한 줄로 stderr 에 쓴다. `-log` 와 함께 쓸 수 있다.

```text
2026-12-06 14:03:11.204 ok   hwp   120ms a.hwp -> out/a.hwp.md
2026-12-06 14:03:11.230 warn text  1ms broken.hwp -> out/broken.hwp.md: detect: content is text, extension .hwp
2026-12-06 14:03:11.231 fail hwp3  0ms cut.hwp: convert in/cut.hwp: parse hwp3 in/cut.hwp: hwp3: corrupt: ...
2026-12-06 14:03:11.232 done total=3 ok=1 warn=1 fail=1 140ms
```

여러 파일 중 하나라도 실패하면 실패를 모두 stderr 에 쓰고 exit 1 로 끝난다. 실패하지 않은 파일의 출력은 그대로 남는다. 파일 하나만 변환하다 실패하면 그 에러 한 줄만 쓴다.

```text
nk: 2 of 3 files failed:
  - convert in/broken.hwp: parse hwp3 in/broken.hwp: hwp3: corrupt: ...
  - convert in/cut.hwp: parse hwp3 in/cut.hwp: hwp3: corrupt: ...
```

### HWP·HWPX 문구와 양식 편집하기

```bash
nk edit -map edits.json -o 결과.hwpx 양식.hwpx
nk validate [-json] [-strict] 결과.hwpx
```

```json
{
  "replace": {"기존 문구": "새 문구"},
  "fields": {"부서": "연구팀"},
  "label_cells": [{"label": "성명", "value": "홍길동", "direction": "right"}],
  "checkboxes": [{"label": "동의", "checked": true}],
  "table_rows": [{"table_index": 0, "append_rows": [["항목", "값"]]}],
  "images": [{"marker": "{{SEAL}}", "path": "seal.png", "width_mm": 18, "height_mm": 18}],
  "page_controls": {"header": "문서 머리말", "footer": "기관명", "page_num": true}
}
```

`replace`는 문단 안의 글을 찾아 바꾸고 `fields`는 `{{부서}}` 같은 자리표시자를 채운다. 추가로 `label_cells`(라벨 오른쪽·아래 셀 채우기), `checkboxes`(`□`/`■`, `☐`/`☑`, `○`/`●`, `[ ]`/`[x]` 등 토글 — 분리 run 포함), `table_rows`(중첩 표 포함 행 추가·안전 삭제), `images`(직인·이미지 삽입 — 분리 run 마커 포함), `page_controls`(머리말·꼬리말·쪽번호 추가·수정·제거)를 지원한다. 요청한 항목이 하나라도 없거나 세로 병합 셀을 가로지르는 행 삭제는 저장하지 않고 오류로 거부한다.

- 출력은 입력과 다른 파일로 지정한다. HWPX는 바뀐 구역의 XML(및 이미지 추가 시 `BinData/`·`content.hpf`)만 고치고 다른 엔트리의 압축 데이터를 보존한다. 바뀐 문단의 줄 배치 캐시와 이전 미리보기는 제거한다.
- HWP 5.x는 공통 IR 편집 후 새 HWP 바이너리를 쓴다.
- `nk validate [-json] [-strict]`는 HWP 읽기, HWPX 필수 엔트리·매니페스트 참조·XML 구조와 레이아웃 린트(미치환 `{{...}}`, 표 폭 초과, 셀 병합 겹침, 빈 구역·이미지)를 검사한다. `-strict`는 레이아웃 오류가 있으면 종료 코드 1로 실패한다. 페이지·한컴 검토 상태(`not_verified`)는 구조 검사와 분리해 표시한다.

### 공문·보고서·보도자료·회의록 만들기 (`nk compose`)

```bash
nk compose -spec plan.json -o 결과.hwpx [-preview ./preview]
nk preview -o ./preview [-pdf 결과.pdf] [-json] 결과.hwpx
```

`preset` 값으로 공문(`official`), 요약보고(`summary`), 계획보고(`plan`), 보도자료(`press`), 회의록(`minutes`) 5종 조판 계약을 고른다. JSON 스펙은 `title`, `org`, `author`, `date`, `page`, `official`, `press`, `minutes`, `cover`, `summary`, `sections`(`heading`, `page_break`, `blocks`: `paragraph`·`heading`·`list`·`quote`·`code`·`callout`·`table`·`image`·`page_break`)를 받으며 알 수 없는 필드는 거부한다.

- **공문(`official`)**: 기관명, 수신·경유·제목 표, 본문, 붙임·`끝.`·발신명의·시행/연락처/공개구분을 배치한다.
- **요약보고(`summary`)**: 상단 배너, 핵심 요약 콜아웃, 본문 섹션·표, 머리말과 쪽번호를 배치한다.
- **계획보고(`plan`)**: 전용 표지(머리말·꼬리말·쪽번호 숨김) 뒤에 새 쪽으로 본문을 시작하며, 병합 셀·열 비율·머리말·꼬리말·쪽번호를 지원한다.
- **보도자료(`press`)**: 상단 `보 도 자 료` 마스트헤드, 배포일·보도시점·담당·연락처, 제목·주요 내용·본문·붙임을 배치한다.
- **회의록(`minutes`)**: 회의록 배너, 일시·장소·참석자·작성자 정보 표, 안건·결정 표, 하단 결재/확인란을 배치한다.
- 샘플 입력은 `cmd/nk/testdata/compose/`(`official.json`, `summary.json`, `plan.json`, `press.json`, `minutes.json`)에 있다.
- Go API는 `narak.ApplyFormEdits`, `narak.Compose`, `narak.WriteComposed`, `narak.InspectHWP`, `narak.AnalyzeLayout`, `narak.RenderPreview`, `narak.WritePreview`를 쓴다.

### 마크다운으로 문서 만들기 (`-t`)

`nk convert -t out.hwpx in.md` 는 마크다운을 대상 확장자의 형식으로 쓴다. 마크다운에서 읽는 구조와 HWPX 에서 쓰는 스타일은 아래와 같다.

| 마크다운 | HWPX 스타일 | 모양 |
| :--- | :--- | :--- |
| `#`~`######` 제목 | `제목 1`~`제목 6` | 16·14·12·11pt 굵게, 위아래 간격, 다음 문단과 같은 쪽 |
| `- `·`* `·`+ `·`1. `·`1) ` 목록 | `목록` | 두 칸 들여쓸 때마다 한 단계(최대 4단계), 내어쓰기. 글머리표는 `-` 로 맞춘다 |
| `> ` 인용 | `인용` | 왼쪽 들여쓰기, 회색 글자 |
| ```` ``` ````·`~~~` 코드 블록 | `코드` | 굴림체 9.5pt, 회색 배경, 들여쓰기 유지(탭은 공백 4칸) |
| 표(GFM) | 표 | 실선 테두리 |

- 문서 첫 줄의 앞머리(`+++` TOML, `---` YAML)와 구분선(`---`, `***`)은 본문에 넣지 않는다.
- 줄마다 문단 하나다. HWP·HWPX 출력에서는 문단과 표 셀의 `***굵은 기울임***`, `**굵게**`, `*기울임*`, `++밑줄++`를 실제 글자 서식으로 저장하고, 코드 블록·인라인 코드·이스케이프 표기는 글자 그대로 둔다.
- LLM 재구성은 아래 `-rewrite` 를 본다.
- 위 스타일로 만든 HWPX 를 `nk convert -t out.md in.hwpx` 로 되돌리면 제목 수준·목록 깊이·인용·코드를 되살린다(`-o` 디렉터리 변환은 아직 본문으로 읽는다). 다른 프로그램이 만든 HWPX 의 스타일은 본문으로 읽는다.

### LLM 으로 재구성해서 만들기 (`-rewrite`)

블로그 글을 결재용 보고서로 바꾸는 것처럼 글의 구성 자체를 바꿀 때는 `-rewrite` 를 붙인다. 원본을 IR 로 읽어 마크다운으로 만든 뒤 LLM 에 보내고, LLM 이 돌려준 마크다운을 위 규칙대로 대상 형식에 쓴다. LLM 은 마크다운만 쓰고 HWPX 는 nk 가 쓴다.

```bash
# 개조식 보고서(개요 → 번호 붙은 장 → 향후 계획)로 재구성
nk convert -t out.hwpx -rewrite report -llm-url https://<llmgw>/v1 -llm-model <모델> -llm-md out.llm.md in.md

# 구성은 그대로, 문장만 다듬기
nk convert -t out.hwpx -rewrite tidy -llm-url http://localhost:11434/v1 -llm-model qwen3.6:35b-a3b in.docx

# 지시문을 직접 줄 때
nk convert -t out.hwpx -rewrite-prompt my-prompt.md -llm-url ... -llm-model ... in.md
```

| 플래그 | 뜻 |
| :--- | :--- |
| `-rewrite report\|report-plain\|tidy` | 내장 지시문. `report` 는 개조식(~함) 보고서, `report-plain` 은 문어체 단문·두괄식 보고서, `tidy` 는 문장만 다듬기 |
| `-rewrite-prompt FILE` | 내장 지시문 대신 쓸 지시문 파일 |
| `-llm-url` | OpenAI 호환 주소(`.../v1` 또는 `.../chat/completions`). llmgw·vLLM·SGLang·Ollama 모두 된다 |
| `-llm-model` | 모델 또는 라우트 이름 |
| `-llm-key-env` | API 키를 담은 환경변수 이름(기본 `OPENCODE_LLMGW_KEY`, 비어 있으면 키 없이 부른다) |
| `-llm-timeout` | 요청 시간 제한(기본 `5m`) |
| `-llm-md FILE` | LLM 이 돌려준 마크다운을 검토용으로 따로 저장 |
| `-template T.hwpx -template-fill` | 양식의 `{{slot}}` 값을 채우고 본문을 붙여 HWPX 하나를 만든다. `-llm-md`에는 본문만 저장한다 |

- `-t` 와 함께만 쓴다. 응답이 비었거나 요청이 실패하면 출력 파일을 쓰지 않고 실패한다.
- temperature 0 으로 요청한다. 같은 입력에 같은 답이 나오는지는 모델에 달렸다.
- 원문의 숫자와 인라인 코드가 결과에 없으면 stderr 에 `nk: rewrite: N source facts not found ...` 경고를 쓴다. 이 검사는 숫자·코드만 본다. 문장이 통째로 빠진 것은 못 잡으므로 `-llm-md` 결과를 사람이 확인한다.
- 문서 전체를 한 번에 보낸다. 모델의 컨텍스트 길이를 넘는 긴 문서는 나눠서 넣는다.
- 텍스트가 없는 스캔 PDF는 `-ocr-model`을 지정하면 쪽 이미지를 OCR한 뒤 전사문을 원문으로 사용한다. `-ocr-url`을 생략하면 `-llm-url`과 `-llm-key-env` 설정을 사용한다.

지시문과 모델을 고를 때는 `cmd/rewritebench` 로 같은 원문을 여러 조합으로 돌려 비교한다. `run` 은 조합마다 마크다운·HWPX 와 소요 시간·누락 사실 수를 남기고, `score` 는 결과를 레이아웃·품질·보기 편함 세 축(각 100점)으로 채점해 순위 표를 낸다. `-checker` 에 dok3-writer-kr 의 `check-writing` 을 주면 문장 규칙 오류 수도 품질 점수에 넣는다.

```bash
go run ./cmd/rewritebench run -src in.md -out bench -url https://<llmgw>/v1 -prompt v2=report -prompt v3=report-plain -models m1,m2
go run ./cmd/rewritebench score -src in.md -checker ./check-writing bench/*.md
```

### 일괄 변환 스크립트 (`scripts/go/convert`)

`samples-docs` 의 지원 포맷 파일을 `output-md` 로 변환한다. nk 를 임시 디렉터리에 빌드해 실행하고, 만들어진 `.md` 수와 nk 가 보고한 실패 목록을 요약한다. 실패가 있으면 exit 1 로 끝난다.

```bash
go run ./scripts/go/convert [-root samples-docs] [-out output-md] [-keep-exe]
```

### MCP 변환 서버 (`cmd/mcp-convert`)

stdio JSON-RPC MCP 서버다. 도구는 `convert_pdf`(PDF)와 `convert_office`(`.xlsx`/`.xlsm`/`.xls`) 두 개이며, `-root`(기본: 현재 디렉터리) 밖의 파일은 거부한다. `out_dir`도 `-root` 안이어야 하며 상대 경로는 루트 기준이다. Fasoo DRM 문서를 풀려면 서버를 `-unlock-tool <해제 도구 경로>`로 실행한다.

```bash
go build -o mcp-convert ./cmd/mcp-convert
./mcp-convert -root ./docs
```

stdout 은 JSON-RPC 전용이다. 도구 호출마다 stderr 에 JSON 한 줄을 쓴다. `path` 인자만 남기고 다른 인자 값과 문서 본문은 남기지 않는다.

```text
{"ts":"2026-12-06 14:03:11.204","tool":"convert_pdf","path":"a.pdf","result":"ok","elapsed_ms":42}
```

### Go 라이브러리로 사용 (`import "narak"`)

```go
// 호출 측 go.mod
replace narak => ../narak-go
```

```go
package main

import (
	"fmt"
	"log"

	"narak"
)

func main() {
	md, err := narak.ToMarkdown("sample.hwp")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(md)

	if err := narak.WriteMarkdown("out.hwpx", "# 제목\n\n본문입니다.\n"); err != nil {
		log.Fatal(err)
	}

	if err := narak.Convert("out.hwpx", "out.docx"); err != nil {
		log.Fatal(err)
	}
}
```

## 라이선스

프로젝트 코드는 [MIT License](LICENSE)를 따릅니다. 옛한글 변환표(`internal/docir/hanyang_pua.txt`)는 KTUG HanyangPuaTableProject 가 퍼블릭 도메인으로 공개한 자료입니다. PDF 한글 CID 변환표(`internal/pdf/adobe_korea1.txt`)는 Adobe가 BSD 3-Clause로 공개한 CMap 자료로 만들었고, 고지는 파일 머리에 있습니다. OLE 코드와 외부 테스트 자료의 출처와 고지는 각 디렉터리의 파일을 참고하세요.
