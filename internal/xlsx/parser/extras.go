package parser

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"narak/internal/docir"
	"narak/internal/xlsx/model"
)

type relEntry struct {
	ID         string
	Type       string
	Target     string
	TargetMode string
}

func parseRelsFull(zr *zip.ReadCloser, relsPath string) map[string]relEntry {
	out := make(map[string]relEntry)
	zf, ok := findEntry(zr, relsPath)
	if !ok {
		return out
	}
	rc, err := zf.Open()
	if err != nil {
		return out
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		var r relEntry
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
		if r.ID != "" {
			out[r.ID] = r
		}
	}
	return out
}

func resolveZipTarget(basePath, target string) string {
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(path.Clean(target), "/")
	}
	return path.Clean(path.Join(path.Dir(basePath), target))
}

func applySheetHyperlinks(zf *zip.File, sh *model.Sheet, rels map[string]relEntry) {
	if len(rels) == 0 {
		return
	}
	rc, err := zf.Open()
	if err != nil {
		return
	}
	defer rc.Close()

	type hlink struct {
		r0, c0, r1, c1 int
		url            string
	}
	var links []hlink
	dec := xml.NewDecoder(rc)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "hyperlink" {
			continue
		}
		var ref, rid string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "ref":
				ref = a.Value
			case "id":
				rid = a.Value
			}
		}
		if ref == "" || rid == "" {
			continue
		}
		rel, ok := rels[rid]
		if !ok || !strings.EqualFold(rel.TargetMode, "External") || strings.TrimSpace(rel.Target) == "" {
			continue
		}
		var r0, c0, r1, c1 int
		if strings.Contains(ref, ":") {
			var valid bool
			r0, c0, r1, c1, valid = parseRefRange(ref)
			if !valid {
				continue
			}
		} else {
			r0, c0 = parseCellCoord(ref)
			if r0 < 0 || c0 < 0 {
				continue
			}
			r1, c1 = r0, c0
		}
		links = append(links, hlink{r0: r0, c0: c0, r1: r1, c1: c1, url: strings.TrimSpace(rel.Target)})
	}
	if len(links) == 0 {
		return
	}

	for ri := range sh.Rows {
		for ci := range sh.Rows[ri] {
			col := sh.Rows[ri][ci].Col
			for _, lk := range links {
				if ri >= lk.r0 && ri <= lk.r1 && col >= lk.c0 && col <= lk.c1 {
					txt := strings.TrimSpace(sh.Rows[ri][ci].Text)
					if txt == "" {
						sh.Rows[ri][ci].Text = "[" + lk.url + "](" + docir.URLTarget(lk.url) + ")"
					} else if !strings.Contains(txt, "]("+docir.URLTarget(lk.url)+")") {
						sh.Rows[ri][ci].Text = "[" + txt + "](" + docir.URLTarget(lk.url) + ")"
					}
					break
				}
			}
		}
	}
}

func parseCellCoord(ref string) (row, col int) {
	col = cellToCol(ref) - 1
	if col < 0 {
		return -1, -1
	}
	i := 0
	for i < len(ref) && ((ref[i] >= 'A' && ref[i] <= 'Z') || (ref[i] >= 'a' && ref[i] <= 'z')) {
		i++
	}
	r := atoi(ref[i:])
	if r <= 0 {
		return -1, -1
	}
	return r - 1, col
}

func parseSheetComments(zr *zip.ReadCloser, sheetEntry string, rels map[string]relEntry) []model.Comment {
	var commentPaths []string
	for _, rel := range rels {
		if strings.Contains(rel.Type, "comments") && !strings.EqualFold(rel.TargetMode, "External") {
			commentPaths = append(commentPaths, resolveZipTarget(sheetEntry, rel.Target))
		}
	}
	sort.Strings(commentPaths)

	var out []model.Comment
	for _, cp := range commentPaths {
		zf, ok := findEntry(zr, cp)
		if !ok {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			continue
		}
		out = append(out, decodeCommentsXML(rc)...)
		_ = rc.Close()
	}
	return out
}

func decodeCommentsXML(rc io.Reader) []model.Comment {
	dec := xml.NewDecoder(rc)
	var authors []string
	var out []model.Comment
	inComment := false
	inRPh := 0
	curRef := ""
	curAuthorID := -1
	var textBuf strings.Builder

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "author":
				var s string
				if err := dec.DecodeElement(&s, &t); err == nil {
					authors = append(authors, strings.TrimSpace(s))
				}
			case "comment":
				inComment = true
				inRPh = 0
				textBuf.Reset()
				curRef = ""
				curAuthorID = -1
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "ref":
						curRef = strings.TrimSpace(a.Value)
					case "authorId":
						curAuthorID = atoi(a.Value)
					}
				}
			case "rPh":
				if inComment {
					inRPh++
				}
			case "t":
				if inComment && inRPh == 0 {
					var s string
					if err := dec.DecodeElement(&s, &t); err == nil {
						textBuf.WriteString(s)
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "rPh":
				if inRPh > 0 {
					inRPh--
				}
			case "comment":
				if inComment {
					txt := strings.TrimSpace(textBuf.String())
					if txt != "" {
						author := ""
						if curAuthorID >= 0 && curAuthorID < len(authors) {
							author = authors[curAuthorID]
						}
						out = append(out, model.Comment{Ref: curRef, Author: author, Text: txt})
					}
					inComment = false
				}
			}
		}
	}
	return out
}

func parseSheetCharts(zr *zip.ReadCloser, sheetEntry string) []model.Chart {
	drawingPath := drawingForSheet(zr, sheetEntry)
	if drawingPath == "" {
		return nil
	}
	rels := parseRelsFull(zr, drawingRelsPath(drawingPath))
	var chartPaths []string
	for _, rel := range rels {
		if strings.Contains(rel.Type, "chart") && !strings.EqualFold(rel.TargetMode, "External") {
			chartPaths = append(chartPaths, resolveZipTarget(drawingPath, rel.Target))
		}
	}
	sort.Strings(chartPaths)

	var charts []model.Chart
	for _, cp := range chartPaths {
		zf, ok := findEntry(zr, cp)
		if !ok {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			continue
		}
		if ch, ok := decodeChartXML(rc); ok {
			charts = append(charts, ch)
		}
		_ = rc.Close()
	}
	return charts
}

type chartSeries struct {
	name string
	vals []string
}

func decodeChartXML(rc io.Reader) (model.Chart, bool) {
	dec := xml.NewDecoder(rc)
	var title strings.Builder
	var categories []string
	var allSeries []chartSeries

	var stack []string
	inTitle := false
	inSer := false
	inTx := false
	inCat := false
	inVal := false
	curIdx := -1
	var curSer chartSeries
	var curCat, curVal map[int]string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			stack = append(stack, name)
			switch name {
			case "title":
				if !inSer {
					inTitle = true
				}
			case "ser":
				inSer = true
				curSer = chartSeries{}
				curCat = make(map[int]string)
				curVal = make(map[int]string)
			case "tx":
				if inSer {
					inTx = true
				}
			case "cat":
				if inSer {
					inCat = true
				}
			case "val":
				if inSer {
					inVal = true
				}
			case "pt":
				curIdx = -1
				for _, a := range t.Attr {
					if a.Name.Local == "idx" {
						curIdx = atoi(a.Value)
					}
				}
			case "t":
				if inTitle {
					var s string
					if err := dec.DecodeElement(&s, &t); err == nil {
						title.WriteString(s)
					}
					stack = stack[:len(stack)-1]
				}
			case "v":
				var s string
				if err := dec.DecodeElement(&s, &t); err == nil {
					s = strings.TrimSpace(s)
					if inSer && inTx && curSer.name == "" && s != "" {
						curSer.name = s
					} else if inSer && inCat && curIdx >= 0 {
						curCat[curIdx] = s
					} else if inSer && inVal && curIdx >= 0 {
						curVal[curIdx] = s
					}
				}
				stack = stack[:len(stack)-1]
			}
		case xml.EndElement:
			name := t.Name.Local
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			switch name {
			case "title":
				inTitle = false
			case "tx":
				inTx = false
			case "cat":
				inCat = false
			case "val":
				inVal = false
			case "ser":
				if inSer {
					if curSer.name == "" {
						curSer.name = "Series " + strconv.Itoa(len(allSeries)+1)
					}
					if len(categories) == 0 && len(curCat) > 0 {
						categories = mapToIndexedSlice(curCat)
					}
					curSer.vals = mapToIndexedSlice(curVal)
					allSeries = append(allSeries, curSer)
					inSer = false
				}
			}
		}
	}

	rowCount := len(categories)
	for _, s := range allSeries {
		if len(s.vals) > rowCount {
			rowCount = len(s.vals)
		}
	}
	ch := model.Chart{Title: strings.TrimSpace(title.String())}
	if rowCount > 0 && len(allSeries) > 0 {
		header := make([]string, 0, len(allSeries)+1)
		header = append(header, "Category")
		for _, s := range allSeries {
			header = append(header, s.name)
		}
		ch.Rows = append(ch.Rows, header)
		for i := 0; i < rowCount; i++ {
			row := make([]string, 0, len(allSeries)+1)
			cat := strconv.Itoa(i + 1)
			if i < len(categories) && categories[i] != "" {
				cat = categories[i]
			}
			row = append(row, cat)
			for _, s := range allSeries {
				v := ""
				if i < len(s.vals) {
					v = s.vals[i]
				}
				row = append(row, v)
			}
			ch.Rows = append(ch.Rows, row)
		}
	}
	return ch, ch.Title != "" || len(ch.Rows) > 0
}

func mapToIndexedSlice(m map[int]string) []string {
	maxIdx := -1
	for k := range m {
		if k > maxIdx {
			maxIdx = k
		}
	}
	if maxIdx < 0 {
		return nil
	}
	out := make([]string, maxIdx+1)
	for k, v := range m {
		if k >= 0 {
			out[k] = v
		}
	}
	return out
}
