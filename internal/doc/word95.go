package doc

import (
	"encoding/binary"

	"narak/internal/textenc"
)

// Word 6.0 and Word 95 files keep the same stream but an older header, and
// their text is in a Windows code page.
const (
	word6Ident  = 0xA5DC
	word95Ident = 0xA699
)

// Offsets in the Word 6/95 header.
const (
	fib95Language = 0x06
	fib95Flags    = 0x0A
	fib95TextAt   = 0x18 // fcMin, fcMac
	fib95Counts   = 0x34 // ccpText and the counts after it
	fib95Size     = 0x160
	fib95Clx      = 0x160 // fcClx, lcbClx
)

// extractWord95 reads a Word 6/95 document. ok is false when the header does
// not describe the stream.
func extractWord95(wd []byte) (text string, ok bool) {
	if len(wd) < fib95Size+8 {
		return "", false
	}
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(wd[off:]) }
	fib := docFIB{
		ccpText: u32(fib95Counts),
		ccpFtn:  u32(fib95Counts + 4),
		ccpHdd:  u32(fib95Counts + 8),
		ccpMcr:  u32(fib95Counts + 12),
		ccpAtn:  u32(fib95Counts + 16),
		ccpEdn:  u32(fib95Counts + 20),
		ccpTxbx: u32(fib95Counts + 24),
	}
	// Far East versions may store two bytes per character.
	flags := binary.LittleEndian.Uint16(wd[fib95Flags:])
	width := 1
	if flags&0x1000 != 0 {
		width = 2
	}
	codepage := codePageForLanguage(binary.LittleEndian.Uint16(wd[fib95Language:]))
	var raw []byte
	if flags&0x0004 != 0 {
		// A fast-saved file lists its pieces in the same stream.
		at, size := uint64(u32(fib95Clx)), uint64(u32(fib95Clx+4))
		if at+size > uint64(len(wd)) {
			return "", false
		}
		if raw, ok = word95Pieces(wd, wd[at:at+size], width); !ok {
			return "", false
		}
	} else {
		from, to := uint64(u32(fib95TextAt)), uint64(u32(fib95TextAt+4))
		if from >= to || to > uint64(len(wd)) {
			return "", false
		}
		raw = wd[from:to]
	}
	// The counts are in stored characters, so cut the parts before decoding.
	var units []uint16
	at := 0
	for _, n := range []*uint32{&fib.ccpText, &fib.ccpFtn, &fib.ccpHdd, &fib.ccpMcr, &fib.ccpAtn, &fib.ccpEdn, &fib.ccpTxbx} {
		end := int(min(uint64(at)+uint64(*n)*uint64(width), uint64(len(raw))))
		start := len(units)
		if width == 2 {
			units = append(units, decodeUnits(raw[at:end])...)
		} else {
			for _, r := range textenc.DecodeCodePage(raw[at:end], codepage) {
				units = append(units, uint16(r)) // code pages stay within 16 bits
			}
		}
		*n = uint32(len(units) - start)
		at = end
	}
	return renderFIBSubdocuments(units, fib), len(units) > 0
}

// word95Pieces joins the text pieces of a fast-saved file.
func word95Pieces(wd, clx []byte, width int) ([]byte, bool) {
	pos := 0
	for pos+3 <= len(clx) && clx[pos] == 0x01 {
		pos += 3 + int(binary.LittleEndian.Uint16(clx[pos+1:]))
	}
	if pos+5 > len(clx) || clx[pos] != 0x02 {
		return nil, false
	}
	size := uint64(binary.LittleEndian.Uint32(clx[pos+1:]))
	plc := clx[pos+5:]
	if size < 16 || size > uint64(len(plc)) {
		return nil, false
	}
	plc = plc[:size]
	n := (len(plc) - 4) / 12
	var out []byte
	for i := 0; i < n; i++ {
		from, to := binary.LittleEndian.Uint32(plc[i*4:]), binary.LittleEndian.Uint32(plc[(i+1)*4:])
		at := uint64(binary.LittleEndian.Uint32(plc[(n+1)*4+i*8+2:]))
		if to <= from {
			continue
		}
		size := uint64(to-from) * uint64(width)
		end := at + size
		if end > uint64(len(wd)) || uint64(len(out))+size > uint64(len(wd)) {
			return nil, false
		}
		out = append(out, wd[at:end]...)
	}
	return out, true
}

// codePageForLanguage gives the Windows code page of a language ID.
func codePageForLanguage(lid uint16) int {
	switch lid {
	case 0x0404, 0x0C04, 0x1404:
		return 950
	case 0x0804, 0x1004:
		return 936
	case 0x0C1A: // Serbian, Cyrillic
		return 1251
	}
	switch lid & 0x3FF {
	case 0x11:
		return 932
	case 0x12:
		return 949
	case 0x19, 0x22, 0x23, 0x02, 0x2F:
		return 1251
	case 0x05, 0x0E, 0x15, 0x18, 0x1A, 0x1B, 0x1C, 0x24:
		return 1250
	case 0x08:
		return 1253
	case 0x1F:
		return 1254
	case 0x0D:
		return 1255
	case 0x01, 0x20, 0x29:
		return 1256
	case 0x25, 0x26, 0x27:
		return 1257
	case 0x1E:
		return 874
	case 0x2A:
		return 1258
	}
	return 1252
}
