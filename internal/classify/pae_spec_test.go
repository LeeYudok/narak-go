package classify

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"narak/internal/detect"
)

// TestPAE_ContentFirst_ClassifySpec 는 확장자가 어긋난 파일도 내용 기반 감지
// 결과에 따라 올바른 포맷 폴더로 분류·이동되는지 고정한다.
func TestPAE_ContentFirst_ClassifySpec(t *testing.T) {
	fr := DefaultFormat()
	cases := []struct {
		name  string
		probe detect.Result
		ext   string
		want  string
	}{
		{
			name:  "hwp saved as xls",
			probe: detect.Result{Container: detect.CFB, Format: detect.FormatHWP, ExtMismatch: true},
			ext:   ".xls",
			want:  fr.Folders[".hwp"],
		},
		{
			name:  "xlsx saved as hwp",
			probe: detect.Result{Container: detect.Zip, Format: detect.FormatXLSX, ExtMismatch: true},
			ext:   ".hwp",
			want:  fr.Folders[".xlsx"],
		},
		{
			name:  "docx saved as pdf",
			probe: detect.Result{Container: detect.Zip, Format: detect.FormatDOCX, ExtMismatch: true},
			ext:   ".pdf",
			want:  fr.Folders[".docx"],
		},
		{
			name:  "drmone saved as xlsx",
			probe: detect.Result{Container: detect.DRMONE, Format: detect.FormatDRM},
			ext:   ".xlsx",
			want:  fr.DRMFolders["drmone"],
		},
		{
			name:  "fasoo saved as xlsx",
			probe: detect.Result{Container: detect.FasooDRM, Format: detect.FormatDRM},
			ext:   ".xlsx",
			want:  fr.DRMFolders["fasoo-drm"],
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fr.FolderFromProbe(tc.probe, tc.ext); got != tc.want {
				t.Errorf("FolderFromProbe(%+v, %q) = %q, want %q", tc.probe, tc.ext, got, tc.want)
			}
		})
	}

	t.Run("Move misnamed pdf end-to-end", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "report.xls")
		body := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
		if err := os.WriteFile(src, body, 0o644); err != nil {
			t.Fatal(err)
		}
		destDir, err := Move(src, dir)
		if err != nil {
			t.Fatalf("Move failed: %v", err)
		}
		wantDir := filepath.Join(dir, fr.OutputRoot, fr.Folders[".pdf"])
		if destDir != wantDir {
			t.Fatalf("destDir = %q, want %q", destDir, wantDir)
		}
		if _, err := os.Stat(src); !os.IsNotExist(err) {
			t.Errorf("source still exists: %s", src)
		}
		got, err := os.ReadFile(filepath.Join(destDir, "report.xls"))
		if err != nil {
			t.Fatalf("read moved file: %v", err)
		}
		if !bytes.Equal(got, body) {
			t.Errorf("moved content mismatch")
		}
	})
}
