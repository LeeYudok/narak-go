package narak

import (
	"fmt"
	"os"

	"narak/internal/docir"
)

// Document composition contract types and constants re-exported from docir.
type (
	DocPreset      = docir.DocPreset
	ComposeSpec    = docir.ComposeSpec
	PageSpec       = docir.PageSpec
	OfficialMeta   = docir.OfficialMeta
	PressMeta      = docir.PressMeta
	MinutesMeta    = docir.MinutesMeta
	BriefingMeta   = docir.BriefingMeta
	NoticeMeta     = docir.NoticeMeta
	ComposeImage   = docir.ComposeImage
	CoverSpec      = docir.CoverSpec
	KeyValue       = docir.KeyValue
	ComposeSection = docir.ComposeSection
	ComposeBlock   = docir.ComposeBlock
	ComposeTable   = docir.ComposeTable
	ComposeCell    = docir.ComposeCell
	ComposeError   = docir.ComposeError
	ComposeErrKind = docir.ComposeErrKind
)

const (
	PresetOfficial = docir.PresetOfficial
	PresetSummary  = docir.PresetSummary
	PresetPlan     = docir.PresetPlan
	PresetPress    = docir.PresetPress
	PresetMinutes  = docir.PresetMinutes
	PresetGaejosik = docir.PresetGaejosik
	PresetBriefing = docir.PresetBriefing
	PresetNotice   = docir.PresetNotice

	ComposeErrInvalidPreset   = docir.ComposeErrInvalidPreset
	ComposeErrMissingRequired = docir.ComposeErrMissingRequired
	ComposeErrInvalidLayout   = docir.ComposeErrInvalidLayout
	ComposeErrInvalidBlock    = docir.ComposeErrInvalidBlock
	ComposeErrInvalidTable    = docir.ComposeErrInvalidTable
)

// Compose builds a normalized Document from a preset composition contract.
func Compose(spec ComposeSpec) (*Document, error) {
	return docir.Compose(spec)
}

// WriteComposed composes spec into dst's format and validates HWP/HWPX output
// structure before writing the file.
func WriteComposed(dst string, spec ComposeSpec) error {
	doc, err := Compose(spec)
	if err != nil {
		return err
	}
	codec, err := CodecFor(dst)
	if err != nil {
		return err
	}
	data, err := codec.Encode(doc)
	if err != nil {
		return err
	}
	if isHWPOutput(dst) {
		if _, err := ValidateHWP(data); err != nil {
			return fmt.Errorf("narak: composed output failed structure check: %w", err)
		}
	}
	return os.WriteFile(dst, data, 0o644)
}
