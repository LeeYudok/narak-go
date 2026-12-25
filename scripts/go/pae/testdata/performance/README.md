# HWP·HWPX 성능 기준선

`darwin-arm64.json`은 2026-12-08 Apple M4 Pro(14개 논리 CPU)와 Go 1.27.4에서 측정했습니다.
`gitHead`는 측정한 엔진의 커밋입니다. 배치 변환에 #40·#42·#44 변경이 통합된 시점에 같은 조건으로 다시 측정합니다.

## 재현

`<corpus>`에 #41의 `table-001.hwp`, `test-image.hwpx`와
`internal/hwp3/testdata/hwp3-empty-cell.hwp`를 복사합니다. 이름과 파일 해시는 JSON의 `profile.inputs`와 일치해야 합니다.

```bash
bun run ./scripts/bun/pae-performance.ts --corpus <corpus> --runs 5 --copies 250 \
  --baseline scripts/go/pae/testdata/performance/darwin-arm64.json
```

새 환경에서 기준선을 기록할 때는 `--write-baseline <새 JSON 경로>`를 사용합니다. 기존 파일은 덮어쓰지 않습니다.
다른 OS·CPU·Go 버전·입력·실행 설정은 비교를 건너뛰고 종료 코드 2를 반환합니다. 산출물이 기준과 다르거나 측정 중앙값이 상한을 넘으면 종료 코드 1을 반환합니다.
이 명령은 PAE의 성능 검증으로 개별 실행할 수 있습니다. `/usr/bin/time`으로 최대 RSS를 읽으므로 macOS와 Linux를 지원합니다.

## 측정 기준

- 대표 파일 3건과 각 파일을 250회 복제한 배치 750건을 사용합니다. 매회 새 출력 폴더에서 기본 Markdown 변환을 워커 1개와 2개로 실행합니다. 각 조합은 준비 실행 1회 후 5회 측정합니다. OCR과 이미지 추출은 사용하지 않습니다.
- 배치 측정은 프로세스 시작과 디스크 쓰기 시간을 포함합니다. 최대 RSS는 각 변환 프로세스의 최고 사용량입니다. Markdown 파일 이름과 내용을 묶은 해시는 모든 반복과 워커 수에서 일치해야 합니다.
- 할당량은 `go test -bench=... -benchmem -benchtime=200ms -count=5`로 얻었습니다. Go 라이브러리의 문서 읽기와 변환을 측정하고, 문서 생성은 포함하지 않습니다. `B/op`는 최대 RSS와 별개입니다.
- 각 지표에 최솟값·중앙값·최댓값을 기록합니다. 상한은 기준 중앙값에 **기준 중앙값의 15%**와 **관측된 최댓값과 중앙값 차이의 두 배** 중 큰 값을 더합니다. 15%는 초기 허용치입니다.

| 750건 배치 | 중앙 실행 시간 | 중앙 최대 RSS | 처리량 |
| --- | ---: | ---: | ---: |
| 워커 1개 | 197.2 ms | 17.7 MiB | 3,804건/초 |
| 워커 2개 | 115.8 ms | 18.4 MiB | 6,479건/초 |

## Rocky Linux 9.8 기준선

[linux-amd64-rocky98.json](linux-amd64-rocky98.json)은 Rocky Linux 9.8 x86-64,
AMD Ryzen 5 5600X(12개 논리 CPU), Go 1.27.4에서 `dc8237a`를 측정한 결과다.
같은 문서 3건으로 배치 750건을 만들고 워커별로 5회 측정했다.

| 750건 배치 | 중앙 실행 시간 | 중앙 최대 RSS |
| --- | ---: | ---: |
| 워커 1개 | 471.8 ms | 14.0 MiB |
| 워커 2개 | 258.9 ms | 14.3 MiB |

같은 환경에서 등록한 기준선을 대조한다. Windows 잠긴 출력 점수에는
같은 커밋의 Windows 실기 증거가 필요하다.

```bash
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off bun run ./scripts/bun/pae.ts --qualify \
  --performance-baseline scripts/go/pae/testdata/performance/linux-amd64-rocky98.json
```
