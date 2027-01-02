package narak

import (
	"fmt"

	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/hwp"
	"narak/internal/hwp3"
	"narak/internal/hwpx"
)

// TextReplacement replaces literal text within a paragraph.
type TextReplacement = docir.TextReplacement

// ReplaceText returns an edited HWP 5.x or HWPX document and its match counts.
// All requested replacements must match before any document is returned.
func ReplaceText(input []byte, changes []TextReplacement) ([]byte, []int, error) {
	editor, err := docir.NewTextEditor(changes)
	if err != nil {
		return nil, nil, err
	}
	format, err := readEditFormat(input)
	if err != nil {
		return nil, nil, err
	}
	if format == detect.FormatHWPX {
		result, err := hwpx.ReplaceText(input, editor)
		if err != nil {
			return nil, nil, err
		}
		matches, err := editor.Result()
		return result, matches, err
	}
	if format != detect.FormatHWP {
		return nil, nil, fmt.Errorf("narak: %s is read-only for text edits", format)
	}
	codec := hwp.Codec{}
	doc, err := codec.Decode(input)
	if err != nil {
		return nil, nil, err
	}
	editor.ReplaceDocument(doc)
	matches, err := editor.Result()
	if err != nil {
		return nil, nil, err
	}
	result, err := codec.Encode(doc)
	return result, matches, err
}

// ValidateHWP checks whether a HWP 3.0, HWP 5.x or HWPX document can be
// read. For HWPX it also checks package references and XML structure.
func ValidateHWP(input []byte) (string, error) {
	format, err := readEditFormat(input)
	if err != nil {
		return "", err
	}
	switch format {
	case detect.FormatHWP:
		_, err = (hwp.Codec{}).Decode(input)
	case detect.FormatHWP3:
		_, err = hwp3.Decode(input)
	case detect.FormatHWPX:
		if err = hwpx.ValidateStructure(input); err == nil {
			_, err = (hwpx.Codec{}).Decode(input)
		}
	}
	return format.String(), err
}

func readEditFormat(input []byte) (detect.Format, error) {
	probe := detect.ProbeBytes(input)
	if probe.Encrypted || probe.Format == detect.FormatDRM {
		return probe.Format, probe.Convertible("document")
	}
	switch probe.Format {
	case detect.FormatHWP, detect.FormatHWPX, detect.FormatHWP3:
		return probe.Format, nil
	default:
		return probe.Format, fmt.Errorf("narak: expected an HWP or HWPX document, got %s", probe.Format)
	}
}
