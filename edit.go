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

// Advanced form edit contract types re-exported from docir.
type (
	FormEditPlan    = docir.FormEditPlan
	LabelCellEdit   = docir.LabelCellEdit
	CheckboxEdit    = docir.CheckboxEdit
	TableRowEdit    = docir.TableRowEdit
	ImageInsertEdit = docir.ImageInsertEdit
	PageControlEdit = docir.PageControlEdit
	FormEditSummary = docir.FormEditSummary
	FormEditError   = docir.FormEditError
	FormEditErrKind = docir.FormEditErrKind
)

const (
	FormEditErrInvalid         = docir.FormEditErrInvalid
	FormEditErrNotFound        = docir.FormEditErrNotFound
	FormEditErrUnsafeRowDelete = docir.FormEditErrUnsafeRowDelete
)

// ApplyFormEdits applies text replacements, label-cell fills, checkbox toggles,
// table row edits, and inline image insertions to an HWP 5.x or HWPX document.
// For HWPX, untouched ZIP entries are copied byte-identically.
func ApplyFormEdits(input []byte, plan FormEditPlan) ([]byte, FormEditSummary, error) {
	var summary FormEditSummary
	if err := docir.ValidateFormEditPlan(plan); err != nil {
		return nil, summary, err
	}
	format, err := readEditFormat(input)
	if err != nil {
		return nil, summary, err
	}
	if format == detect.FormatHWPX {
		return hwpx.ApplyFormEdits(input, plan)
	}
	if format != detect.FormatHWP {
		return nil, summary, fmt.Errorf("narak: %s is read-only for form edits", format)
	}
	codec := hwp.Codec{}
	doc, err := codec.Decode(input)
	if err != nil {
		return nil, summary, err
	}
	summary, err = docir.ApplyFormEditsToDocument(doc, plan)
	if err != nil {
		return nil, summary, err
	}
	result, err := codec.Encode(doc)
	return result, summary, err
}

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

// ValidationReport separates automated structure checks from page-layout and
// Hancom Office review status.
type ValidationReport struct {
	Format         string
	StructureOK    bool
	StructureMsg   string
	Sections       int
	Paragraphs     int
	Tables         int
	EstimatedPages int
	LayoutIssues   []docir.LayoutIssue
	PageReview     string
	HancomCompat   string
}

// InspectHWP validates document structure for HWP 3.0, HWP 5.x, or HWPX input
// and returns a report that keeps page-layout and Hancom review explicitly
// separated from structural validity.
func InspectHWP(input []byte) (ValidationReport, error) {
	report := ValidationReport{
		PageReview:   "not_verified",
		HancomCompat: "not_verified",
	}
	format, err := readEditFormat(input)
	report.Format = format.String()
	if err != nil {
		return report, err
	}
	var doc *docir.Document
	switch format {
	case detect.FormatHWP:
		doc, err = (hwp.Codec{}).Decode(input)
		report.StructureMsg = "HWP 5.x binary decoded"
	case detect.FormatHWP3:
		doc, err = hwp3.Decode(input)
		report.StructureMsg = "HWP 3.0 document decoded"
	case detect.FormatHWPX:
		if err = hwpx.ValidateStructure(input); err == nil {
			doc, err = (hwpx.Codec{}).Decode(input)
		}
		report.StructureMsg = "HWPX package references, XML envelopes, and section content decoded"
	}
	if err != nil {
		report.StructureMsg = ""
		return report, err
	}
	report.StructureOK = true
	if doc != nil {
		report.Sections = len(doc.Sections)
		for _, sec := range doc.Sections {
			for _, blk := range sec.Blocks {
				if blk.Paragraph != nil {
					report.Paragraphs++
				}
				if blk.Table != nil {
					report.Tables++
				}
			}
		}
		layout := docir.AnalyzeLayout(doc)
		report.EstimatedPages = layout.EstimatedPages
		report.LayoutIssues = layout.Issues
	}
	return report, nil
}

// ValidateHWP checks whether a HWP 3.0, HWP 5.x or HWPX document can be
// read. For HWPX it also checks package references and XML structure.
func ValidateHWP(input []byte) (string, error) {
	report, err := InspectHWP(input)
	return report.Format, err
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
