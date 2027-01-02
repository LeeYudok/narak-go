package hwpx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"narak/internal/docir"
)

func sectionPackage(t *testing.T, section string) []byte {
	t.Helper()
	// withSection uses a test namespace. Replace that entry with actual OWPML.
	base := withSection(t, "")
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, file := range zr.File {
		if file.Name == "Contents/section0.xml" {
			err = docir.AddZipEntry(zw, file.Name, file.Method, []byte(section))
		} else {
			err = zw.Copy(file)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestPAE_HWPX_PreserveUneditedEntries_Spec(t *testing.T) {
	section := `<s:sec xmlns:s="http://www.hancom.co.kr/hwpml/2011/section" xmlns:p="` + paragraphNS + `">
<p:p id="1"><p:run charPrIDRef="1"><p:t>{{이</p:t></p:run><p:run charPrIDRef="2"><p:t>름}} 뒤</p:t></p:run><p:linesegarray><p:lineseg/></p:linesegarray></p:p>
<p:p id="2"><p:run charPrIDRef="3"><p:t>유지 &amp; 원문</p:t></p:run><p:linesegarray><p:lineseg/></p:linesegarray></p:p>
</s:sec>`
	original := sectionPackage(t, section)
	editor, err := docir.NewTextEditor([]docir.TextReplacement{{Find: "{{이름}}", With: "예시 <팀> & 기관"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := ReplaceText(original, editor)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateStructure(result); err != nil {
		t.Fatal(err)
	}
	inputZIP, err := zip.NewReader(bytes.NewReader(original), int64(len(original)))
	if err != nil {
		t.Fatal(err)
	}
	outputZIP, err := zip.NewReader(bytes.NewReader(result), int64(len(result)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := outputZIP.Open("Contents/section0.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	text, err := io.ReadAll(data)
	if err != nil {
		t.Fatal(err)
	}
	got := string(text)
	if !strings.Contains(got, `charPrIDRef="1"><p:t>예시 &lt;팀&gt; &amp; 기관</p:t>`) ||
		!strings.Contains(got, `charPrIDRef="2"><p:t> 뒤</p:t>`) ||
		!strings.Contains(got, `<p:p id="2"><p:run charPrIDRef="3"><p:t>유지 &amp; 원문</p:t></p:run><p:linesegarray><p:lineseg/></p:linesegarray></p:p>`) ||
		strings.Count(got, "<p:linesegarray>") != 1 {
		t.Fatalf("edited XML = %s", got)
	}
	for _, file := range inputZIP.File {
		switch {
		case file.Name == "Contents/section0.xml":
			continue
		case strings.HasPrefix(file.Name, "Preview/"):
			if _, err := outputZIP.Open(file.Name); err == nil {
				t.Fatalf("stale preview %s survived", file.Name)
			}
		default:
			after := findTestEntry(t, outputZIP, file.Name)
			if after.Method != file.Method || !bytes.Equal(readTestRaw(t, after), readTestRaw(t, file)) {
				t.Fatalf("unchanged ZIP entry %s was recompressed", file.Name)
			}
		}
	}
}

func findTestEntry(t *testing.T, zr *zip.Reader, name string) *zip.File {
	t.Helper()
	for _, file := range zr.File {
		if file.Name == name {
			return file
		}
	}
	t.Fatalf("missing ZIP entry %s", name)
	return nil
}

func readTestRaw(t *testing.T, file *zip.File) []byte {
	t.Helper()
	r, err := file.OpenRaw()
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEditDoesNotMatchThroughControl(t *testing.T) {
	section := `<sec xmlns:p="` + paragraphNS + `"><p:p><p:run><p:t>앞<p:tab/>뒤</p:t></p:run></p:p></sec>`
	editor, err := docir.NewTextEditor([]docir.TextReplacement{{Find: "앞뒤", With: "합침"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReplaceText(sectionPackage(t, section), editor); err == nil {
		t.Fatal("replacement crossed a structural control")
	}
}

func TestValidateStructureRejectsInvalidXML(t *testing.T) {
	for _, section := range []string{"<section>", "<section/><section/>", "<section/>text"} {
		if err := ValidateStructure(sectionPackage(t, section)); err == nil {
			t.Errorf("validated malformed XML %q", section)
		}
	}
}
