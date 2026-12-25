package xls

import (
	"encoding/binary"
	"fmt"
	"io"

	"narak/internal/xlsx/model"
)

// ParseErrorKind identifies invalid BIFF record data.
type ParseErrorKind uint8

const (
	TruncatedRecord ParseErrorKind = iota + 1
	InvalidSharedStringIndex
	InvalidMergeRange
)

// ParseError carries a BIFF parsing error through the workbook API.
type ParseError struct {
	Kind ParseErrorKind
	Err  error
}

func (e *ParseError) Error() string { return e.Err.Error() }
func (e *ParseError) Unwrap() error { return e.Err }

func (rec biffRecord) parseMergedCells(dst []model.MergeRange) ([]model.MergeRange, error) {
	const rangeSize = 8
	if len(rec.data) < 2 {
		return dst, &ParseError{Kind: TruncatedRecord, Err: io.ErrUnexpectedEOF}
	}
	count := int(binary.LittleEndian.Uint16(rec.data))
	if len(rec.data)-2 != count*rangeSize {
		return dst, &ParseError{Kind: InvalidMergeRange, Err: fmt.Errorf("xls: MERGEDCELLS count %d does not match its payload", count)}
	}
	for i := range count {
		data := rec.data[2+i*rangeSize:]
		r := model.MergeRange{
			R0: int(binary.LittleEndian.Uint16(data[0:2])),
			R1: int(binary.LittleEndian.Uint16(data[2:4])),
			C0: int(binary.LittleEndian.Uint16(data[4:6])),
			C1: int(binary.LittleEndian.Uint16(data[6:8])),
		}
		if r.R1 < r.R0 || r.C1 < r.C0 || r.C1 > 255 {
			return dst, &ParseError{Kind: InvalidMergeRange, Err: fmt.Errorf("xls: invalid MERGEDCELLS range %+v", r)}
		}
		dst = append(dst, r)
	}
	return dst, nil
}
