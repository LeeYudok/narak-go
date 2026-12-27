# 변경 이력

## [Unreleased]

- `nk -F json`을 추가했습니다. 제목별 구역(`sections`)과 표(`tables`)를 나눈 JSON을 만들고, 코드블록 안의 `#`과 `|`는 본문으로 둡니다.
- 3쪽 이상인 PDF에서 쪽마다 되풀이되는 머리말·꼬리말과 쪽번호를 지웁니다. 글자가 같은 줄과 쪽 순서대로 늘어나는 쪽번호만 지우고, `제1조`나 금액처럼 숫자만 다른 본문은 남깁니다. 지운 줄은 변환 경고로 알립니다.
- HWP 수식(EqEdit)을 Markdown의 인라인 LaTeX(`$...$`)로 변환합니다. 분모·첨자 안의 `sqrt`·`root`·장식과 첨자가 붙은 분자·분모를 한 항으로 묶고, 짝이 맞지 않는 괄호 뒤의 내용도 보존합니다.
- Ubuntu, Windows, macOS, Rocky Linux 9.8에서 `buildcheck`를 실행하는 GitHub Actions CI를 추가했습니다.

## [0.2.1] - 2026-12-26

- `cmd/gitea`의 내장 서버 주소를 없애고 `-server`를 필수로 바꿨습니다.
- `.gitattributes`를 추가해 Windows 클론 시 LF 줄바꿈을 유지하도록 수정했습니다.
- Windows에서 `cmd/internal/ole`의 `go vet` 경고 13건(`unsafe.Pointer`, `reflect.SliceHeader`)과 `TestExcepInfoMethods` 크래시(`SysAllocString("")` 사용)를 수정했습니다.
- Windows에서 미등록 COM 테스트 서버(`0x80040154`) 테스트와 WSL `bash.exe` 기반 `cmd/rewritebench` 체커 스텝을 `t.Skip` 처리했습니다.

## [0.2.0] - 2026-12-21

- `nk --version`과 변경 이력 기반 버전 범프를 추가했습니다.
- 커밋과 푸시 전에 개인정보, 회사 식별자, 인증정보를 점검하는 로컬 Git 훅을 추가했습니다.
- 프로젝트 코드에 MIT 라이선스를 추가했습니다.
- HTML 슬라이드·문서 리더와 한글 CID 글꼴 기반 PDF 쪽 배치 쓰기(`/NarakIR` 왕복 포함)를 추가했습니다.
- HWP 3.0 라우팅과 변환 경고·참조 검증을 추가했습니다.
- HWP→HWPX 및 HWPX 분해·조립에서 다단, 머리말·꼬리말, 각주·미주, 글상자, 중첩 표, 인라인 이미지, 문단·글자 서식, 줄간격, 번호·글머리표, 탭, 쪽 제어를 보존하도록 개선했습니다.
- 원본과 변환 HWPX를 나란히 비교하는 로컬 웹 뷰어(`cmd/hwpview`)를 추가했습니다.
- 영역별 테스트 커버리지 하한 검사와 Rocky Linux 9.8 성능 기준선, 한컴 실기 대조 회귀 기준을 추가했습니다.

## [0.1.0]

- `nk`에서 HWP·HWPX를 비롯한 지원 문서의 본문과 표를 Markdown으로 변환합니다.
- 내용 기반 포맷 감지, 폴더 분류, 일괄 변환 결과 기록을 제공합니다.
- 공개 Go API에서 공통 문서 모델과 포맷별 코덱을 사용합니다.
- 오프라인 빌드와 테스트, 코딩 규칙, 검사기 변이 평가를 PAE로 검증합니다.
