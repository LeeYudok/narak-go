package verify

import (
	"strings"
	"testing"
)

// TestCompareTokens_CoverageOk : 한글 원문의 모든 토큰이 narak 마크다운 추출에
// 포함되면 정확(정상)으로 판정해야 한다. 병합 셀 구조에서 값은 원문과 MD 양쪽에서
// 동일한 공백 토큰으로 쪼개지므로 이름/날짜/문장이 모두 매칭되어야 한다.
func TestCompareTokens_CoverageOk(t *testing.T) {
	md := []string{
		"## Section 0",
		"## section0#table1",
		"|직군||||직 무 명|성   명|",
		"|---|---|---|",
		"|시설관리||김 가 나|과장|04-03|",
		"|강 다 라|팀장|2025.06|",
		"직무 목적",
		"◆ 건물 냉방 시스템 관리",
	}
	// 한글 원문 클립보드 텍스트 (한 줄, 표 값이 공백 분리)
	hangle := "직군 직 무 명 성 명 시설관리 김 가 나 과장 04-03 강 다 라 팀장 2025.06  직무 목적 ◆ 건물 냉방 시스템 관리"

	res := Compare(md, hangle)
	if !res.OK {
		t.Fatalf("want OK=true, got false (%s)", res.Err)
	}
	if len(res.Missing) != 0 {
		t.Errorf("Missing = %d, want 0", len(res.Missing))
	}
}

// TestCompareTokens_MissingDetected : 원문에 있는 토큰이 narak MD에 빠지면
// 누락으로 보고해야 한다(추출 유실 감지).
func TestCompareTokens_MissingDetected(t *testing.T) {
	md := []string{
		"## Section 0",
		"|직군||||",
		"|김 가 나|과장|",
	}
	// "04-03"과 "강 다 라"이 MD에 없음 → 누락
	hangle := "직군 김 가 나 과장 04-03 강 다 라"

	res := Compare(md, hangle)
	if res.OK {
		t.Fatalf("want OK=false (04-03/강 다 라 누락), got OK=true")
	}
	if len(res.Missing) == 0 {
		t.Errorf("Missing should be > 0, got %d", len(res.Missing))
	}
	if !strings.Contains(res.Err, "04-03") && !strings.Contains(res.Err, "강 다 라") {
		t.Errorf("Err = %q, want mention of a missing token", res.Err)
	}
}

// TestCompact_Point는 공백·개행·\t 노이즈를 제거한 정규화가 의도대로 되는지 확인한다.
func TestCompact_Point(t *testing.T) {
	got := compact("김 가 나\r\n 과장\t04-03")
	want := "김가나과장04-03"
	if got != want {
		t.Errorf("compact = %q, want %q", got, want)
	}
}

// TestTokens_Point는 공백 단위 토큰화에서 빈 토큰을 걸러내는지 확인한다.
func TestTokens_Point(t *testing.T) {
	got := tokens("직군   김 가 나 \t 과장")
	want := []string{"직군", "김", "가", "나", "과장"}
	if len(got) != len(want) {
		t.Fatalf("tokens = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("tokens[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestCompare_IgnoresNoise는 한글 원문의 BOM(\uFEFF)과 plane-14 패딩 문자가
// narak 추출과 대조될 때 거짓 누락을 일으키지 않아야 함을 확인한다.
func TestCompare_IgnoresNoise(t *testing.T) {
	md := []string{
		"## Section 0",
		"## section0#table1",
		"|성   명|강다라|",
		"|연락처|000-0000-0000|",
		"도서 목록 DB(자료 검색) Test",
	}
	// 원문: BOM으로 시작 + plane-14/15 패딩이 셀 값 사이에 섞인 상태
	hangle := "\ufeff성 명 강다라 연락처 000-0000-0000 \U000E0030\U000F0032\U000F0281 도서 목록 DB(자료 검색) Test"

	res := Compare(md, hangle)
	if !res.OK {
		t.Fatalf("want OK=true (BOM/plane-14 노이즈 무시), got false: %v", res.Err)
	}
}
