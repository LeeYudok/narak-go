package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// sig ????ш끽維뽳쭩???????怨뚮뼺?源놁벀???濚밸Ŧ遊얏뤃?? ????? ????????筌?????
type sig struct {
	name string
	desc string
	pat  []byte
}

var signatures = []sig{
	{`PKLOC`, `zip local file header (PK\x03\x04)`, []byte{0x50, 0x4B, 0x03, 0x04}},
	{`PKCENTRAL`, `zip central directory (PK\x01\x02)`, []byte{0x50, 0x4B, 0x01, 0x02}},
	{`PKEOCD`, `zip end-of-central-dir (PK\x05\x06)`, []byte{0x50, 0x4B, 0x05, 0x06}},
	{`PKDATADESC`, `zip data descriptor (PK\x07\x08)`, []byte{0x50, 0x4B, 0x07, 0x08}},
	{`OLE`, `OLE2 / Compound File (D0CF11E0)`, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}},
	{`FASOO`, `Fasoo SecureContainer`, []byte(`<!-- FasooSecureContainer`)},
	{`DRMONE`, `DRMONE encrypted doc marker`, []byte(`DRMONE`)},
	{`MSXLSX`, `ms-vnd.openxmlformats (xlsx mime)`, []byte(`application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`)},
	{`CTT`, `[Content_Types].xml`, []byte(`[Content_Types].xml`)},
	{`XLDIR`, `xl/ worksheet dir marker`, []byte(`xl/`)},
	{`RELS`, `.rels packaging marker`, []byte(`.rels`)},
	{`PDF`, `PDF header`, []byte{0x25, 0x50, 0x44, 0x46}},
	{`RAR`, `RAR header`, []byte{0x52, 0x61, 0x72, 0x21}},
	{`GZIP`, `gzip header`, []byte{0x1F, 0x8B}},
	{`7Z`, `7z header`, []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}},
}

func main() {
	if code := run(os.Args[1:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, `usage: detectzip dir [index]`)
		fmt.Fprintln(stderr, `  Enumerates .xlsx in dir. With index, prints a deep report for that file.`)
		return 2
	}
	dir := args[0]
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintln(stderr, `read dir:`, err)
		return 1
	}
	var xs []string
	for _, e := range entries {
		if e.IsDir() || strings.ToLower(filepath.Ext(e.Name())) != `.xlsx` {
			continue
		}
		xs = append(xs, e.Name())
	}
	sort.Strings(xs)
	if len(args) == 2 {
		idx := 0
		fmt.Sscanf(args[1], `%d`, &idx)
		if idx < 0 || idx >= len(xs) {
			fmt.Fprintf(stderr, "index %d out of range [0..%d]\n", idx, len(xs)-1)
			return 1
		}
		if !deep(stdout, stderr, filepath.Join(dir, xs[idx])) {
			return 1
		}
		return 0
	}
	for i, n := range xs {
		fmt.Fprintf(stdout, "[%02d] ", i)
		summary(stdout, stderr, filepath.Join(dir, n))
	}
	return 0
}

// summary ????????リ턂?????ル봿??????嚥싲갭큔?琉몃쨨????????????癲ル슢????
func summary(stdout, stderr io.Writer, path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", path, err)
		return
	}
	var found []string
	for _, s := range signatures {
		if bytes.Index(b, s.pat) >= 0 || (len(b) >= 2 && bytes.Equal(s.pat[:2], b[:2])) {
			found = append(found, s.name)
		}
	}
	ent := entropy(b)
	zs, ok := zipCount(b)
	fmt.Fprintf(stdout, "%-42s %8dB  entropy=%.3f  sig=%v  entries=%d ok=%v\n",
		path, len(b), ent, found, zs, ok)
}

// entropy ????ш끽維뽳쭩?????????怨쀫뮝力?????????泳?뿀??0..8 ?????ル‘???????????룻꼥??????ъ춻????ш끽維뽳쭩????癲ル슢????
func entropy(b []byte) float64 {
	var freq [256]int
	for _, c := range b {
		freq[c]++
	}
	n := len(b)
	if n == 0 {
		return 0
	}
	var h float64
	for _, f := range freq {
		if f == 0 {
			continue
		}
		p := float64(f) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

// zipCount ???????쇨덫雅?zip ???????癲ル슢??????????????멸괜?????ル봿????? ?????援?????????ш끽維뽳쭩????癲ル슢????
func zipCount(b []byte) (int, bool) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return 0, false
	}
	return len(zr.File), true
}

// deep ??????????棺堉?뤃管????????몃뱥?????ㅼ뒧????癲????????????癲ル슢????
func deep(stdout, stderr io.Writer, path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", path, err)
		return false
	}
	fmt.Fprintf(stdout, "===== DEEP: %s (%d bytes) =====\n", path, len(b))
	fmt.Fprintf(stdout, "entropy=%.3f\n", entropy(b))

	hex := func(off, n int) string {
		if off < 0 || off+n > len(b) {
			return `<oob>`
		}
		var sb strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, `%02X `, b[off+i])
		}
		return strings.TrimSpace(sb.String())
	}

	fmt.Fprintf(stdout, "-- signatures --\n")
	for _, s := range signatures {
		var hits []int
		start := 0
		for {
			i := bytes.Index(b[start:], s.pat)
			if i < 0 {
				break
			}
			hits = append(hits, start+i)
			start += i + 1
		}
		if len(hits) > 0 {
			fmt.Fprintf(stdout, "  %-12s %s: %v\n", s.name, s.desc, hits)
			for i, h := range hits[:min(hits, 5)] {
				_ = i
				fmt.Fprintf(stdout, "      @%d: %s ... %s\n", h, hex(h, 16), hex(h-4, 4))
			}
		}
	}

	fmt.Fprintf(stdout, "-- try zip reader --\n")
	if zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b))); err == nil {
		fmt.Fprintf(stdout, "  valid zip, %d entries\n", len(zr.File))
		for _, f := range zr.File {
			fmt.Fprintf(stdout, "    %s (%d)\n", f.Name, f.UncompressedSize64)
		}
	} else {
		fmt.Fprintf(stdout, "  invalid zip: %v\n", err)
	}

	fmt.Fprintf(stdout, "-- gzip decode --\n")
	gOffs := gzipOffsets(b)
	if len(gOffs) == 0 {
		fmt.Fprintf(stdout, "  no gzip stream\n")
	} else {
		for _, off := range gOffs {
			dec, err := gunzip(b[off:])
			if err != nil {
				fmt.Fprintf(stdout, "  gzip@%d: decode failed: %v\n", off, err)
				continue
			}
			zs := "plain"
			if zr, err := zip.NewReader(bytes.NewReader(dec), int64(len(dec))); err == nil {
				zs = fmt.Sprintf("zip(%d entries)", len(zr.File))
			}
			fmt.Fprintf(stdout, "  gzip@%d: decoded %d bytes -> %s\n", off, len(dec), zs)
		}
	}

	fmt.Fprintf(stdout, "-- printable strings (len>=12) first 30 --\n")
	sc := strings.Builder{}
	for _, c := range b {
		if c >= 32 && c < 127 {
			sc.WriteByte(c)
		} else {
			sc.WriteByte('\n')
		}
	}
	var strs []string
	for _, ln := range strings.Split(sc.String(), "\n") {
		if len(ln) >= 12 {
			strs = append(strs, ln)
		}
	}
	for i, s := range strs {
		if i >= 30 {
			fmt.Fprintf(stdout, "    ... (%d more)\n", len(strs)-30)
			break
		}
		fmt.Fprintf(stdout, "    %q\n", s)
	}
	return true
}

func gzipOffsets(b []byte) []int {
	var out []int
	for i := 0; i+2 < len(b); i++ {
		if b[i] == 0x1F && b[i+1] == 0x8B && b[i+2] == 0x08 {
			out = append(out, i)
			i += 9
		}
	}
	return out
}

func gunzip(src []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

func min(hits []int, n int) int {
	if len(hits) < n {
		return len(hits)
	}
	return n
}
