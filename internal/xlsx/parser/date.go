package parser

import (
	"strconv"
	"strings"
	"time"
)

// excelEpoch is the anchor for Excel serial dates. Excel counts serial 0 as
// 1900-01-00 (i.e. 1899-12-31), so serial 1 is 1900-01-01.
var excelEpoch = time.Date(1899, 12, 31, 0, 0, 0, 0, time.Local)

// serialToTime converts an Excel serial date/time (days since 1899-12-30,
// fractional part = time of day) to a time.Time, accounting for the 1900
// leap-year bug: serials at or above 61 include a phantom 1900-02-29.
func serialToTime(serial float64) time.Time {
	days := int(serial)
	if days >= 61 {
		days-- // drop the nonexistent 1900-02-29
	}
	frac := serial - float64(int(serial))
	t := excelEpoch.AddDate(0, 0, days)
	sec := float64(frac) * 86400
	s := int(sec)
	ns := int((sec - float64(s)) * 1e9)
	return t.Add(time.Duration(s)*time.Second + time.Duration(ns)*time.Nanosecond)
}

// dateLayoutFromCode derives a Go layout from a number-format id/code so dates
// print as Excel would display them. Built-in ids map directly; custom codes
// are interpreted by token scanning.
func dateLayoutFromCode(id int, code string) string {
	switch id {
	case 14, 17, 18, 19, 20, 21, 45, 46, 47:
		return "2006-01-02"
	case 15, 16, 22:
		return "2006-01-02 15:04"
	}
	return layoutFromCode(code)
}

// layoutFromCode maps an Excel number-format code's date tokens to a Go
// layout. A code with no date token falls back to the default date layout.
func layoutFromCode(code string) string {
	s := stripFmtLiterals(code)
	sep := "-"
	if strings.Contains(s, ".") {
		sep = "."
	} else if strings.Contains(s, "/") {
		sep = "/"
	}
	year := "2006"
	if strings.Contains(s, "yy") && !strings.Contains(s, "yyy") {
		year = "06"
	}
	month := "01"
	if strings.Contains(s, "m") && !strings.Contains(s, "mm") {
		month = "1"
	}
	day := "02"
	if strings.Contains(s, "d") && !strings.Contains(s, "dd") {
		day = "2"
	}
	layout := year + sep + month + sep + day
	if strings.Contains(s, "h") {
		layout += " 15:04"
		if strings.Contains(s, "s") {
			layout += ":05"
		}
	}
	return layout
}

// formatNumber renders a numeric cell value. When the cell style is a date
// format the serial is printed as a date; otherwise common number formats
// (percents, thousands separators, fixed decimals) are applied so values come
// out as they were displayed rather than as raw doubles.
func (ss *styleSheet) formatNumber(raw string, style int) string {
	if ss.isDateStyle(style) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return raw
		}
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return raw
		}
		return serialToTime(f).Format(ss.dateLayout(style))
	}
	id := ss.formatID(style)
	if id == 0 && ss.numFmts[id] == "" {
		return strings.TrimSpace(raw) // General
	}
	apply := ss.numberFormatOf(id, ss.numFmts[id])
	if apply == nil {
		return strings.TrimSpace(raw)
	}
	return apply(strings.TrimSpace(raw))
}

// numberFormatOf returns a rendering function for a number format id/code, or
// nil when the code is General or one we do not try to format.
func (ss *styleSheet) numberFormatOf(id int, code string) func(string) string {
	if id == 0 && code == "" {
		return nil
	}
	if id == 9 {
		return func(raw string) string { return fixed(raw, 2) }
	}
	if id == 10 {
		return func(raw string) string { return percent(raw) }
	}
	s := stripFmtLiterals(code)
	if strings.Contains(s, "%") {
		return func(raw string) string { return percent(raw) }
	}
	if strings.Contains(s, ",") && strings.Contains(s, "#") {
		return func(raw string) string {
			f, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return raw
			}
			dec := 0
			if i := strings.IndexByte(s, '.'); i >= 0 {
				for j := i + 1; j < len(s) && s[j] >= '0' && s[j] <= '9'; j++ {
					dec++
				}
			}
			return commas(f, dec)
		}
	}
	return nil
}

// fixed renders a number with exactly n decimals using the trailing-zero
// convention of Excel's 0.00 formats.
func fixed(raw string, n int) string {
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw
	}
	return strconv.FormatFloat(f, 'f', n, 64)
}

// percent renders a stored fraction as a percent.
func percent(raw string) string {
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw
	}
	v := f * 100
	if v == float64(int64(v)) {
		return strconv.FormatFloat(v, 'f', 0, 64) + "%"
	}
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 4, 64), "0"), ".") + "%"
}

// commas renders a number with thousands separators and up to n decimals.
func commas(f float64, dec int) string {
	neg := f < 0
	if neg {
		f = -f
	}
	intPart := int64(f)
	frac := f - float64(intPart)
	sep := groupThousands(intPart)
	out := sep
	if dec > 0 {
		fs := strconv.FormatFloat(frac, 'f', dec, 64)[1:] // ".xxx"
		out += truncZeros(fs)
	}
	if neg {
		out = "-" + out
	}
	return out
}

// groupThousands inserts commas into the integer part.
func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b []byte
	neg := false
	if len(s) > 0 && s[0] == '-' {
		neg = true
		s = s[1:]
	}
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b = append(b, ',')
		}
		b = append(b, byte(r))
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

// truncZeros trims a fractional string ("." + digits) of trailing zeros.
func truncZeros(frac string) string {
	frac = strings.TrimRight(frac, "0")
	if frac == "." {
		return ""
	}
	return frac
}
