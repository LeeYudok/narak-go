package narak_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"narak"
	"narak/internal/docir"
	"narak/internal/hwpx"
)

func TestComposePressAndMinutesRoundTripAndImage(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 31, G: 78, B: 121, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	specs := []narak.ComposeSpec{
		{
			Preset:   narak.PresetPress,
			Title:    "신규 기능 보도자료",
			Subtitle: "부제",
			Org:      "지원센터",
			Press: &narak.PressMeta{
				ReleaseDate: "2027.01.02.",
				Embargo:     "없음",
				Department:  "기술팀",
				Contact:     "02-0000-0000",
				Attachments: []string{"참고자료 1부."},
			},
			Summary: "핵심 **보도 요약**",
			Sections: []narak.ComposeSection{{
				Heading: "주요 내용",
				Blocks: []narak.ComposeBlock{
					{Kind: "paragraph", Text: "*기울임* 및 ++밑줄++ 테스트"},
					{Kind: "image", Image: &narak.ComposeImage{
						Format: "png", Data: pngBuf.Bytes(), WidthMM: 40, HeightMM: 30, Caption: "그림 1. 예시",
					}},
				},
			}},
		},
		{
			Preset: narak.PresetMinutes,
			Title:  "정기 점검 회의록",
			Org:    "지원센터",
			Minutes: &narak.MinutesMeta{
				DateTime:   "2027.01.02. 14:00",
				Location:   "회의실",
				Department: "기술팀",
				Attendees:  "홍길동, 김철수",
				Recorder:   "김철수",
				Approvers:  []string{"작성", "검토", "승인"},
			},
			Summary: "안건 **확정**",
			Sections: []narak.ComposeSection{{
				Heading: "1. 안건",
				Blocks:  []narak.ComposeBlock{{Kind: "paragraph", Text: "합의 사항 기록"}},
			}},
		},
	}

	dir := t.TempDir()
	for _, spec := range specs {
		t.Run(string(spec.Preset), func(t *testing.T) {
			doc, err := narak.Compose(spec)
			if err != nil {
				t.Fatalf("Compose: %v", err)
			}
			if err := docir.VerifyRoundTrip(hwpx.Codec{}, doc); err != nil {
				t.Fatalf("HWPX round-trip failed: %v", err)
			}
			for _, ext := range []string{".hwpx", ".hwp"} {
				out := filepath.Join(dir, string(spec.Preset)+ext)
				if err := narak.WriteComposed(out, spec); err != nil {
					t.Fatalf("WriteComposed(%s): %v", ext, err)
				}
				md, err := narak.ToMarkdown(out)
				if err != nil || strings.TrimSpace(md) == "" {
					t.Fatalf("ToMarkdown(%s): %v", ext, err)
				}
			}
		})
	}
}
