# HWP 계열 변환 기준 문서

이 디렉터리는 개발과 오프라인 회귀 검증에 사용합니다.
`go test ./scripts/go/pae ./internal/hwp ./internal/hwp3`로 실행합니다.
기대 Markdown은 줄바꿈 형식과 마지막 빈 줄을 정규화해 비교합니다.
산출물에서 기준 파일을 다시 생성하는 갱신 모드는 없습니다.

| 검증 문서 | 출처와 검토 근거 | 확인 범위 |
| --- | --- | --- |
| `table-001.hwp` | [rhwp samples/table-001.hwp](https://github.com/edwardkim/rhwp/blob/bc38ff55a7e8acb65aebebe237dca0542480d381/samples/table-001.hwp). [독립 변환 결과](https://github.com/myeolinmalchi/hangulang/blob/main/tests/fixtures/golden/tables__table-001__hwp.lean.dclg.xml)의 행 순서와 병합 표기를 대조했습니다. | HWP 5.0, 표 셀 순서, 3열을 차지하는 5월 병합 셀, HWP 코덱 라운드트립 |
| `test-image.hwpx` | [rhwp samples/test-image.hwpx](https://github.com/edwardkim/rhwp/blob/bc38ff55a7e8acb65aebebe237dca0542480d381/samples/test-image.hwpx). ZIP의 섹션 XML, Preview 텍스트, 참조된 BMP 바이트를 대조했습니다. | 본문 문단 순서, 이미지 참조 5개와 BMP 바이트, `nk -i` 이미지 링크·파일, HWPX 코덱 라운드트립 |
| `hwp3-empty-cell.hwp` | 기존 `internal/hwp3/testdata/` 원본과 그 디렉터리의 IR 덤프·출처 표기를 재사용합니다. | HWP 3.0 읽기, 본문·표 순서, 빈 셀 다음의 열 배치 |
| 합성 ViewText | `internal/hwp/view_text_corpus_test.go`에서 알려진 단문을 압축한 ViewText CFB를 생성합니다. 기대 파일은 `internal/hwp/testdata/view-text.want.md`에 있습니다. | 배포용 HWP 읽기 및 Markdown 렌더, 복호화해 얻은 IR의 HWP 코덱 라운드트립 |
| 합성 보호 입력 | `TestPAE_HWPFamily_CorpusProtectedInputs_Spec`이 포맷별 보호 플래그 또는 DRM 표식만 있는 입력을 생성합니다. | HWP 5.0·3.0 암호화 플래그, HWPX 암호화 ZIP 엔트리, Fasoo·DRMONE 거부 오류와 산출물 미생성 |

rhwp 원본 두 파일은 수정 없이 포함하며 [원본 MIT 고지](LICENSE-rhwp.txt)를 따릅니다.

| 파일 | SHA-256 |
| --- | --- |
| `table-001.hwp` | `7238f63629ca1c9af1419324a2ad10c031634c5b182398742eaf67179d6b5223` |
| `test-image.hwpx` | `4405f89db156da688d1a10ae0c0829f0159ad24ad4ad5e083902577a8304338a` |

독립 배포용 HWP 확인에는 [pyhwp ViewText 샘플](https://github.com/mete0r/pyhwp/blob/83239f0d3bdf438b2c9f7dcff455a6e841154a39/tests/hwp5_tests/fixtures/viewtext.hwp)을 임시 디렉터리에서 사용했습니다. SHA-256은
`c428c034255d8226791983620c9059d3f92bf98a205b97c3ef204cdf89c8cb2c`입니다.
`nk`가 추출한 본문을 [pyhwp의 독립 XHTML 기준](https://github.com/mete0r/pyhwp/blob/83239f0d3bdf438b2c9f7dcff455a6e841154a39/tests/hwp5_tests/fixtures/viewtext.html.d/index.formatted.xhtml)과 대조했습니다.
외부 ViewText 샘플은 저장소에 포함하지 않으며 기본 테스트는 합성 fixture로 오프라인에서 실행합니다.

## HWP → HWPX 직접 변환

`go test ./scripts/go/pae -run TestPAE_HWPToHWPX_CorpusStructure_Spec`로 확인한다.
`table-001.hwp`는 HWPX로 변환한 뒤 표 크기, 셀 순서, 병합 범위와 셀 텍스트를 원본과 비교한다.
그림 사례는 기존 `test-image.hwpx`로 HWP 입력을 임시 생성하고, 변환한 HWPX의 그림 참조 수와 실제 BMP 바이트를 대조한다.

한컴 실기와 자동 구조 검사의 결과는 따로 기록한다. 실기 기록에는 한컴 버전,
운영체제, 입력·출력 SHA-256, 쪽수, 주요 표·개체 위치, 복구 경고 여부를 적는다.
배치 차이를 허용할 때는 샘플과 이유를 적고 관련 이슈를 연결한다.

### 한컴 대조 기록

macOS 27.2.1의 한컴오피스 한글 12.30.0에서 표준근로계약서 원본과 변환본을 열었다.
두 문서 모두 복구 경고 없이 2쪽으로 열렸다. 본문 시작 위치와 표 안의 `contract` 한 줄을 확인했다.
일부 테두리와 `employment` 줄바꿈은 원본과 달라 #65와 #66에서 다룬다.
같은 변환본을 rhwp에서 렌더링한 결과는 3쪽이었다.
원본은 외부 샘플로 재배포하지 않는다. [샘플 출처](https://github.com/jkf87/hwpx-skill/blob/7bc32f0/tests/fixtures/labor_template.hwp)

| 파일 | SHA-256 |
| --- | --- |
| 원본 `labor_template.hwp` | `ab34ce13a47bcd912ae44bb6f411120be61117b63c8e517bb206bc8cb8c96411` |
| 변환본 | `36bec8347ee56c1035124bf9d8ce17e202eff6ca85d768546c61db604d641e7f` |

### 표 샘플 실기 대조

`dc8237a`의 `nk convert -t table-result.hwpx table-001.hwp`를 사용했다.
macOS 27.2.1의 한컴오피스 한글 12.30.0에서 원본과 변환본 모두 복구 경고 없이 1쪽으로 열렸다.
두 문서에서 표가 본문 상단에 놓였다. 월별 머리행, 첫 열의 이중 세로선, 셀 줄바꿈과
보라색 일정 막대 배치를 대조했다. 107% 화면에서 페이지를 기준으로
표 시작 위치와 열 경계가 같았다.
자동 검사로 표 크기, 병합 범위와 셀 텍스트를 확인했다.

| 파일 | SHA-256 |
| --- | --- |
| 원본 `table-001.hwp` | `7238f63629ca1c9af1419324a2ad10c031634c5b182398742eaf67179d6b5223` |
| 변환본 `table-result.hwpx` | `746f39ae7f7514e4b15291c6a753a783d9fb879f6a660e8cb81b503f2b32bab0` |

### 다단과 각주·글상자 실기 대조

macOS 27.2.1의 한컴오피스 한글 12.30.0에서 원본과 직접 변환본을 열었다.
두 사례 모두 복구 경고가 없었다.

| 사례 | 원본과 변환본의 쪽수 | 화면 대조 |
| --- | --- | --- |
| [wide_paper_table_two_columns.hwp](https://github.com/edwardkim/rhwp/blob/981ce66b4183b13c1a3b5907e04a8969c8c42034/samples/issue7282/wide_paper_table_two_columns.hwp) | 각 2쪽 | 1쪽 본문의 두 단, 단을 가로지르는 표 위치와 셀, 2쪽 본문 시작 위치 |
| [footnote-tbox-01.hwp](https://github.com/edwardkim/rhwp/blob/981ce66b4183b13c1a3b5907e04a8969c8c42034/samples/footnote-tbox-01.hwp) | 각 1쪽 | 본문 각주 표식 2개, 하단 각주 번호와 본문, 사각 글상자 위치와 줄바꿈 |

| 사례 | 원본 SHA-256 | 변환본 SHA-256 |
| --- | --- | --- |
| 다단 | `2400c5a5dd0e6d734d422cea83597c6216341584814e973fc477c37637bb8150` | `9cf5114f1b277b53119712950a3b58549b129e19c457d285d8c683302a1b5d67` |
| 각주·글상자 | `4fae695a6ff7c8e3f769d7502f7dcb1e6c38847d85c9411c8ad7e356f7ddd49a` | `94670932f45ed2ff8cd24d635340683a6d6cbad70f04fb3f85393fab2eb62a1b` |

외부 원본은 임시 디렉터리에서 사용했다. 오프라인 테스트는 합성 단 제어,
홀수·짝수 쪽 머리말과 꼬리말, 각주·미주 앵커와 번호, 사각 글상자 텍스트와 배치를 확인한다.
그림은 한컴에서 두 파일이 열렸고 자동 검사로 BMP 바이트와 참조를 대조했다.

### 여러 구역 상속과 그림 실기 대조

`2fed253`의 `nk convert -t`로 다중 구역 샘플(`issue5802`)과 그림 라운드트립 샘플(`test-image.hwpx` → HWP → HWPX)을 변환하고, macOS 27.2.1의 한컴오피스 한글 12.30.0에서 열었다.

- **여러 구역과 머리말·꼬리말 상속** ([샘플 출처](https://github.com/edwardkim/rhwp/tree/981ce66b4183b13c1a3b5907e04a8969c8c42034/samples/issue5802)):
  - 변환본의 구역 XML 2개(`section0.xml`, `section1.xml`)에서 1구역 홀수·짝수 쪽 머리말과 꼬리말이 보존됐고, 2구역에는 중복 머리말·꼬리말이 생성되지 않았다.
  - 한컴오피스 한글 12.30.0에서 변환본이 복구 경고 없이 `2쪽 · 2구역`으로 열렸다. 1쪽(1구역, 홀수 쪽)에 홀수 머리말(`1장. 미래성장형 농업전문인력 양성 시스템 구축`)과 본문(`Ⅰ. 서 론`), 2쪽(2구역, 짝수 쪽)에 1구역 짝수 머리말(`농업 직업교육체계 개편방안 연구`)이 상속돼 표시되는 것을 확인했다. (축약된 `rhwp` 원본 `.hwp` 픽스처 자체는 한컴에서 `파일이 손상되었습니다.` 경고가 떠 직접 열리지 않았다.)
- **그림 배치 (`test-image.hwpx` → HWP → HWPX)**:
  - 한컴오피스 한글 12.30.0에서 HWP→HWPX 변환본이 복구 경고 없이 `2쪽 · 1구역`으로 열렸고, 모든 그림이 실제 비트맵(`그림[3.00, 3.50]`, 좌측 정렬 약 5.5×5.5cm)과 본문 라벨(`자리차지`, `어울림`, `글앞으로`) 순서 그대로 표시됐다. 자동 검사(`TestPAE_HWPToHWPX_CorpusStructure_Spec`)로 그림 참조 5건과 BMP 바이트 일치를 함께 확인했다.

| 사례 | 파일 | SHA-256 |
| --- | --- | --- |
| 여러 구역 상속 | 원본 (`issue5802`) | `86552a79085d24cca1e44d6477fd6b4a2460a8fe48d69d0c81fc87245bcdf9f9` |
| 여러 구역 상속 | 변환본 (`2fed253`) | `420c06a4023ba7df201c2c12eaae14a80dcbeb6851804e9534dbb217671558d4` |
| 그림 배치 | 기준 `test-image.hwpx` | `4405f89db156da688d1a10ae0c0829f0159ad24ad4ad5e083902577a8304338a` |
| 그림 배치 | HWP→HWPX 변환본 (`2fed253`) | `c062810e3f1337fb946427a4c3ee04686e01dcbaa8fb62ce6bb574bb6a74abe6` |

## 문서 제작(공문·요약보고·계획보고·보도자료·회의록·개조식·업무보고·통지문) 구조 검사 및 한컴 확인 범위

`cmd/nk/testdata/compose/`의 8종 픽스처(`official.json`, `summary.json`, `plan.json`, `press.json`, `minutes.json`, `gaejosik.json`, `briefing.json`, `notice.json`)로 `nk compose`, `nk preview`, `narak.Compose`, `narak.WriteComposed`, `narak.WritePreview`, `narak.WritePreviewPNGs`를 검증한다.

- **오프라인 구조 검사·미리보기·라운드트립(통과)**:
  - 8종 모두 `docir.VerifyRoundTrip(hwpx.Codec{}, doc)` 통과
  - `.hwpx`·`.hwp` 산출물 생성 후 `narak.InspectHWP`, `nk validate -json -strict` 구조 검사(`structure.ok: true`) 통과
  - `nk preview -o <dir> -png -pdf <out.pdf> -json`으로 오프라인 SVG·PNG·HTML 갤러리·PDF 미리보기 생성 및 XML 검증 통과
  - 계획보고 HWPX에서 표지 `hp:pageHiding`, 본문 `pageBreak="1"`, `hp:pageNum`, `hp:header`, `hp:footer`, 병합 셀(`colSpan`, `rowSpan`), `<hh:bold/>` XML 확인
- **독립 렌더러(`rhwp v0.9.3`) 대조(통과)**: `nk compose`로 만든 8종 `.hwpx`가 오류 없이 열리고 렌더링됐으며, `nk preview` 추정 쪽수와 `rhwp` 쪽수가 8종 모두 일치했다.

| 프리셋 | `nk preview` 추정 쪽수 | `rhwp` 렌더링 쪽수 | SVG 크기 (바이트) |
| --- | ---: | ---: | --- |
| `official` (공문) | 1 | 1 | `176,725` |
| `summary` (요약보고) | 1 | 1 | `221,433` |
| `plan` (계획보고) | 3 | 3 | `57,278`, `107,398`, `108,911` |
| `press` (보도자료) | 1 | 1 | `186,079` |
| `minutes` (회의록) | 1 | 1 | `165,116` |
| `gaejosik` (개조식) | 1 | 1 | `127,142` |
| `briefing` (업무보고) | 1 | 1 | `116,867` |
| `notice` (통지문) | 1 | 1 | `114,137` |

- **한컴오피스 한글 실기 검토(미확인)**: 위 8종 산출물은 아직 실제 한컴오피스 한글에서 열어 쪽수·표 배치·줄바꿈을 대조하지 않았다. `narak.InspectHWP`, `nk validate -json`, `nk preview -json`도 이를 `page_review: not_verified`, `hancom_compat: not_verified`로 구분해 출력한다.

## 웹 뷰어로 원본·변환본 대조

`cmd/hwpview`는 변환 기능을 고치면서 결과를 바로 보는 로컬 개발 도구다.
[rhwp](https://github.com/edwardkim/rhwp)를 `wasm-pack build --target web`으로 빌드한 `pkg/` 경로를 넘긴다.

```bash
go run ./cmd/hwpview -rhwp <rhwp>/pkg                    # 올린 파일만 쓴다
go run ./cmd/hwpview -dir <샘플 디렉터리> -rhwp <rhwp>/pkg  # 기존 샘플도 함께 본다
```

`http://127.0.0.1:8790`에서 파일을 고르면 `nk convert -t <이름>.hwpx`로 변환하고,
원본(HWP·HWPX)과 변환본을 rhwp `renderPageSvg`로 좌우에 그린다. 쪽수가 다르면 상단에 표시한다.
저장소의 Go 소스나 `go:embed` 자료가 바뀌면 `nk`를 다시 빌드해 자동으로 재변환한다.
테스트와 `testdata`는 지문에서 뺀다.
파일을 왼쪽 영역에 끌어 놓거나 그 영역을 눌러 고르면 `<work>/uploads`에 저장한다. 같은 이름이면 `-dir`의 샘플보다 업로드를 먼저 쓴다.
업로드는 항목의 `×` 버튼이나 "업로드·변환 결과 비우기"로 지운다. `-dir`의 파일은 지우지 않는다.
rhwp는 같은 엔진으로 두 문서를 그리므로 한컴 호환성 판정은 위의 실기 대조로 따로 기록한다.
