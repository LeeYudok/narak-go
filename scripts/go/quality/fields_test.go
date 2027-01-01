package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlaceFields(t *testing.T) {
	gfm := "| 구분 | 매출 | 세액 |\n|---|---|---|\n| 1기 | 1,234 | 56 |\n| 2기 | 7,890 | 12 |\n"
	merged := "| 구분 | 소득 | | 비고 |\n|---|---|---|---|\n| 근로 | 국내 | 100 | 가 |\n| | 국외 | 200 | 나 |\n"
	span := "<table>\n<tr><th rowspan=\"2\">구분</th><th colspan=\"2\">소득</th></tr>\n<tr><td>국내</td><td>국외</td></tr>\n" +
		"<tr><td>근로</td><td>100</td><td>200</td></tr>\n</table>\n"
	for _, tt := range []struct {
		name, md        string
		value, row, col string
		want            placement
	}{
		{"row and column", gfm, "1234", "1기", "매출", placeRight},
		{"wrong column", gfm, "1,234", "1기", "세액", placeWrong},
		{"wrong row", gfm, "1,234", "2기", "매출", placeWrong},
		{"missing", gfm, "999", "1기", "매출", placeMissing},
		{"part of a number", gfm, "234", "1기", "매출", placeMissing},
		{"start of a number", gfm, "7", "2기", "매출", placeMissing},
		{"merged heading above", merged, "100", "근로", "소득", placeRight},
		{"merged heading on the left", merged, "200", "근로", "소득", placeRight},
		{"not under a filled heading", merged, "나", "근로", "소득", placeWrong},
		{"html colspan", span, "200", "근로", "소득", placeRight},
		{"html rowspan moves the next row", span, "100", "근로", "국내", placeRight},
		{"html wrong column", span, "100", "근로", "국외", placeWrong},
		{"html table without an end", "<table><tr><td>성명</td><td>홍길동", "홍길동", "성명", "", placeRight},
		{"other attribute with span in its name", "<table><tr><td data-rowspan=\"2\">매출</td><td>세액</td></tr><tr><td>7</td><td>8</td></tr></table>", "7", "", "매출", placeRight},
		{"span on a new line", "<table><tr><td\nrowspan=2>1기</td><td>매출</td></tr><tr><td>7</td></tr></table>", "7", "1기", "매출", placeRight},
		{"heading in the cell", "| 성명: 홍길동 | 주소 |\n|---|---|\n", "홍길동", "성명", "", placeRight},
		{"heading above, no columns", "| 성명 | 주소 |\n|---|---|\n| 홍길동 | 서울 |\n", "홍길동", "성명", "", placeRight},
		{"heading to the right", "| 홍길동 | 성명 |\n|---|---|\n", "홍길동", "성명", "", placeWrong},
		{"another heading is nearer", "| 성명 | 주소 | 홍길동 |\n|---|---|---|\n", "홍길동", "성명", "", placeWrong},
		{"two headings in one cell", "| 성명 홍길동 주소 서울 |\n|---|\n", "서울", "성명", "", placeWrong},
		{"own heading in a full cell", "| 성명 홍길동 주소 서울 |\n|---|\n", "서울", "주소", "", placeRight},
		{"heading inside a longer one", "| 상호(법인명) | 가나 |\n|---|---|\n", "가나", "상호(법인명)", "", placeRight},
		{"heading is part of a number", "| 1기 | 21기 | 5 |\n|---|---|---|\n", "5", "1기", "", placeRight},
		{"value between two column headings", "| 매출 |\n|---|\n| 9 |\n| 세액 |\n| 8 |\n", "8", "", "매출", placeWrong},
		{"line of text", "등록번호 : 000-12-34567\n", "000-12-34567", "등록번호", "", placeRight},
		{"heading on another line", "등록번호\n\n000-12-34567\n", "000-12-34567", "등록번호", "", placeWrong},
		{"spaces and width", "| 상 호 | 가나 ＡＢ<br>상사 |\n|---|---|\n", "가나AB상사", "상호", "", placeRight},
		{"escaped pipe", "| 상호 | 가\\|나 | 다 |\n|---|---|---|\n", "가나", "상호", "", placeRight},
		{"comment", "<!-- 성명 홍길동 -->\n", "홍길동", "성명", "", placeMissing},
		{"no heading", "홍길동\n", "홍길동", "", "", placeRight},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows := []string{"1기", "2기", "성명", "주소", "상호", "상호(법인명)"}
			cols := []string{"매출", "세액", "소득", "국내", "국외", "비고"}
			if got := place(grids(tt.md), field{tt.value, tt.row, tt.col}, rows, cols); got != tt.want {
				t.Errorf("place = %d, want %d; grids %q", got, tt.want, grids(tt.md))
			}
		})
	}
}

func TestPlaceFieldsCountsBareValuesApart(t *testing.T) {
	n, notes := placeFields("| 성명 | 홍길동 |\n|---|---|\n", []field{{"홍길동", "성명", ""}, {"홍길동", "주소", ""}, {"홍길동", "", ""}, {"없음", "", ""}})
	if n.headed != [placeCount]int{0, 1, 1} || n.bare != [placeCount]int{1, 0, 1} || len(notes) != 2 {
		t.Errorf("counts %+v, notes %q", n, notes)
	}
}

func TestNestedHTMLTable(t *testing.T) {
	md := "앞<table><tr><td>가<table><tr><td>성명</td><td>홍길동</td></tr></table></td><td>나</td></tr></table>뒤"
	gs := grids(md)
	if len(gs) != 4 || gs[0].at(0, 1) != "홍길동" || gs[1].at(0, 1) != "나" {
		t.Errorf("grids = %q", gs)
	}
	for _, broken := range []string{"<table><tr><td>가", "<table></table>", "<td>가</td>", "<table><td rowspan=\"99999999999\">가</td></table>", "a < b", "<"} {
		grids(broken) // must not fail
	}
}

func TestParseFields(t *testing.T) {
	got, err := parseFields("# 값\t행\t열\r\n홍길동\t성명\r\n\r\n100\t근로\t소득\n값만\n")
	if err != nil || len(got) != 3 || got[0] != (field{"홍길동", "성명", ""}) || got[1] != (field{"100", "근로", "소득"}) || got[2] != (field{"값만", "", ""}) {
		t.Errorf("fields %q, %v", got, err)
	}
	for _, bad := range []string{"a\tb\tc\td", "\t성명", " , \t성명"} {
		if _, err := parseFields(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestRunReportsFields(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "txt")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"a.txt": "| 성명 | 홍길동 |\n|---|---|\n", "a.txt.fields.tsv": "홍길동\t성명\n홍길동\t주소\n",
		"refuse.txt": "x", "refuse.txt.fields.tsv": "1\t합계\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o := options{root: root, nk: fakeNK(t), timeout: 1e10, workers: 2, worst: 5}
	var out bytes.Buffer
	if _, err := run(o, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"| txt | 2 | 3 | 1 (33.3%) | 1 | 1 | 0 | 0 |", "a.txt 다른 칸: 홍길동 (주소 / )", "refuse.txt 없음: 1"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	out.Reset()
	o.worst = 1
	if err := os.WriteFile(filepath.Join(dir, "refuse.txt.fields.tsv"), []byte("1\n2\n3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(o, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "refuse.txt 외 2건") || strings.Contains(out.String(), "a.txt 외") {
		t.Errorf("shortened list:\n%s", out.String())
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt.fields.tsv"), []byte("\t성명\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(o, &out); err == nil {
		t.Error("a broken fields file must be an error")
	}
}
