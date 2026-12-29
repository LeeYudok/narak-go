package ppt

import (
	"encoding/binary"
	"errors"
	"io"
)

// headerSize 는 MS-PPT 레코드 헤더의 바이트 크기다 ([MS-PPT] 2.13.24).
const headerSize = 8

// recordType 은 MS-PPT 의 레코드 종류다 ([MS-PPT] 2.13.24 RecordType).
type recordType uint16

const (
	recordTypeUnspecified              recordType = 0
	recordTypeDocument                 recordType = 0x03E8
	recordTypeSlide                    recordType = 0x03EE
	recordTypeSlideAtom                recordType = 0x03EF
	recordTypeNotes                    recordType = 0x03F0
	recordTypeNotesAtom                recordType = 0x03F1
	recordTypeEnvironment              recordType = 0x03F2
	recordTypeSlidePersistAtom         recordType = 0x03F3
	recordTypeSlideShowSlideInfoAtom   recordType = 0x03F9
	recordTypeExternalObjectList       recordType = 0x0409
	recordTypeDrawingGroup             recordType = 0x040B
	recordTypeDrawing                  recordType = 0x040C
	recordTypeList                     recordType = 0x07D0
	recordTypeSoundCollection          recordType = 0x07E4
	recordTypeTextHeaderAtom           recordType = 0x0F9F
	recordTypeTextCharsAtom            recordType = 0x0FA0
	recordTypeStyleTextPropAtom        recordType = 0x0FA1
	recordTypeTextBytesAtom            recordType = 0x0FA8
	recordTypeHeadersFooters           recordType = 0x0FD9
	recordTypeSlideListWithText        recordType = 0x0FF0
	recordTypeUserEditAtom             recordType = 0x0FF5
	recordTypePersistDirectoryAtom     recordType = 0x1772
	recordTypeRoundTripSlideSyncInfo12 recordType = 0x3714
)

// lowerPart 는 레코드 종류의 하위 바이트를 돌려준다.
func (r recordType) lowerPart() byte {
	return byte(r & 0xFF)
}

var errMismatchRecordType = errors.New("ppt: mismatch record type")

// errRecordTooLong 는 레코드 헤더가 밝힌 길이가 남은 스트림보다 길 때 돌려준다.
// 손상되거나 암호화된 스트림의 길이 필드를 믿고 수 GB를 할당하지 않기 위한 검사다.
var errRecordTooLong = errors.New("ppt: record length exceeds stream")

// record 는 하나의 MS-PPT 레코드로, 8바이트 헤더와 데이터로 이루어진다.
type record struct {
	header [headerSize]byte
	data   []byte
}

// typ 는 레코드 헤더에서 레코드 종류를 읽어 반환한다.
func (r record) typ() recordType {
	return recordType(binary.LittleEndian.Uint16(r.header[2:4]))
}

// length 는 레코드 데이터의 길이를 반환한다.
func (r record) length() uint32 {
	return binary.LittleEndian.Uint32(r.header[4:8])
}

// longAt 은 레코드 데이터의 offset 위치에서 4바이트 little-endian 값을 읽는다.
func (r record) longAt(offset int) uint32 {
	return binary.LittleEndian.Uint32(r.data[offset:])
}

// readRecord 는 주어진 오프셋에서 레코드 헤더와 데이터를 읽는다.
// wantedType 이 recordTypeUnspecified 가 아니면 종류가 일치하는지 확인한다.
func readRecord(f io.ReaderAt, offset int64, wantedType recordType) (record, error) {
	r, err := readRecordHeaderOnly(f, offset, wantedType)
	if err != nil {
		return record{}, err
	}
	n := int64(r.length())
	if n > 0 {
		// 할당하기 전에 레코드 끝 바이트가 실제로 있는지 확인한다.
		var last [1]byte
		if _, err := f.ReadAt(last[:], offset+headerSize+n-1); err != nil {
			return record{}, errRecordTooLong
		}
	}
	r.data = make([]byte, n)
	if _, err := f.ReadAt(r.data, offset+headerSize); err != nil {
		return record{}, err
	}
	return r, nil
}

// readRecordHeaderOnly 는 오프셋에서 레코드 헤더 8바이트만 읽는다.
func readRecordHeaderOnly(f io.ReaderAt, offset int64, wantedType recordType) (record, error) {
	var r record
	if _, err := f.ReadAt(r.header[:], offset); err != nil {
		return record{}, err
	}
	if wantedType != recordTypeUnspecified && r.typ() != wantedType {
		return record{}, errMismatchRecordType
	}
	return r, nil
}

// ReadAt 은 레코드 데이터를 io.ReaderAt 로 읽는다. skipRecords 나 readRecord 의
// 인자로 record 를 직접 넘길 수 있게 해준다.
func (r record) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(r.data)) {
		return 0, io.EOF
	}
	n := copy(p, r.data[off:])
	if n < len(p) {
		return n, io.ErrUnexpectedEOF
	}
	return n, nil
}
