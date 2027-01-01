package hwpx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bodyHeader = `<hh:head xmlns:hh="http://www.hancom.co.kr/hwpml/2011/head" xmlns:hc="http://www.hancom.co.kr/hwpml/2011/core"><hh:refList>` +
	`<hh:numberings itemCnt="1"><hh:numbering id="1" start="0">` +
	`<hh:paraHead start="1" level="1" numFormat="DIGIT">^1.</hh:paraHead>` +
	`<hh:paraHead start="1" level="2" numFormat="HANGUL_SYLLABLE">^2)</hh:paraHead></hh:numbering></hh:numberings>` +
	`<hh:bullets itemCnt="1"><hh:bullet id="1" char="○"/></hh:bullets>` +
	`<hh:paraProperties itemCnt="4">` +
	`<hh:paraPr id="0"><hh:heading type="NONE" idRef="0" level="0"/></hh:paraPr>` +
	`<hh:paraPr id="1"><hh:heading type="NUMBER" idRef="1" level="0"/></hh:paraPr>` +
	`<hh:paraPr id="2"><hh:heading type="OUTLINE" idRef="0" level="1"/></hh:paraPr>` +
	`<hh:paraPr id="3"><hh:heading type="BULLET" idRef="1" level="0"/></hh:paraPr>` +
	`</hh:paraProperties></hh:refList></hh:head>`

// bodyText returns the paragraphs of a section body, and the rows of its tables
// with cells joined by "|".
func bodyText(t *testing.T, header, body string) []string {
	t.Helper()
	section := `<hs:sec xmlns:hs="urn:s" xmlns:hp="urn:p">` + body + `</hs:sec>`
	pkg := buildTestZip(t, map[string][]byte{"Contents/header.xml": []byte(header), "Contents/section0.xml": []byte(section)})
	path := filepath.Join(t.TempDir(), "body.hwpx")
	if err := os.WriteFile(path, bytes.Clone(pkg), 0o600); err != nil {
		t.Fatal(err)
	}
	blocks, err := ParseBlocks(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range blocks {
		if b.Sheet == nil {
			out = append(out, b.Paragraph)
			continue
		}
		for _, row := range b.Sheet.Rows {
			var cells []string
			for _, c := range row {
				cells = append(cells, c.Text)
			}
			out = append(out, strings.Join(cells, "|"))
		}
	}
	return out
}

func wantBody(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n--\n") != strings.Join(want, "\n--\n") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func styled(id, text string) string {
	return `<hp:p paraPrIDRef="` + id + `"><hp:run><hp:t>` + text + `</hp:t></hp:run></hp:p>`
}

// 문단 번호와 글머리표는 본문에 글자로 없고 header.xml 의 정의에서 나온다.
func TestPAE_HWPX_ParagraphNumbers_Spec(t *testing.T) {
	body := `<hp:p paraPrIDRef="1"><hp:run><hp:secPr outlineShapeIDRef="1"/><hp:t>목적</hp:t></hp:run></hp:p>` +
		styled("2", "범위") + styled("2", "용어") + styled("3", "항목") + styled("1", "") + styled("1", "방법") + styled("0", "끝")
	wantBody(t, bodyText(t, bodyHeader, body), "1. 목적", "가) 범위", "나) 용어", "○ 항목", "3. 방법", "끝")
	// 머리말 파일이 깨져도 본문은 남는다.
	wantBody(t, bodyText(t, "<broken", styled("1", "본문")), "본문")
}

// 줄 안에 놓인 컨트롤은 화면에 보이는 자리에 글자로 나온다.
func TestPAE_HWPX_InlineControls_Spec(t *testing.T) {
	run := func(s string) string { return `<hp:p><hp:run>` + s + `</hp:run></hp:p>` }
	cases := []struct{ name, body, want string }{
		{"spaces", `<hp:t>이름<hp:tab/>홍<hp:fwSpace/>길<hp:nbSpace/>동</hp:t>`, "이름 홍 길 동"},
		{"split runs", `<hp:t>대한</hp:t></hp:run><hp:run><hp:t>민국</hp:t>`, "대한민국"},
		{"compose", `<hp:t>가</hp:t><hp:compose composeText="⑪"/><hp:t>나</hp:t>`, "가⑪나"},
		{"ruby", `<hp:dutmal><hp:mainText>漢字</hp:mainText><hp:subText>한자</hp:subText></hp:dutmal><hp:t>를</hp:t>`, "漢字를"},
		{"object number", `<hp:t>그림 </hp:t><hp:ctrl><hp:autoNum num="3" numType="PICTURE"><hp:autoNumFormat type="DIGIT"/></hp:autoNum></hp:ctrl><hp:t> 구성</hp:t>`, "그림 3 구성"},
		{"page number", `<hp:t>쪽</hp:t><hp:ctrl><hp:autoNum num="3" numType="PAGE"><hp:autoNumFormat type="DIGIT"/></hp:autoNum></hp:ctrl>`, "쪽"},
		{"form", `<hp:checkBtn caption="동의" value="CHECKED"/><hp:t> </hp:t><hp:radioBtn caption="거부" value="UNCHECKED"/><hp:t> </hp:t><hp:btn caption="보내기"/><hp:comboBox selectedValue="서울"/><hp:edit><hp:text>입력</hp:text></hp:edit>`, "☑ 동의 ☐ 거부 보내기서울입력"},
		{"symbol", "<hp:t>\U000F03C5 항목</hp:t>", "□ 항목"},
		{"hidden", `<hp:ctrl><hp:header><hp:subList>` + styled("0", "머리말") + `</hp:subList></hp:header></hp:ctrl><hp:ctrl><hp:hiddenComment><hp:subList>` + styled("0", "설명") + `</hp:subList></hp:hiddenComment></hp:ctrl><hp:t>본문</hp:t>`, "본문"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantBody(t, bodyText(t, bodyHeader, run(tc.body)), tc.want) })
	}
}

// 각주는 구역 끝에, 미주는 문서 끝에 모으고 본문에는 참조를 남긴다.
func TestPAE_HWPX_Notes_Spec(t *testing.T) {
	note := func(name, number, text string) string {
		return `<hp:ctrl><hp:` + name + number + `><hp:subList>` + styled("0", text) + `</hp:subList></hp:` + name + `></hp:ctrl>`
	}
	body := `<hp:p><hp:run><hp:t>첫째</hp:t>` + note("endNote", ` number="1"`, "미주 글") + note("footNote", ` number="4"`, "각주 글") + `<hp:t>.</hp:t></hp:run></hp:p>` +
		`<hp:p><hp:run><hp:t>둘째</hp:t>` + note("footNote", "", "번호 없음") + `</hp:run></hp:p>`
	wantBody(t, bodyText(t, bodyHeader, body), "첫째[^endnote-1][^4].", "둘째[^2]", "[^4]: 각주 글", "[^2]: 번호 없음", "[^endnote-1]: 미주 글")
}

// 칸 글은 문단마다 한 줄이고, 글상자는 닻을 내린 문단 뒤에 온다.
func TestPAE_HWPX_CellAndTextBox_Spec(t *testing.T) {
	cell := `<hp:tbl><hp:tr><hp:tc><hp:subList><hp:p><hp:run><hp:t>한 </hp:t></hp:run><hp:run><hp:t>줄</hp:t></hp:run></hp:p>` + styled("3", "둘째") +
		`</hp:subList><hp:cellAddr colAddr="0" rowAddr="0"/><hp:cellSpan colSpan="1" rowSpan="1"/></hp:tc></hp:tr></hp:tbl>`
	box := `<hp:rect><hp:drawText><hp:subList>` + styled("0", "상자") + `</hp:subList></hp:drawText></hp:rect>`
	body := `<hp:p><hp:run><hp:t>앞</hp:t>` + box + cell + `<hp:t>뒤</hp:t></hp:run></hp:p>`
	wantBody(t, bodyText(t, bodyHeader, body), "앞", "한 줄\n○ 둘째", "뒤", "상자")
}

func TestParseBlocks_NestingLimit(t *testing.T) {
	deep := strings.Repeat(`<hp:p><hp:run>`, maxNesting+1) + strings.Repeat(`</hp:run></hp:p>`, maxNesting+1)
	pkg := buildTestZip(t, map[string][]byte{"Contents/section0.xml": []byte(`<hs:sec xmlns:hs="urn:s" xmlns:hp="urn:p">` + deep + `</hs:sec>`)})
	path := filepath.Join(t.TempDir(), "deep.hwpx")
	if err := os.WriteFile(path, pkg, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseBlocks(path); err == nil || !strings.Contains(err.Error(), "nested") {
		t.Errorf("err = %v", err)
	}
}

func TestPAE_HWPX_OnlyRunningText_Spec(t *testing.T) {
	const h = `<hp:p><hp:run><hp:ctrl><hp:header><hp:subList><hp:p><hp:run><hp:t>head</hp:t></hp:run></hp:p></hp:subList></hp:header></hp:ctrl></hp:run></hp:p>`
	const f = `<hp:p><hp:run><hp:ctrl><hp:footer><hp:subList><hp:p><hp:run><hp:t>foot</hp:t></hp:run></hp:p></hp:subList></hp:footer></hp:ctrl></hp:run></hp:p>`
	const p = `<hp:p><hp:run><hp:t>body</hp:t></hp:run></hp:p>`
	wantBody(t, bodyText(t, bodyHeader, h), "head")
	wantBody(t, bodyText(t, bodyHeader, f), "foot")
	wantBody(t, bodyText(t, bodyHeader, strings.ReplaceAll(h, "header", "hiddenComment")))
	wantBody(t, bodyText(t, bodyHeader, h+f), "head", "foot")
	wantBody(t, bodyText(t, bodyHeader, h+f+p), "body")
}
