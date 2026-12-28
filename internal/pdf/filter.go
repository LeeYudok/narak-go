package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
)

// maxStreamBytes 는 스트림 하나를 풀었을 때의 상한이다. 작은 파일이 메모리를
// 다 쓰게 만드는 압축 폭탄을 막는다. A3 600dpi 컬러 비트맵(약 209MB)은 들어간다.
const maxStreamBytes int64 = 256 << 20

// maxRowBytes 는 predictor 한 행의 상한이다.
const maxRowBytes = 16 << 20

// StreamLimitError 는 푼 크기가 상한을 넘은 스트림을 알린다.
type StreamLimitError struct {
	Limit int64
}

func (e *StreamLimitError) Error() string {
	return fmt.Sprintf("pdf: 스트림을 푼 크기가 상한 %d 바이트를 넘음", e.Limit)
}

// applyFilters 는 /Filter(또는 배열)와 /DecodeParms 순서대로 스트림 데이터를 디코딩한다.
// 이미지 코덱 필터(DCTDecode)는 풀지 않고 인코딩된 바이트를 그대로 두며, 그
// 코덱의 확장자("jpg")를 codec 으로 돌려준다. 이미지 추출은 이 바이트를 그대로 쓴다.
func applyFilters(d *Document, dict Dict, raw []byte) (data []byte, codec string, err error) {
	var filters []interface{}
	switch f := dict["Filter"].(type) {
	case nil:
		return raw, "", nil
	case Name:
		filters = append(filters, f)
	case []interface{}:
		filters = f
	default:
		return nil, "", fmt.Errorf("pdf: 잘못된 Filter %T", dict["Filter"])
	}

	var dparms []interface{}
	var singleParm Dict
	if v, ok := dict["DecodeParms"]; ok {
		if arr, ok2 := v.([]interface{}); ok2 {
			dparms = arr
		} else {
			singleParm, _ = resolveDict(d, v)
		}
	}

	data = raw
	for i, fil := range filters {
		if codec != "" {
			return nil, "", fmt.Errorf("pdf: 필터 %q 가 이미지 코덱 뒤에 있음", fil)
		}
		name, _ := fil.(Name)
		var parms Dict
		if i < len(dparms) {
			parms, _ = resolveDict(d, dparms[i])
		} else if i == 0 {
			parms = singleParm
		}
		switch string(name) {
		case "FlateDecode", "Fl":
			data, err = decodeFlate(data, parms, maxStreamBytes)
		case "ASCIIHexDecode", "AHx":
			data, err = decodeASCIIHex(data)
		case "ASCII85Decode", "A85":
			data, err = decodeASCII85(data)
		case "Crypt":
			// 암호화 필터는 미지원, 원본을 그대로 둔다.
		case "DCTDecode", "DCT":
			codec = "jpg"
		default:
			return nil, "", fmt.Errorf("pdf: 미지원 필터 %q", name)
		}
		if err != nil {
			return nil, "", err
		}
	}
	return data, codec, nil
}

// decodeFlate 는 zlib(표준 라이브러리)로 압축 해제하고, 지정된 PNG predictor 를 적용한다.
// 푼 크기가 limit 를 넘으면 *StreamLimitError 로 끝난다.
func decodeFlate(data []byte, parms Dict, limit int64) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("pdf: flate 해제 실패: %w", err)
	}
	defer r.Close()
	var out bytes.Buffer
	if _, err := io.Copy(&out, io.LimitReader(r, limit+1)); err != nil {
		return nil, err
	}
	if int64(out.Len()) > limit {
		return nil, &StreamLimitError{Limit: limit}
	}
	if parms != nil && intOf(parms["Predictor"]) > 1 {
		return applyPredictor(out.Bytes(), parms)
	}
	return out.Bytes(), nil
}

// intOf 는 Number 값(v)을 int 로 바꾼다.
func intOf(v interface{}) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return 0
}

// applyPredictor 는 /DecodeParms 의 PNG predictor(1~4)를 역적용한다.
func applyPredictor(data []byte, parms Dict) ([]byte, error) {
	cols := intOf(parms["Columns"])
	bpc := intOf(parms["BitsPerComponent"])
	colors := intOf(parms["Colors"])
	if colors <= 0 {
		colors = 1
	}
	if bpc <= 0 {
		bpc = 8
	}
	if cols <= 0 {
		cols = 1
	}
	// 손상된 값으로 데이터보다 훨씬 큰 행 버퍼를 잡지 않는다.
	if cols > maxRowBytes || colors > maxRowBytes/bpc || cols > maxRowBytes/max(colors*bpc/8, 1) {
		return nil, fmt.Errorf("pdf: 잘못된 DecodeParms (Columns=%d, Colors=%d, BitsPerComponent=%d)", cols, colors, bpc)
	}
	bpp := max(colors*bpc/8, 1)
	rowBytes := cols * bpp

	prev := make([]byte, rowBytes)
	out := make([]byte, 0, len(data))
	i := 0
	for i < len(data) {
		if i+1 > len(data) {
			break
		}
		flt := data[i]
		i++
		row := data[i:]
		if len(row) > rowBytes {
			row = row[:rowBytes]
		}
		cur := make([]byte, rowBytes)
		copy(cur, row)
		switch flt {
		case 0: // None
		case 1: // Sub
			for k := bpp; k < rowBytes; k++ {
				cur[k] += cur[k-bpp]
			}
		case 2: // Up
			for k := 0; k < rowBytes; k++ {
				cur[k] += prev[k]
			}
		case 3: // Average
			for k := 0; k < rowBytes; k++ {
				var a byte
				if k >= bpp {
					a = cur[k-bpp]
				}
				cur[k] += byte((int(a) + int(prev[k])) / 2)
			}
		case 4: // Paeth
			for k := 0; k < rowBytes; k++ {
				var a, c byte
				if k >= bpp {
					a = cur[k-bpp]
					c = prev[k-bpp]
				}
				cur[k] += paeth(a, prev[k], c)
			}
		}
		out = append(out, cur...)
		prev = cur
		i += len(row)
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa := absInt(p - int(a))
	pb := absInt(p - int(b))
	pc := absInt(p - int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// decodeASCIIHex 는 ASCIIHexDecode 를 역적용한다.
func decodeASCIIHex(data []byte) ([]byte, error) {
	var out []byte
	var hi byte
	haveHi := false
	for _, c := range data {
		if c == '>' {
			break
		}
		if isWS(c) {
			continue
		}
		v, err := hexVal(c)
		if err != nil {
			return nil, err
		}
		if !haveHi {
			hi = v
			haveHi = true
		} else {
			out = append(out, hi<<4|v)
			haveHi = false
		}
	}
	if haveHi {
		out = append(out, hi<<4)
	}
	return out, nil
}

// decodeASCII85 는 ASCII85Decode 를 역적용한다.
func decodeASCII85(data []byte) ([]byte, error) {
	var out []byte
	var group []byte
	for _, c := range data {
		if c == '~' {
			break
		}
		if isWS(c) || c == '<' || c == '>' {
			continue
		}
		if c == 'z' && len(group) == 0 {
			out = append(out, 0, 0, 0, 0)
			continue
		}
		if c < '!' || c > 'u' {
			return nil, errors.New("pdf: ASCII85 잘못된 문자")
		}
		group = append(group, c)
		if len(group) == 5 {
			val := ascii85Value(group)
			out = append(out, byte(val>>24), byte(val>>16), byte(val>>8), byte(val))
			group = nil
		}
	}
	if len(group) > 0 {
		pad := 5 - len(group)
		for i := 0; i < pad; i++ {
			group = append(group, 'u')
		}
		val := ascii85Value(group)
		n := 4 - pad
		out = append(out, byte(val>>24), byte(val>>16), byte(val>>8), byte(val))
		out = out[:len(out)-(4-n)]
	}
	return out, nil
}

func ascii85Value(g []byte) uint64 {
	var v uint64
	for _, c := range g {
		v = v*85 + uint64(c-'!')
	}
	return v
}
