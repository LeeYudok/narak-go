package main

import (
	"strings"
	"testing"
)

const testSource = "# 연재 안내\n\n이 연재는 4단계 24편으로 구성된다. 각 편은 실제 저장소 코드를 근거로 쓴다.\n\n| 단계 | 편 |\n| --- | --- |\n| 기초 | 6 |\n| 심화 | 6 |\n"

func itemOf(t *testing.T, s Score, axis, name string) Item {
	t.Helper()
	for _, a := range s.Axes {
		if a.Name != axis {
			continue
		}
		for _, it := range a.Items {
			if it.Name == name {
				return it
			}
		}
	}
	t.Fatalf("no item %s/%s", axis, name)
	return Item{}
}

func TestScoreReport(t *testing.T) {
	src := newSource(testSource)
	if len(src.sentences) != 2 || src.tableRows != 3 {
		t.Fatalf("source = %d sentences, %d rows", len(src.sentences), src.tableRows)
	}
	good := "# 연재는 4단계 24편이다\n\n## 1. 개요\n- 이 연재는 4단계 24편으로 구성된다.\n\n## 2. 근거\n- 각 편은 실제 저장소 코드를 근거로 쓴다.\n\n| 단계 | 편 |\n| --- | --- |\n| 기초 | 6 |\n| 심화 | 6 |\n"
	bad := "# 연재\n\n## 개요\n## 3. 내용\n- 연재 소개함, 코드 근거임, `go vet` 사용함\n- 연재 소개함, 코드 근거임, `go vet` 사용함\n"
	tests := []struct {
		name, out, axis, item string
		want                  float64
	}{
		{"title and overview", good, "레이아웃", "제목과 개요로 시작", 20},
		{"no overview first", bad, "레이아웃", "제목과 개요로 시작", 20},
		{"chapters in order", good, "레이아웃", "장 번호 연속", 20},
		{"chapter numbers broken", bad, "레이아웃", "장 번호 연속", 0},
		{"empty heading", bad, "레이아웃", "빈 소제목 없음", 0},
		{"table kept", good, "레이아웃", "원문 표 행 유지", 20},
		{"table dropped", bad, "레이아웃", "원문 표 행 유지", 0},
		{"sentences kept", good, "품질", "원문 문장 보존", 40},
		{"facts missing", bad, "품질", "숫자·코드 누락 없음", 5},
		{"duplicate item", bad, "품질", "중복 항목 없음", 0},
		{"no checker gives full points", bad, "품질", "글쓰기 검사 오류 없음", 20},
		{"chained items", bad, "보기 편함", "쉼표로 이어 쓴 항목 없음", 0},
		{"backticks", bad, "보기 편함", "백틱 없음", 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := scoreReport("x", src, tt.out, -1)
			if got := itemOf(t, s, tt.axis, tt.item).Points; got != tt.want {
				t.Fatalf("%s = %v, want %v", tt.item, got, tt.want)
			}
		})
	}
}

func TestScoreReport_CheckerErrors(t *testing.T) {
	s := scoreReport("x", newSource(testSource), "# a\n", 3)
	if it := itemOf(t, s, "품질", "글쓰기 검사 오류 없음"); it.Points != 14 || it.Raw != "3" {
		t.Fatalf("writing item = %+v", it)
	}
}

func TestRankAndTable(t *testing.T) {
	src := newSource(testSource)
	scores := []Score{
		scoreReport("low", src, "본문\n", -1),
		scoreReport("high", src, "# 제목\n\n## 1. 개요\n- 이 연재는 4단계 24편으로 구성된다.\n", -1),
	}
	rank(scores)
	if scores[0].Name != "high" || scores[0].Rank != 1 || scores[1].Rank != 2 {
		t.Fatalf("rank = %+v", scores)
	}
	tab := formatTable(scores)
	if !strings.HasPrefix(tab, "| 순위 |") || !strings.Contains(tab, "| 1 | high |") || !strings.Contains(tab, "| 레이아웃: 장 번호 연속 | 20 |") {
		t.Fatalf("table:\n%s", tab)
	}
}

func TestListItemText(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"- a", "a", true},
		{"  - b", "b", true},
		{"12. c", "c", true},
		{"3) d", "d", true},
		{"2026. 끝", "끝", true},
		{"-x", "", false},
		{"본문", "", false},
	}
	for _, tt := range tests {
		got, ok := listItemText(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("listItemText(%q) = %q, %v", tt.in, got, ok)
		}
	}
}
