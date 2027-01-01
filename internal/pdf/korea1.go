package pdf

import (
	_ "embed"
	"strconv"
	"strings"
	"unicode/utf16"
)

// adobeKorea1 은 Adobe-Korea1 글자 모음의 CID 별 UTF-16BE 값이다(한 줄에 하나, 16진수).
// `%` 로 시작하는 머리말은 원본 CMap 의 저작권 고지라 바이너리에도 함께 담는다.
//
//go:embed adobe_korea1.txt
var adobeKorea1 string

// korea1Table 은 CID 로 찾는 adobeKorea1 의 줄 목록을 돌려준다.
func korea1Table() []string {
	lines := strings.Split(adobeKorea1, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "%") {
			return lines[i:]
		}
	}
	return []string{}
}

// cidText 는 표에서 CID 의 글자를 찾는다. 표에 없으면 false 다.
func cidText(table []string, cid int) (string, bool) {
	if cid < 0 || cid >= len(table) || table[cid] == "" {
		return "", false
	}
	units := make([]uint16, 0, 2)
	for hex := table[cid]; len(hex) >= 4; hex = hex[4:] {
		unit, err := strconv.ParseUint(hex[:4], 16, 16)
		if err != nil {
			return "", false
		}
		units = append(units, uint16(unit))
	}
	return string(utf16.Decode(units)), true
}
