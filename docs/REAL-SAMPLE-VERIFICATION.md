# 공개 실제 샘플 검증 보고서

이 문서는 `narak-go`의 `nk` 바이너리를 공개 오픈소스 실제 문서 샘플로 검증한 결과를 기록한다.
검증은 2026-12-22에 `main` 커밋 `835c246c`과 실전 버그 수정 커밋 `fa71492`(#149)를 대상으로 수행했다.
다운로드한 원본 바이너리 샘플은 저장소에 포함하지 않고 임시 작업 디렉터리에서만 실행했다.

## 요약

16개 포맷의 공개 실제 문서 27건을 내려받아 매직 바이트를 확인한 뒤 `nk detect`, `nk check`, `nk convert -r -i`와 교차 변환 `nk convert -t`를 실행했다.
초기 실행에서 실전 결함 6건을 확인했다.
이 중 RTF·ODT·PDF 결함 3건을 즉시 수정(#149)하고 재검증했다.

| 항목 | 1차 검증 (`835c246c`) | 수정 후 재검증 (`fa71492`, #149) |
| --- | --- | --- |
| 대상 샘플 | 16개 포맷 27건 | 동일 27건 (수정 대상 4건 재실행) |
| 일괄 변환 (`nk convert -r -i`) | 22 `ok` / 2 `warn` / 3 `fail` (95 ms) | 23 `ok` / 1 `warn` / 3 `fail` |
| 이미지 추출 링크 정합성 (`-i`) | 87 / 87 일치 (깨진 링크 0건) | 88 / 88 일치 (PDF 1-bit 이미지 포함) |
| 교차 포맷 변환 (`nk convert -t`) | 9 / 9 성공 (`detect`·`check` 통과) | 9 / 9 성공 |

실패 3건 중 2건(`tika_Doc1_ole.doc`, `poi_38256.ppt`)은 본문 텍스트 없이 OLE 패키지나 클립아트만 들어 있는 파일이다.
나머지 1건(`pyhwp_aligns.hwp`)은 도형 안 텍스트만 있는 HWP 문서다. 2026-12-27에 `ca13b8e`로 다시 변환해 111자가 모두 나오는 것을 확인했다.

## 포맷별 실제 샘플 검증 결과

아래 표는 공개 출처에서 내려받은 27건의 검증 결과다.
출처 저장소는 Apache POI, Apache Tika, `edwardkim/rhwp`, `mete0r/pyhwp`, `osik-kwon/osk_filter`, `mwaskom/seaborn-data`다.

| 포맷 | 샘플 파일명 | 크기(바이트) | `nk detect` | 상태 | 시간 | 출력(바이트) | 확인 내용 및 비고 |
| --- | --- | ---: | --- | --- | ---: | ---: | --- |
| `.docx` | `poi_52449.docx` | 18,854 | `docx` | `ok` | 5 ms | 297 | 제목 3개, 굵게, UTF-8 덴마크어 본문 정상 |
| `.docx` | `tika_footnotes.docx` | 12,823 | `docx` | `ok` | 2 ms | 53 | 본문 각주 표식(`[^1]`)과 하단 정의 정상 |
| `.docx` | `tika_headerPic.docx` | 16,206 | `docx` | `ok` | 3 ms | 156 | 키릴 문자 제목과 JPEG 이미지 1건 추출 |
| `.doc` | `poi_47304.doc` | 22,016 | `doc` | `ok` | 2 ms | 19 | CFB Piece Table 본문과 따옴표 보존 |
| `.doc` | `tika_Doc1_ole.doc` | 89,600 | `doc` | `fail` | 0 ms | 0 | 본문 텍스트 없는 OLE 내장 전용 파일 |
| `.pptx` | `poi_2411_Performance_Up.pptx` | 648,274 | `pptx` | `ok` | 21 ms | 11,312 | 다중 슬라이드 제목 89개, 표 1개, 이미지 17건 추출 |
| `.ppt` | `poi_38256.ppt` | 63,488 | `ppt` | `fail` | 0 ms | 0 | 본문 없는 WMF 클립아트 전용 파일 |
| `.ppt` | `tika_pictures.ppt` | 75,776 | `ppt` | `ok` | 1 ms | 122 | 마스터 텍스트 추출, `-i` 이미지 추출 미지원 |
| `.xlsx` | `poi_123233_charts.xlsx` | 12,957 | `xlsx` | `ok` | 3 ms | 1,256 | 시트 5개, 표 7개, 날짜(`2013-08-20`)와 숫자 정상 |
| `.xls` | `poi_12561-1.xls` | 32,768 | `xls` | `ok` | 4 ms | 6,656 | 일본어 시트명과 본문 UTF-8 정상, 표 30개 |
| `.pdf` | `tika_testAnnotations.pdf` | 18,580 | `pdf` | `ok` | 1 ms | 42 | 1쪽 본문 추출 정상 |
| `.pdf` | `rhwp_2022_korean_plan.pdf` | 796,530 | `pdf` | `ok` (#149) | 90 ms | 63,319 | 31쪽 한글 정부 문서, 표 48개, 이미지 42건 추출(1-bit 포함, 경고 0건) |
| `.rtf` | `tika_testRTF.rtf` | 3,410 | `rtf` | `ok` (#149) | 3 ms | 25 | `Test d’indexation Word` 추출, 무시 그룹 누출 제거 |
| `.rtf` | `tika_testComment.rtf` | 33,481 | `rtf` | `ok` (#149) | 3 ms | 19 | `Here is some text.` 추출, 주석 메타데이터 누출 제거 |
| `.odt` | `tika_testODFwithOOo3.odt` | 24,286 | `odt` | `ok` (#149) | 4 ms | 675 | 제목·각주·목록·링크·이미지 추출, 주석을 `## Comments`로 분리 |
| `.ods` | `tika_testODSMacro.ods` | 30,726 | `ods` | `ok` | 2 ms | 154 | 시트명과 PNG 이미지 1건 추출 |
| `.odp` | `tika_testMasterFooter.odp` | 13,975 | `odp` | `ok` | 2 ms | 27 | 슬라이드 주석과 제목 추출 정상 |
| `.hwp` | `rhwp_2022_korean_plan.hwp` | 304,640 | `hwp` | `ok` | 13 ms | 71,937 | 31쪽 한글 계획서, 표 55개, 1,027줄 정상 |
| `.hwp` | `pyhwp_aligns.hwp` | 16,384 | `hwp` | `fail` | 0 ms | 0 | 도형 텍스트 전용 HWP(`-t .hwpx`는 111자 정상 추출) |
| `.hwp` | `tika_testHWP-v5-dist.hwp` | 19,968 | `hwp` | `ok` | 3 ms | 2,375 | 배포용(ViewText) HWP 5.0 복호화 및 한글 추출 정상 |
| `.hwp` | `rhwp_viewtext_changetracking.hwp` | 225,280 | `hwp` | `ok` | 4 ms | 6,549 | 변경 추적 포함 ViewText HWP 복호화 및 표 4개 정상 |
| `.hwpx` | `rhwp_report_form_2025.hwpx` | 1,877,815 | `hwpx` | `ok` | 41 ms | 7,423 | 지자체 보고서 양식, 표 4개, PNG 이미지 25건 추출 |
| `.hwpx` | `rhwp_issue5590_table.hwpx` | 4,370 | `hwpx` | `ok` | 3 ms | 112 | 6열 병합 표 정상 |
| `.hml` | `osk_hml.hml` | 29,500 | `hwpml` | `ok` | 2 ms | 61 | 본문, 글상자, 표 1개 정상 |
| `.hml` | `osk_privacy.hml` | 31,277 | `hwpml` | `ok` | 3 ms | 84 | 본문 문단 정상 |
| `.html` | `tika_resume.html` | 17,114 | `text` (mismatch) | `warn` | 1 ms | 3,913 | `<div ...>` 조각이라 `detect`가 `text`로 판정, 본문 표·링크 변환은 정상 |
| `.csv` | `seaborn_flights.csv` | 2,350 | `text` | `ok` | 2 ms | 2,654 | 144행 GFM 표 변환 정상 |

## 교차 포맷 변환 결과 (`nk convert -t`)

실제 샘플을 대상으로 교차 포맷 변환 9건을 실행했다.
9건 모두 종료 코드 0으로 끝났고, 산출물 전부 `nk detect`(불일치 없음)와 `nk check`(`OK`)를 통과했다.

| 원본 파일 | 변환 결과 | 출력(바이트) | `nk check` |
| --- | --- | ---: | --- |
| `rhwp_2022_korean_plan.hwp` | `.hwpx` | 294,442 | `OK` (27,612자, 표 59개) |
| `tika_testHWP-v5-dist.hwp` | `.hwpx` | 9,895 | `OK` (942자, 표 0개) |
| `pyhwp_aligns.hwp` | `.hwpx` | 8,339 | `OK` (111자, 도형 16개 추출) |
| `poi_52449.docx` | `.pdf` | 5,861 | `OK` (240자, 표 0개) |
| `tika_footnotes.docx` | `.pdf` | 5,394 | `OK` (40자, 표 0개) |
| `tika_resume.html` | `.docx` | 2,826 | `OK` (1,838자, 표 1개) |
| `poi_123233_charts.xlsx` | `.md` | 1,439 | `OK` (1,173자, 표 0개) |
| `rhwp_report_form_2025.hwpx` | `.docx` | 5,142 | `OK` (4,607자, 표 52개) |
| `osk_hml.hml` | `.hwpx` | 6,339 | `OK` (48자, 표 1개) |

## 발견한 실전 결함과 조치 현황

### 이번 작업에서 수정 완료 (#149)

| 결함 | 수정 내용 | 회귀 테스트 |
| --- | --- | --- |
| RTF 무시 그룹·주석 누출 | `internal/rtf/rtf.go`에서 미지원 `{\*\...}` 그룹과 `atn*`·`pnseclvl*` 메타데이터를 건너뛴다 | `TestPAE_RTF_IgnorableDestinationsAndComments_Spec` |
| ODT 주석 인라인 섞임 | `internal/odf`에서 `<office:annotation>`을 본문에서 분리해 하단 `## Comments`로 뺀다 | `TestPAE_ODT_AnnotationSeparatedFromHeading_Spec` |
| PDF 1-bit 이미지 미지원 | `internal/pdf/image.go`에 `bpc=1` 단색 비트맵 디코더를 추가해 24쪽 경고를 없앴다 | `TestPAE_PDF_Decode1BitMonoImage_Spec` |

### 후속 과제 (확인된 한계)

| 항목 | 확인된 현상 | 비고 |
| --- | --- | --- |
| HTML 조각 감지 | `<!doctype>` 없이 `<div>`로 시작하면 `detect`가 `text`로 판정해 `warn`을 남긴다 | 변환 자체는 정상 동작 |
| PDF 혼합 글꼴 줄 | `rhwp_2022_korean_plan.pdf` 표지·목차 일부에서 한글·영문 글리프 순서가 섞인다 | 좌표 기반 병합 개선 필요 |

## 메모리·CPU 검증 (2026-12-29)

공개 테스트 문서 3,317건을 파일마다 별도 프로세스(`GOMAXPROCS=2`, 동시 2개)로 변환해 최대 상주 메모리(RSS)와 CPU 시간을 쟀다.
출처는 Apache POI 테스트 데이터(`doc`·`docx`·`xls`·`xlsx`·`ppt`·`pptx` 1,331건), `edwardkim/rhwp`(HWP·HWPX·HML·PDF 1,857건 층화 표본), `mete0r/pyhwp`, `neolord0/hwpxlib`, `py-pdf/sample-files`다.
원본은 저장소에 넣지 않았다.

| 항목 | `main` (`1660473`) | 수정 후 |
| --- | --- | --- |
| 메모리 부족·패닉으로 죽은 파일 | 6 | 0 |
| 500 MB 넘게 쓴 파일 | 8 (최대 3,327 MB) | 0 (최대 296 MB) |
| RSS 중앙값 / p99 | 38 MB / 77 MB | 37 MB / 56 MB |
| 전체 CPU 시간 | 114.1 s | 92.9 s |
| 변환 성공 | 2,959 | 2,961 |
| 출력이 바뀐 파일 | | 10 (아래) |

출력이 바뀐 10건은 모두 의도한 변화다.

- 암호 PPT 4건·XLS 1건: 메모리 부족으로 죽거나 빈 결과를 내던 것을 보호된 문서 오류로 알린다.
- `poc-shared-strings.xlsx`: 메모리 부족으로 죽던 것을 64 MiB 예산까지 변환하고 경고한다.
- VML 그림을 함께 가진 엑셀 4건(`45540_form_Footer.xlsx`, `57181.xlsm`, `62629_target.xlsm`, `LIBRE_OFFICE-128382-0.xlsx`): 빠지던 그림·차트가 매번 나온다. `45540_form_Header.xlsx`는 `main`에서도 실행마다 출력이 달랐고 이제 같다.

### PDF 후속 검증 (2027-01-01)

[테스트 자료](https://github.com/edwardkim/rhwp/tree/915ddb6e8aebd2ff147a14e280b38646f4939141/mydocs/pr/assets) 중 1,800,000바이트 초과 4,800,000바이트 미만인 PDF 8건을 골랐다. macOS arm64에서 `c7c611b`와 수정본을 각각 `nk -j 2 -i`로 파일마다 한 번씩 실행했다. 마크다운과 그림 파일은 모두 바이트 단위로 일치했다.

| 측정값 | `c7c611b` | 수정 후 |
| --- | ---: | ---: |
| CPU 시간 합계(사용자 + 시스템) | 5.32초 | 4.38초 |
| 최대 RSS | 238.5 MB | 219.4 MB |

앞서 측정한 3,317건과 표본이 다르다. 표·선이 많은 PDF는 여전히 200 MB를 넘기도 한다.
`TestPAE_NK_PDFImageFlag_Spec`은 그림만 있는 PDF와 글·그림이 섞인 PDF에서 `-i`와 `-images`를 켜고 끈 결과를 확인한다. `TestRunConvert_RewriteScannedPDF`는 `-i` 없이 OCR 전사문을 얻는 경우도 검사한다.

### PDF 스트림 캐시와 객체 변경 후 재검증 (2027-01-01, #52, #54)

위의 PDF 8건을 같은 옵션으로 다시 변환했다. 이번 비교 기준은 바로 위의 개선을 적용한 로컬 작업본이다. 쪽에서 읽은 콘텐츠 스트림을 캐시에서 비우고 객체에 종류를 표시한 뒤에도 마크다운과 그림 파일이 모두 바이트 단위로 일치했다.

| 측정값 | 변경 전 | 변경 후 |
| --- | ---: | ---: |
| CPU 시간 합계(사용자 + 시스템) | 4.62초 | 5.11초 |
| 최대 RSS | 217.7 MB | 130.4 MB |

파일마다 한 번씩 측정했다. 메모리 사용량이 줄었지만 이 표본에서 CPU 시간은 늘었다. 3,317건 전체를 다시 측정한 결과는 아니다.

### PDF 글자 처리와 줄 배치 최적화 (2027-01-01, #52)

위의 캐시와 객체 변경을 적용한 작업본을 기준으로 피연산자 버퍼를 재사용하고 `TJ` 배열과 줄별 글자 복사를 줄였다. 같은 PDF 8건을 파일별로 `nk -j 2 -i`로 변환했다. 파일과 회차마다 두 버전의 실행 순서를 번갈아 바꿨다. 세 회차 모두 마크다운과 그림이 바이트 단위로 일치했다.

| 회차별 측정값의 중앙값 | 변경 전 | 변경 후 |
| --- | ---: | ---: |
| CPU 시간 합계(사용자 + 시스템) | 4.96초 | 3.83초 |
| 경과 시간 합계 | 4.22초 | 3.65초 |
| 최대 RSS | 128.91 MB | 125.76 MB |

이번 비교에서 CPU 시간은 약 23% 줄었다. 측정 시점에 따라 실행 시간이 달라지므로 위의 단일 측정값과 직접 비교하지 않는다. 3,317건 전체에 대한 효과는 확인하지 않았다.

### HWPX 머리말과 꼬리말 (2027-01-01, #53)

이전 표본에서는 머리말·꼬리말에만 글이 있는 HWPX 9건이 빈 결과로 끝났다. `TestPAE_HWPX_OnlyRunningText_Spec`에서 머리말만, 꼬리말만, 둘 다 있는 경우를 확인했다. 본문이 있으면 본문만 추출하고 숨은 설명은 제외한다. 기존 9건의 원본은 다시 검증하지 못했다.
