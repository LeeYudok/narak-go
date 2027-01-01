package ppt

import (
	"encoding/binary"
	"fmt"
	"io"
	"strconv"
	"strings"

	"narak/internal/xls/cfb"
)

// Slide represents one structured slide extracted from an MS-PPT deck.
type Slide struct {
	Number int
	Title  string
	Blocks []string
	Notes  string
}

func (r record) instance() uint16 {
	return binary.LittleEndian.Uint16(r.header[0:2]) >> 4
}

// ExtractMarkdown parses an MS-PPT file into structured per-slide Markdown
// (slide comments, titles, body paragraphs/bullets, and speaker notes).
// When the deck has no SlideListWithText/Slide records (e.g. minimal synthetic
// streams), it falls back to ExtractText.
func ExtractMarkdown(r io.ReaderAt, size int64) (string, error) {
	cr, err := cfb.Open(r, size)
	if err != nil {
		return "", fmt.Errorf("ppt: open cfb: %w", err)
	}
	curr, doc := getCurrentUserAndPPTDoc(cr)
	if err := isValidPPT(curr, doc); err != nil {
		return "", err
	}

	pptRa := bytesToReaderAt(doc)
	persistOffsets, live, err := getUserEditAtomsData(curr, pptRa)
	if err != nil {
		return "", err
	}
	persistDirEntries, err := getPersistDirectoryEntries(pptRa, persistOffsets)
	if err != nil {
		return "", err
	}

	docCont, err := readRecord(pptRa, persistDirEntries[live.longAt(userPersistIDRefOffset)], recordTypeDocument)
	if err != nil {
		return ExtractText(r, size)
	}

	slides := extractStructuredSlides(docCont, pptRa, persistDirEntries)
	if len(slides) == 0 {
		return ExtractText(r, size)
	}
	return renderSlidesMarkdown(slides), nil
}

type slideMeta struct {
	persistID uint32
	slideID   uint32
	notesID   uint32
	title     string
	blocks    []string
	// outline counts the lines taken from the document's outline. Some writers
	// repeat that text in the slide's shapes.
	outline map[string]int
	notes   string
}

// addOutline adds text that the document keeps outside the slide.
func (s *slideMeta) addOutline(textType uint32, raw string) {
	for _, line := range splitPPTParagraphs(raw) {
		s.outline[line]++
		s.addLine(textType, line)
	}
}

// addShape adds text of a shape on the slide, unless the outline had it.
func (s *slideMeta) addShape(textType uint32, raw string) {
	for _, line := range splitPPTParagraphs(raw) {
		if s.outline[line] > 0 {
			s.outline[line]--
			continue
		}
		s.addLine(textType, line)
	}
}

func (s *slideMeta) addLine(textType uint32, line string) {
	if (textType == 0 || textType == 6) && s.title == "" {
		s.title = line
		return
	}
	s.blocks = append(s.blocks, line)
}

func extractStructuredSlides(docCont record, pptRa io.ReaderAt, persist map[uint32]int64) []Slide {
	var metas []*slideMeta
	bySlideID := make(map[uint32]*slideMeta)
	notesBySlideID := make(map[uint32][]string)

	// 1) Walk DocumentContainer for SlideListWithText (instance 0=slides, 2=notes)
	walkChildren(docCont, func(sub record) {
		if sub.typ() != recordTypeSlideListWithText {
			return
		}
		inst := sub.instance()
		if inst == 0 {
			var cur *slideMeta
			curTextType := uint32(4)
			walkChildren(sub, func(child record) {
				switch child.typ() {
				case recordTypeSlidePersistAtom:
					if len(child.data) >= 16 {
						pid := binary.LittleEndian.Uint32(child.data[0:4])
						sid := binary.LittleEndian.Uint32(child.data[12:16])
						cur = &slideMeta{persistID: pid, slideID: sid, outline: make(map[string]int)}
						metas = append(metas, cur)
						if sid != 0 {
							bySlideID[sid] = cur
						}
						curTextType = 4
					}
				case recordTypeTextHeaderAtom:
					if len(child.data) >= 4 {
						curTextType = binary.LittleEndian.Uint32(child.data[0:4])
					}
				case recordTypeTextCharsAtom:
					if cur != nil {
						cur.addOutline(curTextType, decodeTextChars(child.data))
					}
				case recordTypeTextBytesAtom:
					if cur != nil {
						cur.addOutline(curTextType, decodeTextBytes(child.data))
					}
				}
			})
		}
	})

	// 2) For each slide, read its Slide container (0x03EE) for notesIDRef & shape text
	for _, m := range metas {
		off, ok := persist[m.persistID]
		if !ok {
			continue
		}
		slideRec, err := readRecord(pptRa, off, recordTypeSlide)
		if err != nil {
			continue
		}
		collectSlideRecord(slideRec, m)
	}

	// 3) Scan persist directory for Notes containers (0x03F0) and link by NotesAtom.slideIDRef
	seenOff := make(map[int64]bool)
	for id := uint32(1); id <= uint32(len(persist)); id++ {
		off, ok := persist[id]
		if !ok || seenOff[off] {
			continue
		}
		seenOff[off] = true
		rec, err := readRecord(pptRa, off, recordTypeNotes)
		if err != nil {
			continue
		}
		slideIDRef, lines := collectNotesRecord(rec)
		if slideIDRef != 0 && len(lines) > 0 {
			notesBySlideID[slideIDRef] = append(notesBySlideID[slideIDRef], lines...)
		}
	}

	slides := make([]Slide, 0, len(metas))
	for i, m := range metas {
		var noteLines []string
		if nl := notesBySlideID[m.slideID]; len(nl) > 0 {
			noteLines = nl
		}
		notes := strings.Join(dedupeStrings(noteLines), "\n")
		if m.title == "" && len(m.blocks) == 0 && notes == "" {
			continue
		}
		slides = append(slides, Slide{
			Number: i + 1,
			Title:  m.title,
			Blocks: m.blocks,
			Notes:  notes,
		})
	}
	return slides
}

func collectSlideRecord(rec record, m *slideMeta) {
	curTextType := uint32(4)
	var walk func(c record)
	walk = func(c record) {
		walkChildren(c, func(sub record) {
			switch sub.typ() {
			case recordTypeSlideAtom:
				if len(sub.data) >= 20 {
					m.notesID = binary.LittleEndian.Uint32(sub.data[16:20])
				}
			case recordTypeTextHeaderAtom:
				if len(sub.data) >= 4 {
					curTextType = binary.LittleEndian.Uint32(sub.data[0:4])
				}
			case recordTypeTextCharsAtom:
				m.addShape(curTextType, decodeTextChars(sub.data))
			case recordTypeTextBytesAtom:
				m.addShape(curTextType, decodeTextBytes(sub.data))
			default:
				if isContainerData(sub.data) {
					walk(sub)
				}
			}
		})
	}
	walk(rec)
}

func collectNotesRecord(rec record) (uint32, []string) {
	var slideIDRef uint32
	var lines []string
	var walk func(c record)
	walk = func(c record) {
		walkChildren(c, func(sub record) {
			switch sub.typ() {
			case recordTypeNotesAtom:
				if len(sub.data) >= 4 {
					slideIDRef = binary.LittleEndian.Uint32(sub.data[0:4])
				}
			case recordTypeTextCharsAtom:
				lines = append(lines, splitPPTParagraphs(decodeTextChars(sub.data))...)
			case recordTypeTextBytesAtom:
				lines = append(lines, splitPPTParagraphs(decodeTextBytes(sub.data))...)
			default:
				if isContainerData(sub.data) {
					walk(sub)
				}
			}
		})
	}
	walk(rec)
	return slideIDRef, lines
}

func walkChildren(c record, fn func(sub record)) {
	off := 0
	for off+headerSize <= len(c.data) {
		ln := int(binary.LittleEndian.Uint32(c.data[off+4 : off+8]))
		if ln < 0 || off+headerSize+ln > len(c.data) {
			return
		}
		sub, err := readRecord(c, int64(off), recordTypeUnspecified)
		if err != nil {
			return
		}
		fn(sub)
		off += headerSize + ln
	}
}

func splitPPTParagraphs(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\x0b", "\n")
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func renderSlidesMarkdown(slides []Slide) string {
	var b strings.Builder
	for i, s := range slides {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("<!-- Slide " + strconv.Itoa(s.Number) + " -->\n")
		if s.Title != "" {
			b.WriteString("# " + s.Title + "\n")
		}
		for _, blk := range s.Blocks {
			b.WriteString(blk + "\n")
		}
		if s.Notes != "" {
			b.WriteString("\n### Notes\n" + s.Notes + "\n")
		}
	}
	return b.String()
}
