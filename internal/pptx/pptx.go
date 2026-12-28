// Package pptx reads PowerPoint .pptx (OOXML presentation) files and renders
// their slides into Markdown. Only the standard library is used: the ZIP
// container is inspected with archive/zip and the slide XML with encoding/xml.
package pptx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"narak/internal/docir"
)

// Document 는 파싱된 PPTX 문서다. Order 는 발표 순서의 슬라이드 목록이다.
type Document struct {
	Slides []Slide
}

// Slide 는 하나의 슬라이드에 담긴 내용이다.
type Slide struct {
	Number int
	Shapes []Shape
	Notes  string
}

// Shape 종류를 나타낸다.
type ShapeKind int

const (
	ShapeText ShapeKind = iota
	ShapeTitle
	ShapeTable
	ShapePicture
)

// Shape 는 슬라이드의 한 요소(텍스트 상자, 제목, 표, 그림)다.
type Shape struct {
	Kind      ShapeKind
	Top       int64
	Left      int64
	Text      string
	Rows      [][]string
	AltText   string
	MediaPath string
	RelPath   string
}

// OpenFile 은 .pptx 파일을 열어 슬라이드 내용을 파싱해 Document 를 반환한다.
func OpenFile(srcPath string) (*Document, error) {
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return nil, fmt.Errorf("open pptx zip %s: %w", srcPath, err)
	}
	defer zr.Close()
	if err := docir.CheckZipLimits(&zr.Reader); err != nil {
		return nil, fmt.Errorf("open pptx zip %s: %w", srcPath, err)
	}

	slidePaths, err := slideOrder(&zr.Reader)
	if err != nil {
		return nil, err
	}

	doc := &Document{}
	for i, slidePath := range slidePaths {
		slide, err := parseSlideEntry(&zr.Reader, slidePath, i+1)
		if err != nil {
			return nil, fmt.Errorf("parse slide %s: %w", slidePath, err)
		}
		doc.Slides = append(doc.Slides, slide)
	}
	if len(doc.Slides) == 0 {
		return nil, fmt.Errorf("no slide found in %s", srcPath)
	}
	return doc, nil
}

// readZipEntry 는 ZIP 내부의 byte 내용을 반환한다. 없으면 오류.
func readZipEntry(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("zip entry %s not found", name)
}

// relationship 는 OOXML .rels 파일의 한 줄이다.
type relationship struct {
	ID         string
	Type       string
	Target     string
	TargetMode string
}

// resolveRelTarget resolves an OOXML relationship target relative to basePath.
func resolveRelTarget(basePath, target string) string {
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(path.Clean(target), "/")
	}
	return path.Clean(path.Join(path.Dir(basePath), target))
}

// parseRelationships 는 .rels XML 을 읽어 Id -> 관계 목록으로 반환한다.
func parseRelationships(zr *zip.Reader, relsPath string) ([]relationship, error) {
	data, err := readZipEntry(zr, relsPath)
	if err != nil {
		return nil, err
	}
	var rels []relationship
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local == "Relationship" {
			var r relationship
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "Id":
					r.ID = a.Value
				case "Type":
					r.Type = a.Value
				case "Target":
					r.Target = a.Value
				case "TargetMode":
					r.TargetMode = a.Value
				}
			}
			rels = append(rels, r)
		}
	}
	return rels, nil
}

// slideOrder 는 presentation.xml 의 sldId 목록과 관계를 풀어 슬라이드
// 파일 경로를 발표 순서대로 반환한다. 관계 해석이 안 되면 slides/ 의
// 파일을 이름순 정렬해 대체한다.
func slideOrder(zr *zip.Reader) ([]string, error) {
	pres, err := readZipEntry(zr, "ppt/presentation.xml")
	if err != nil {
		return nil, fmt.Errorf("read presentation.xml: %w", err)
	}
	rels, _ := parseRelationships(zr, "ppt/_rels/presentation.xml.rels")

	dec := xml.NewDecoder(strings.NewReader(string(pres)))
	var rids []string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local == "sldId" {
			for _, a := range se.Attr {
				if a.Name.Local == "id" {
					rids = append(rids, a.Value)
				}
			}
		}
	}

	relByID := map[string]relationship{}
	for _, r := range rels {
		relByID[r.ID] = r
	}

	var slidePaths []string
	for _, rid := range rids {
		if rel, ok := relByID[rid]; ok {
			slidePaths = append(slidePaths, resolveRelTarget("ppt/presentation.xml", rel.Target))
		}
	}
	if len(slidePaths) == 0 {
		for _, f := range zr.File {
			if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
				slidePaths = append(slidePaths, f.Name)
			}
		}
		sort.Strings(slidePaths)
	}
	return slidePaths, nil
}
