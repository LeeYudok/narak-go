package docx

import (
	"archive/zip"
	"encoding/xml"
	"path"
	"strconv"
	"strings"
)

type relTarget struct {
	Type       string
	Target     string
	TargetMode string
}

type parseCtx struct {
	rels        map[string]relTarget
	styles      map[string]int
	numbering   map[string]map[int]bool // numId -> ilvl -> ordered
	footnoteIDs map[string]bool
	endnoteIDs  map[string]bool
}

func resolveDocxTarget(basePath, target string) string {
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(path.Clean(target), "/")
	}
	return path.Clean(path.Join(path.Dir(basePath), target))
}

func parseRels(f *zip.File, basePath string) map[string]relTarget {
	out := make(map[string]relTarget)
	if f == nil {
		return out
	}
	rc, err := f.Open()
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
		id := attrVal(se, "Id")
		target := attrVal(se, "Target")
		mode := attrVal(se, "TargetMode")
		typ := attrVal(se, "Type")
		if id == "" || target == "" {
			continue
		}
		if !strings.EqualFold(mode, "External") {
			target = resolveDocxTarget(basePath, target)
		}
		out[id] = relTarget{
			Type:       typ,
			Target:     target,
			TargetMode: mode,
		}
	}
	return out
}

type styleInfo struct {
	name       string
	basedOn    string
	outlineLvl int // -1 if unset, 0..5 for heading 1..6
}

func parseStyles(f *zip.File) map[string]int {
	out := make(map[string]int)
	if f == nil {
		return out
	}
	rc, err := f.Open()
	if err != nil {
		return out
	}
	defer rc.Close()

	raw := make(map[string]styleInfo)
	dec := xml.NewDecoder(rc)
	var curID string
	var cur styleInfo
	inStyle := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "style":
				curID = attrVal(t, "styleId")
				cur = styleInfo{outlineLvl: -1}
				inStyle = curID != ""
			case "name":
				if inStyle {
					cur.name = attrVal(t, "val")
				}
			case "basedOn":
				if inStyle {
					cur.basedOn = attrVal(t, "val")
				}
			case "outlineLvl":
				if inStyle {
					if v, err := strconv.Atoi(attrVal(t, "val")); err == nil && v >= 0 && v <= 5 {
						cur.outlineLvl = v
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "style" && inStyle {
				raw[curID] = cur
				inStyle = false
			}
		}
	}

	var resolve func(id string, seen map[string]bool) int
	resolve = func(id string, seen map[string]bool) int {
		if id == "" || seen[id] {
			return 0
		}
		if lvl, ok := out[id]; ok {
			return lvl
		}
		seen[id] = true
		info, ok := raw[id]
		if !ok {
			return headingLevel(id)
		}
		lvl := 0
		if info.outlineLvl >= 0 {
			lvl = info.outlineLvl + 1
		}
		if lvl == 0 {
			lvl = headingLevel(id)
		}
		if lvl == 0 && info.name != "" {
			lvl = headingLevel(info.name)
		}
		if lvl == 0 && info.basedOn != "" {
			lvl = resolve(info.basedOn, seen)
		}
		out[id] = lvl
		return lvl
	}

	for id := range raw {
		resolve(id, make(map[string]bool))
	}
	return out
}

func parseNumbering(f *zip.File) map[string]map[int]bool {
	out := make(map[string]map[int]bool)
	if f == nil {
		return out
	}
	rc, err := f.Open()
	if err != nil {
		return out
	}
	defer rc.Close()

	abstracts := make(map[string]map[int]bool)
	numToAbstract := make(map[string]string)

	dec := xml.NewDecoder(rc)
	var curAbs, curNum string
	curLvl := -1
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "abstractNum":
				curAbs = attrVal(t, "abstractNumId")
				if curAbs != "" {
					abstracts[curAbs] = make(map[int]bool)
				}
			case "lvl":
				if curAbs != "" {
					curLvl = intVal(attrVal(t, "ilvl"))
				}
			case "numFmt":
				if curAbs != "" && curLvl >= 0 {
					v := strings.ToLower(attrVal(t, "val"))
					abstracts[curAbs][curLvl] = v != "" && v != "bullet" && v != "none"
				}
			case "num":
				curNum = attrVal(t, "numId")
			case "abstractNumId":
				if curNum != "" {
					numToAbstract[curNum] = attrVal(t, "val")
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "abstractNum":
				curAbs = ""
				curLvl = -1
			case "lvl":
				curLvl = -1
			case "num":
				curNum = ""
			}
		}
	}

	for numID, absID := range numToAbstract {
		if lvls, ok := abstracts[absID]; ok {
			out[numID] = lvls
		}
	}
	return out
}

func parseNotes(f *zip.File, tag string) []Note {
	if f == nil {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()

	var notes []Note
	dec := xml.NewDecoder(rc)
	var curID string
	var buf strings.Builder
	var paraBuf strings.Builder
	inNote := false
	skipNote := false
	inDel := 0

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case tag:
				curID = attrVal(t, "id")
				typ := attrVal(t, "type")
				idNum, err := strconv.Atoi(curID)
				skipNote = err != nil || idNum <= 0 || typ == "separator" || typ == "continuationSeparator"
				inNote = true
				buf.Reset()
				paraBuf.Reset()
				inDel = 0
			case "del":
				if inNote {
					inDel++
				}
			case "p":
				if inNote && !skipNote {
					paraBuf.Reset()
				}
			case "t":
				if inNote && !skipNote && inDel == 0 {
					var s string
					if err := dec.DecodeElement(&s, &t); err == nil {
						paraBuf.WriteString(s)
					}
				}
			case "tab":
				if inNote && !skipNote && inDel == 0 {
					paraBuf.WriteByte(' ')
				}
			case "br", "cr":
				if inNote && !skipNote && inDel == 0 {
					paraBuf.WriteByte(' ')
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "del":
				if inDel > 0 {
					inDel--
				}
			case "p":
				if inNote && !skipNote {
					if txt := strings.TrimSpace(paraBuf.String()); txt != "" {
						if buf.Len() > 0 {
							buf.WriteByte(' ')
						}
						buf.WriteString(txt)
					}
					paraBuf.Reset()
				}
			case tag:
				if inNote && !skipNote {
					if txt := strings.TrimSpace(buf.String()); txt != "" {
						notes = append(notes, Note{ID: curID, Text: txt})
					}
				}
				inNote = false
				skipNote = false
			}
		}
	}
	return notes
}

func parseComments(f *zip.File) []Comment {
	if f == nil {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()

	var comments []Comment
	dec := xml.NewDecoder(rc)
	var curAuthor string
	var buf strings.Builder
	var paraBuf strings.Builder
	inComment := false
	inDel := 0

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "comment":
				curAuthor = strings.TrimSpace(attrVal(t, "author"))
				inComment = true
				buf.Reset()
				paraBuf.Reset()
				inDel = 0
			case "del":
				if inComment {
					inDel++
				}
			case "p":
				if inComment {
					paraBuf.Reset()
				}
			case "t":
				if inComment && inDel == 0 {
					var s string
					if err := dec.DecodeElement(&s, &t); err == nil {
						paraBuf.WriteString(s)
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "del":
				if inDel > 0 {
					inDel--
				}
			case "p":
				if inComment {
					if txt := strings.TrimSpace(paraBuf.String()); txt != "" {
						if buf.Len() > 0 {
							buf.WriteByte(' ')
						}
						buf.WriteString(txt)
					}
					paraBuf.Reset()
				}
			case "comment":
				if inComment {
					if txt := strings.TrimSpace(buf.String()); txt != "" {
						comments = append(comments, Comment{Author: curAuthor, Text: txt})
					}
				}
				inComment = false
			}
		}
	}
	return comments
}

func parseHeaderFooterText(f *zip.File, ctx *parseCtx) string {
	blocks, err := parseBodyWithCtx(f, ctx)
	if err != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b.Para != nil {
			if txt := strings.TrimSpace(b.Para.Text); txt != "" {
				parts = append(parts, txt)
			}
		}
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				var cells []string
				for _, c := range row {
					if s := strings.TrimSpace(c); s != "" {
						cells = append(cells, s)
					}
				}
				if len(cells) > 0 {
					parts = append(parts, strings.Join(cells, " | "))
				}
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
