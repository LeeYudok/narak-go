package hwp

import (
	"encoding/binary"
	"fmt"
)

// Record tag IDs from the specification (표 57 and 표 7). HWPTAG_BEGIN is 0x10.
const (
	tagBegin uint16 = 0x10

	TagDocumentProperties  = tagBegin + 0
	TagIDMappings          = tagBegin + 1
	TagBinData             = tagBegin + 2
	TagFaceName            = tagBegin + 3
	TagBorderFill          = tagBegin + 4
	TagCharShape           = tagBegin + 5
	TagTabDef              = tagBegin + 6
	TagNumbering           = tagBegin + 7
	TagBullet              = tagBegin + 8
	TagParaShape           = tagBegin + 9
	TagStyle               = tagBegin + 10
	TagDocData             = tagBegin + 11
	TagDistributeDocData   = tagBegin + 12
	TagCompatibleDocument  = tagBegin + 14
	TagLayoutCompatibility = tagBegin + 15
	TagTrackChange         = tagBegin + 16
	TagMemoShape           = tagBegin + 76
	TagForbiddenChar       = tagBegin + 78
	TagTrackChangeAuthor   = tagBegin + 80

	TagParaHeader     = tagBegin + 50
	TagParaText       = tagBegin + 51
	TagParaCharShape  = tagBegin + 52
	TagParaLineSeg    = tagBegin + 53
	TagParaRangeTag   = tagBegin + 54
	TagCtrlHeader     = tagBegin + 55
	TagListHeader     = tagBegin + 56
	TagPageDef        = tagBegin + 57
	TagFootnoteShape  = tagBegin + 58
	TagPageBorderFill = tagBegin + 59
	TagShapeComponent = tagBegin + 60
	TagTable          = tagBegin + 61
	TagShapeLine      = tagBegin + 62
	TagShapeRectangle = tagBegin + 63
	TagShapeEllipse   = tagBegin + 64
	TagShapeArc       = tagBegin + 65
	TagShapePolygon   = tagBegin + 66
	TagShapeCurve     = tagBegin + 67
	TagShapeOLE       = tagBegin + 68
	TagShapePicture   = tagBegin + 69
	TagShapeContainer = tagBegin + 70
	TagCtrlData       = tagBegin + 71
	TagEqEdit         = tagBegin + 72
	TagShapeTextArt   = tagBegin + 74
	TagFormObject     = tagBegin + 75
	TagMemoList       = tagBegin + 77
	TagChartData      = tagBegin + 79
	TagVideoData      = tagBegin + 82
	TagShapeUnknown   = tagBegin + 99
)

var tagNames = map[uint16]string{
	TagDocumentProperties: "DOCUMENT_PROPERTIES", TagIDMappings: "ID_MAPPINGS", TagBinData: "BIN_DATA",
	TagFaceName: "FACE_NAME", TagBorderFill: "BORDER_FILL", TagCharShape: "CHAR_SHAPE", TagTabDef: "TAB_DEF",
	TagNumbering: "NUMBERING", TagBullet: "BULLET", TagParaShape: "PARA_SHAPE", TagStyle: "STYLE",
	TagDocData: "DOC_DATA", TagDistributeDocData: "DISTRIBUTE_DOC_DATA", TagCompatibleDocument: "COMPATIBLE_DOCUMENT",
	TagLayoutCompatibility: "LAYOUT_COMPATIBILITY", TagTrackChange: "TRACKCHANGE", TagMemoShape: "MEMO_SHAPE",
	TagForbiddenChar: "FORBIDDEN_CHAR", TagTrackChangeAuthor: "TRACK_CHANGE_AUTHOR",
	TagParaHeader: "PARA_HEADER", TagParaText: "PARA_TEXT", TagParaCharShape: "PARA_CHAR_SHAPE",
	TagParaLineSeg: "PARA_LINE_SEG", TagParaRangeTag: "PARA_RANGE_TAG", TagCtrlHeader: "CTRL_HEADER",
	TagListHeader: "LIST_HEADER", TagPageDef: "PAGE_DEF", TagFootnoteShape: "FOOTNOTE_SHAPE",
	TagPageBorderFill: "PAGE_BORDER_FILL", TagShapeComponent: "SHAPE_COMPONENT", TagTable: "TABLE",
	TagShapeLine: "SHAPE_COMPONENT_LINE", TagShapeRectangle: "SHAPE_COMPONENT_RECTANGLE",
	TagShapeEllipse: "SHAPE_COMPONENT_ELLIPSE", TagShapeArc: "SHAPE_COMPONENT_ARC",
	TagShapePolygon: "SHAPE_COMPONENT_POLYGON", TagShapeCurve: "SHAPE_COMPONENT_CURVE",
	TagShapeOLE: "SHAPE_COMPONENT_OLE", TagShapePicture: "SHAPE_COMPONENT_PICTURE",
	TagShapeContainer: "SHAPE_COMPONENT_CONTAINER", TagCtrlData: "CTRL_DATA", TagEqEdit: "EQEDIT",
	TagShapeTextArt: "SHAPE_COMPONENT_TEXTART", TagFormObject: "FORM_OBJECT", TagMemoList: "MEMO_LIST",
	TagChartData: "CHART_DATA", TagVideoData: "VIDEO_DATA", TagShapeUnknown: "SHAPE_COMPONENT_UNKNOWN",
}

// TagName returns the HWPTAG_ name of a tag, or "TAG_0x.." for unknown ones.
func TagName(tag uint16) string {
	if n, ok := tagNames[tag]; ok {
		return n
	}
	return fmt.Sprintf("TAG_0x%03X", tag)
}

// Record is one record of a DocInfo or BodyText stream (spec §4.1): a 32-bit
// header of TagID(10) | Level(10) | Size(12), then Size bytes of payload.
// Records whose Level is one deeper than the preceding record are its
// children; ReadRecords assembles that into Children.
type Record struct {
	Tag      uint16
	Level    uint16
	Data     []byte
	Children []*Record
}

// Name returns the record's tag name.
func (r *Record) Name() string { return TagName(r.Tag) }

// Find returns the first direct child with the given tag, or nil.
func (r *Record) Find(tag uint16) *Record {
	for _, c := range r.Children {
		if c.Tag == tag {
			return c
		}
	}
	return nil
}

// ReadRecords parses a decompressed record stream into a tree, using the
// 10-bit Level field as depth. A Size of 0xFFF means the real size follows
// the header as a further 32-bit little-endian value (spec 그림 46).
// Data slices alias b.
func ReadRecords(b []byte) ([]*Record, error) {
	var roots, stack []*Record
	for off := 0; off < len(b); {
		if len(b)-off < 4 {
			return nil, fmt.Errorf("hwprec: %d stray bytes after last record", len(b)-off)
		}
		h := binary.LittleEndian.Uint32(b[off:])
		off += 4
		size := int(h >> 20)
		if size == 0xFFF {
			if len(b)-off < 4 {
				return nil, fmt.Errorf("hwprec: truncated extended size at %d", off)
			}
			size = int(binary.LittleEndian.Uint32(b[off:]))
			off += 4
		}
		if size < 0 || size > len(b)-off {
			return nil, fmt.Errorf("hwprec: record at %d claims %d bytes, %d remain", off-4, size, len(b)-off)
		}
		r := &Record{Tag: uint16(h & 0x3FF), Level: uint16(h >> 10 & 0x3FF), Data: b[off : off+size : off+size]}
		off += size
		for len(stack) > 0 && stack[len(stack)-1].Level >= r.Level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, r)
		} else {
			p := stack[len(stack)-1]
			p.Children = append(p.Children, r)
		}
		stack = append(stack, r)
	}
	return roots, nil
}

// Walk calls fn for every record in depth-first order.
func Walk(recs []*Record, fn func(*Record)) {
	for _, r := range recs {
		fn(r)
		Walk(r.Children, fn)
	}
}
