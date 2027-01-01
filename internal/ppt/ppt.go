// Package ppt extracts text from legacy Microsoft PowerPoint (.ppt) binary
// files. MS-PPT 의 CFB 컨테이너는 narak 의 CFB 리더로 읽고, 레코드 트리를
// 순회하며 TextCharsAtom/TextBytesAtom 을 표준 라이브러리(unicode/utf16)로
// 디코딩한다.
package ppt

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"narak/internal/textenc"
	"narak/internal/xls/cfb"
)

// userPersistIDRefOffset 는 DocumentContainer persistID 참조가 저장된 UserEditAtom
// 내부 위치다.
const userPersistIDRefOffset = 16

// ExtractText 는 .ppt 파일 전체를 CFB 로 열어 모든 슬라이드의 텍스트를 추출한다.
// 원본 바이너리 구조가 다양하므로(버전·작성 도구에 따라 기록 배치가 다름) persist
// 오브젝트와 DocumentContainer 를 레코드 트리로 순회하며 텍스트 아톰만 수집한다.
func ExtractText(r io.ReaderAt, size int64) (string, error) {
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

	var out strings.Builder
	if docCont, err := readRecord(pptRa, persistDirEntries[live.longAt(userPersistIDRefOffset)], recordTypeDocument); err == nil {
		collectText(docCont, &out)
	}
	seen := make(map[int64]bool)
	for id := uint32(1); id <= uint32(len(persistDirEntries)); id++ {
		off, ok := persistDirEntries[id]
		if !ok || seen[off] {
			continue
		}
		seen[off] = true
		if rec, err := readRecord(pptRa, off, recordTypeUnspecified); err == nil {
			collectText(rec, &out)
		}
	}
	return out.String(), nil
}

// getCurrentUserAndPPTDoc 는 CFB 에서 "Current User"/"PowerPoint Document" 스트림
// 바이트를 찾아 반환한다.
func getCurrentUserAndPPTDoc(cr *cfb.Reader) (currentUser, pptDocument []byte) {
	for _, f := range cr.Root.Children {
		switch f.Name {
		case "Current User":
			currentUser = readEntry(f)
		case "PowerPoint Document":
			pptDocument = readEntry(f)
		}
	}
	return currentUser, pptDocument
}

// readEntry 는 CFB 엔트리를 통째로 읽는다. 실패하면 nil.
func readEntry(e *cfb.Entry) []byte {
	if e == nil {
		return nil
	}
	s, err := e.Open()
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, s); err != nil {
		return nil
	}
	return buf.Bytes()
}

// isValidPPT 는 필수 스트림 유무와 CurrentUserAtom 헤더 토큰을 검사한다.
func isValidPPT(currentUser, pptDocument []byte) error {
	const (
		headerTokenOffset      = 12
		encryptedDocumentToken = 0xF3D1C4DF
		plainDocumentToken     = 0xE391C05F
	)
	if currentUser == nil || pptDocument == nil {
		return errors.New("ppt 파일에는 Current User 와 PowerPoint Document 스트림이 있어야 함")
	}
	if len(currentUser) < headerTokenOffset+4 {
		return errors.New("ppt Current User 스트림이 너무 짧음")
	}
	token := binary.LittleEndian.Uint32(currentUser[headerTokenOffset : headerTokenOffset+4])
	if token != plainDocumentToken && token != encryptedDocumentToken {
		return fmt.Errorf("ppt 잘못된 UserEditAtom 헤더 토큰 %X", token)
	}
	return nil
}

// getUserEditAtomsData 는 "live record" 와 persist 디렉터리 오프셋 목록을 수집한다
// ([MS-PPT] 2.1.2).
func getUserEditAtomsData(currentUser []byte, pptDoc io.ReaderAt) ([]int64, record, error) {
	const (
		offsetLastEditInitialPosition  = 16
		offsetLastEditPosition         = 8
		persistDirectoryOffsetPosition = 12
		minUserEditAtomSize            = userPersistIDRefOffset + 4
	)
	var b [4]byte
	if len(currentUser) < offsetLastEditInitialPosition+4 {
		return nil, record{}, errors.New("ppt Current User 스트림이 너무 짧음")
	}
	copy(b[:], currentUser[offsetLastEditInitialPosition:offsetLastEditInitialPosition+4])
	offsetLastEdit := binary.LittleEndian.Uint32(b[:])

	var persistOffsets []int64
	var live record
	// 손상된 파일은 이전 편집 위치가 서로를 가리킬 수 있다. 읽은 위치로 돌아오면 멈춘다.
	visited := make(map[uint32]bool)
	for !visited[offsetLastEdit] {
		visited[offsetLastEdit] = true
		rec, err := readRecord(pptDoc, int64(offsetLastEdit), recordTypeUserEditAtom)
		if err != nil {
			if errors.Is(err, errMismatchRecordType) {
				break
			}
			return nil, record{}, err
		}
		if len(rec.data) < minUserEditAtomSize {
			return nil, record{}, errors.New("ppt UserEditAtom 레코드가 너무 짧음")
		}
		persistOffsets = append(persistOffsets, int64(rec.longAt(persistDirectoryOffsetPosition)))
		offsetLastEdit = rec.longAt(offsetLastEditPosition)
		live = rec
		if offsetLastEdit == 0 {
			break
		}
	}
	if len(persistOffsets) == 0 {
		return nil, record{}, errors.New("ppt UserEditAtom 을 찾을 수 없음")
	}
	return persistOffsets, live, nil
}

// getPersistDirectoryEntries 는 persist 디렉터리 오프셋을 레코드에 저장된
// persistID -> 오프셋 맵으로 바꾼다 ([MS-PPT] 2.1.2).
func getPersistDirectoryEntries(pptDoc io.ReaderAt, offsets []int64) (map[uint32]int64, error) {
	const persistOffsetEntrySize = 4

	entries := make(map[uint32]int64)
	for i := len(offsets) - 1; i >= 0; i-- {
		rgEntry, err := readRecord(pptDoc, offsets[i], recordTypePersistDirectoryAtom)
		if err != nil {
			return nil, err
		}
		data := rgEntry.data
		for j := 0; j < len(data); {
			// persist 헤더 4바이트를 읽을 공간이 없으면 끝낸다.
			if j+persistOffsetEntrySize > len(data) {
				break
			}
			persist := binary.LittleEndian.Uint32(data[j:])
			persistID := persist & 0x000FFFFF
			cPersist := ((persist & 0xFFF00000) >> 20) & 0xFFF
			j += persistOffsetEntrySize
			for k := 0; k < int(cPersist); k++ {
				// 데이터가 짧아 오프셋을 더 읽을 수 없으면 중단한다.
				if j+persistOffsetEntrySize > len(data) {
					break
				}
				offsetBytes := data[j : j+4]
				entries[persistID+uint32(k)] = int64(binary.LittleEndian.Uint32(offsetBytes))
				j += persistOffsetEntrySize
			}
		}
	}
	return entries, nil
}

// collectText 는 컨테이너 레코드를 순회하며 TextCharsAtom/TextBytesAtom 의 텍스트를
// builder 에 이어 붙인다. 컨테이너로 판별되는 하위 레코드만 재귀한다.
func collectText(c record, out *strings.Builder) {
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
		switch sub.typ() {
		case recordTypeTextCharsAtom:
			out.WriteString(decodeTextChars(sub.data))
			out.WriteByte(' ')
		case recordTypeTextBytesAtom:
			out.WriteString(decodeTextBytes(sub.data))
			out.WriteByte(' ')
		}
		if isContainerData(sub.data) {
			collectText(sub, out)
		}
		off += headerSize + ln
	}
}

// isContainerData 는 data 가 일련의 자식 레코드로 정확히 채워지는지(컨테이너인지)
// 판별한다. 일부 생성 도구는 container 버전 비트를 0 으로 써서 recVer 검사만으로는
// 구분할 수 없으므로, 자식 레코드가 데이터 끝과 정확히 맞아떨어지는지로 판단한다.
func isContainerData(data []byte) bool {
	off, n := 0, 0
	for off+headerSize <= len(data) {
		n++
		if n > 4000 {
			return false
		}
		ln := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		if ln < 0 || off+headerSize+ln > len(data) {
			return false
		}
		off += headerSize + ln
	}
	return off == len(data)
}

// decodeTextChars 는 UTF-16LE 바이트 배열을 UTF-8 문자열로 되돌린다.
func decodeTextChars(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return textenc.ReplaceSymbols(string(utf16.Decode(u)))
}

// decodeTextBytes 는 1바이트 당 1코드 유닛(low byte)으로 저장된 텍스트를 되돌린다.
func decodeTextBytes(b []byte) string {
	u := make([]uint16, len(b))
	for i := range b {
		u[i] = uint16(b[i])
	}
	return string(utf16.Decode(u))
}

// bytesToReaderAt 는 []byte 를 io.ReaderAt 로 감싼다.
func bytesToReaderAt(b []byte) io.ReaderAt {
	return &bytesReaderAt{b: b}
}
