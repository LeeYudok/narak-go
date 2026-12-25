# HWP·HWPX 확장 PAE

프로젝트 기본 게이트와 제품 검증을 한 번에 실행합니다.

```bash
bun run ./scripts/bun/pae.ts
```

Go, Bun, 경합 검사를 지원하는 C 컴파일러, `scripts/check-agents-yaml.sh`가 사용하는
셸과 PyYAML이 필요합니다. 크로스 빌드에는 외부 Go 모듈이나 CGO를 사용하지 않습니다.
커버리지는 HWP·HWP 3.0·HWPX·문서 IR·포맷 감지 패키지의 실측치를 기록합니다.

## 100점 판정

```bash
bun run ./scripts/bun/pae.ts --qualify \
  --performance-baseline scripts/go/pae/testdata/performance/darwin-arm64.json \
  --windows-evidence /path/to/windows-evidence.json
```

- `--qualify`는 퍼즈를 포함하여 #39의 100점 조건을 확인합니다. 필수 단계가 미실행이면 해당 배점은 부여하지 않습니다.
- 기본 실행에서 누락된 선행 이슈, 퍼즈, 성능 기준선, Windows 실기는 미실행으로 표시할 수 있습니다. 실패는 종료 코드 1입니다. `--qualify`에서 실패 없이 필수 검증이 미실행이면 종료 코드 2입니다.
- 기준선에 맞는 실행 환경이 필요합니다. 기본 성능 코퍼스는 #41의 HWP·HWPX 두 파일과 기존 HWP 3.0 샘플입니다. 필요한 경우 `--performance-corpus`로 다른 기준선의 문서 디렉터리를 지정합니다.
- `--corpus <directory>`로 승인된 별도 문서와 `<파일명>.want.md`를 검증할 수 있습니다.
- Windows 크로스 빌드는 Windows 실기 점수를 부여하지 않습니다. 동일 커밋을 체크아웃한 Windows에서 `bun run ./scripts/bun/pae.ts --write-windows-evidence /path/to/windows-evidence.json`을 실행해 외부 경로에 실기 결과를 저장합니다. 검증에 사용할 Windows 실기 결과에는 잠긴 파일 회귀 테스트의 성공 이벤트와 대상 커밋이 있어야 합니다.
