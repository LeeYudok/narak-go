package docir

import (
	"errors"
	"reflect"
	"testing"
)

func TestTextEditorKeepsRunBoundaries(t *testing.T) {
	editor, err := NewTextEditor([]TextReplacement{
		{Find: "자료", With: "짧은"},
		{Find: "자료실", With: "기록실"},
		{Find: "기록실", With: "보존소"},
		{Find: "동일", With: "동일"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, changed := editor.Replace([]string{"", "  자", "료", "실 기록실 자", "료 동", "일."})
	want := []string{"", "  기록실", "", " 보존소 짧은", " 동", "일."}
	if !changed || !reflect.DeepEqual(got, want) {
		t.Fatalf("parts = %#v, changed = %v", got, changed)
	}
	counts, err := editor.Result()
	if err != nil || !reflect.DeepEqual(counts, []int{1, 1, 1, 1}) {
		t.Fatalf("counts = %v, err = %v", counts, err)
	}
}

func TestTextEditorRejectsInvalidOrMissingRules(t *testing.T) {
	for _, edits := range [][]TextReplacement{
		{}, {{Find: "", With: "x"}}, {{Find: "a", With: "x\ny"}},
		{{Find: "a", With: "x"}, {Find: "a", With: "y"}},
	} {
		_, err := NewTextEditor(edits)
		var e *EditError
		if !errors.As(err, &e) || e.Kind != InvalidReplacement {
			t.Fatalf("invalid rules returned %v", err)
		}
	}
	editor, err := NewTextEditor([]TextReplacement{{Find: "없음", With: "교체"}})
	if err != nil {
		t.Fatal(err)
	}
	editor.Replace([]string{"문구"})
	_, err = editor.Result()
	var e *EditError
	if !errors.As(err, &e) || e.Kind != UnmatchedReplacement {
		t.Fatalf("missing match returned %v", err)
	}
}
