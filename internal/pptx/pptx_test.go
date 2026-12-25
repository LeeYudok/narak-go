package pptx

import (
	"strings"
	"testing"
)

const slideXML = `<p:sld>
  <p:cSld>
    <p:spTree>
      <p:sp>
        <p:nvSpPr>
          <p:nvPr><p:ph type="title"/></p:nvPr>
        </p:nvSpPr>
        <p:spPr><a:xfrm><a:off x="20" y="10"/></a:xfrm></p:spPr>
        <p:txBody><a:p><a:r><a:t>제목</a:t></a:r></a:p></p:txBody>
      </p:sp>
      <p:sp>
        <p:spPr><a:xfrm><a:off x="20" y="100"/></a:xfrm></p:spPr>
        <p:txBody><a:p><a:r><a:t>본문</a:t></a:r></a:p></p:txBody>
      </p:sp>
      <p:graphicFrame>
        <p:spPr><a:xfrm><a:off x="5" y="200"/></a:xfrm></p:spPr>
        <a:tbl>
          <a:tr><a:tc><p:txBody><a:p><a:r><a:t>A</a:t></a:r></a:p></p:txBody></a:tc><a:tc><p:txBody><a:p><a:r><a:t>B</a:t></a:r></a:p></p:txBody></a:tc></a:tr>
          <a:tr><a:tc><p:txBody><a:p><a:r><a:t>1</a:t></a:r></a:p></p:txBody></a:tc><a:tc><p:txBody><a:p><a:r><a:t>2</a:t></a:r></a:p></p:txBody></a:tc></a:tr>
        </a:tbl>
      </p:graphicFrame>
    </p:spTree>
  </p:cSld>
</p:sld>`

// TestCollectShapes 는 슬라이드 XML 에서 제목/본문/표 요소를 좌표순으로
// 추출하는지 검증한다.
func TestCollectShapes(t *testing.T) {
	root, err := parseTree([]byte(slideXML))
	if err != nil {
		t.Fatalf("parseTree: %v", err)
	}
	tree := root.findDeep("cSld")
	if tree == nil {
		t.Fatalf("cSld not found")
	}
	shapes := collectShapes(tree)
	if len(shapes) != 3 {
		t.Fatalf("expected 3 shapes, got %d", len(shapes))
	}

	// 좌표순 정렬(y -> x): 제목(top 10), 본문(top 100), 표(top 200)
	if shapes[0].Kind != ShapeTitle || strings.TrimSpace(shapes[0].Text) != "제목" {
		t.Errorf("shape[0] should be title '제목', got kind=%v text=%q", shapes[0].Kind, shapes[0].Text)
	}
	if shapes[1].Kind != ShapeText || strings.TrimSpace(shapes[1].Text) != "본문" {
		t.Errorf("shape[1] should be body '본문', got kind=%v text=%q", shapes[1].Kind, shapes[1].Text)
	}
	if shapes[2].Kind != ShapeTable {
		t.Fatalf("shape[2] should be table, got kind=%v", shapes[2].Kind)
	}
	if len(shapes[2].Rows) != 2 || len(shapes[2].Rows[0]) != 2 {
		t.Fatalf("table should be 2x2, got %dx%d", len(shapes[2].Rows), len(shapes[2].Rows[0]))
	}
	if shapes[2].Rows[0][1] != "B" || shapes[2].Rows[1][0] != "1" {
		t.Errorf("table cells incorrect: %v", shapes[2].Rows)
	}
}

// TestExtractShapeTitle 는 ph type=title 인 요소를 ShapeTitle 로 분류한다.
func TestExtractShapeTitle(t *testing.T) {
	root, err := parseTree([]byte(slideXML))
	if err != nil {
		t.Fatalf("parseTree: %v", err)
	}
	n := root.findDeep("sp")
	shape := extractShape(n)
	if shape == nil {
		t.Fatal("extractShape returned nil")
	}
	if shape.Kind != ShapeTitle {
		t.Fatalf("expected ShapeTitle, got %v", shape.Kind)
	}
}
