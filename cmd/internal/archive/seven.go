package archive

import (
	"bytes"
	"compress/bzip2"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

var errSeven = errors.New("invalid or truncated 7z archive")

const maxHeader = 16 << 20
const maxEntries = 100000

// All offsets and counts are bounded before conversion to int.
type sevenReader struct {
	b   []byte
	bad bool
}

func (r *sevenReader) take(n int) []byte {
	if n < 0 || n > len(r.b) {
		r.bad = true
		r.b = nil
		return nil
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}
func (r *sevenReader) one() byte {
	if len(r.b) == 0 {
		r.bad = true
		return 0
	}
	return r.take(1)[0]
}
func (r *sevenReader) num(limit int) int {
	first := r.one()
	mask := byte(128)
	var v uint64
	for i := 0; i < 8; i++ {
		if first&mask == 0 {
			v |= uint64(first&(mask-1)) << (8 * i)
			break
		}
		v |= uint64(r.one()) << (8 * i)
		mask >>= 1
	}
	if v > uint64(limit) {
		r.bad = true
		return 0
	}
	return int(v)
}
func (r *sevenReader) flag(n int) []bool {
	bits := make([]bool, n)
	var b byte
	for i := range bits {
		if i%8 == 0 {
			b = r.one()
		}
		bits[i] = b&128 != 0
		b <<= 1
	}
	return bits
}

type checksum struct {
	defined bool
	value   uint32
}

func (c checksum) ok(b []byte) bool { return !c.defined || crc32.ChecksumIEEE(b) == c.value }
func (r *sevenReader) checks(n int) []checksum {
	var flags []bool
	if r.one() == 0 {
		flags = r.flag(n)
	}
	cs := make([]checksum, n)
	for i := range cs {
		if flags == nil || flags[i] {
			b := r.take(4)
			if r.bad {
				break
			}
			cs[i] = checksum{true, binary.LittleEndian.Uint32(b)}
		}
	}
	return cs
}

type folder struct {
	method      string
	props       []byte
	size, count int
	crc         checksum
}
type sevenStreams struct {
	offset  int
	packed  []int
	checks  []checksum
	folders []folder
	sizes   []int
	sub     []checksum
}

// Each supported folder has one input and one decoder. Solid archives
// split the decoded folder into multiple file streams.
func (r *sevenReader) streams(limit int) (sevenStreams, error) {
	var s sevenStreams
	if r.one() != 6 {
		return s, errSeven
	}
	s.offset = r.num(1<<31 - 1)
	n := r.num(maxEntries)
	if r.one() != 9 {
		return s, errSeven
	}
	s.packed = make([]int, n)
	for i := range n {
		s.packed[i] = r.num(1<<31 - 1)
	}
	tag := r.one()
	if tag == 10 {
		s.checks = r.checks(n)
		tag = r.one()
	}
	if tag != 0 || r.one() != 7 || r.one() != 11 || r.num(n) != n || r.one() != 0 {
		return s, errSeven
	}
	s.folders = make([]folder, n)
	for i := range s.folders {
		if r.num(64) != 1 {
			return s, errors.New("unsupported 7z filter chain")
		}
		b := r.one()
		if b&0xd0 != 0 {
			return s, errSeven
		}
		f := &s.folders[i]
		f.method = string(r.take(int(b & 15)))
		f.count = 1
		if b&32 != 0 {
			f.props = r.take(r.num(maxHeader))
		}
	}
	if r.one() != 12 {
		return s, errSeven
	}
	for i := range s.folders {
		f := &s.folders[i]
		f.size = r.num(limit)
		if r.bad {
			return s, errors.New("invalid 7z size or extraction limit exceeded")
		}
		limit -= f.size
	}
	tag = r.one()
	if tag == 10 {
		for i, c := range r.checks(n) {
			s.folders[i].crc = c
		}
		tag = r.one()
	}
	if tag != 0 {
		return s, errSeven
	}
	tag = r.one()
	hasSub := tag == 8
	if hasSub {
		tag = r.one()
		if tag == 13 {
			left := maxEntries
			for i := range s.folders {
				f := &s.folders[i]
				f.count = r.num(left)
				left -= f.count
			}
			tag = r.one()
		}
	}
	digests := 0
	for _, f := range s.folders {
		if f.count > 1 && tag != 9 {
			return s, errSeven
		}
		left := f.size
		for j := 0; j < f.count; j++ {
			size := left
			if j+1 < f.count {
				size = r.num(left)
			}
			left -= size
			s.sizes = append(s.sizes, size)
		}
		if f.count != 1 || !f.crc.defined {
			digests += f.count
		}
	}
	if hasSub {
		if tag == 9 {
			tag = r.one()
		}
		if tag == 10 {
			cs := r.checks(digests)
			for _, f := range s.folders {
				if f.count == 1 && f.crc.defined {
					s.sub = append(s.sub, f.crc)
				} else {
					s.sub = append(s.sub, cs[:f.count]...)
					cs = cs[f.count:]
				}
			}
			tag = r.one()
		}
		if tag != 0 {
			return s, errSeven
		}
		tag = r.one()
	}
	if tag != 0 || r.bad {
		return s, errSeven
	}
	return s, nil
}
func (f folder) decode(src []byte) ([]byte, error) {
	switch f.method {
	case "\x00":
		return src, nil
	case "\x03\x01\x01", "\x21":
		return decodeLZ(src, f.props, f.size, f.method == "\x21")
	case "\x04\x01\x08", "\x04\x02\x02":
		var rd io.Reader = bzip2.NewReader(bytes.NewReader(src))
		if f.method == "\x04\x01\x08" {
			z := flate.NewReader(bytes.NewReader(src))
			defer z.Close()
			rd = z
		}
		return io.ReadAll(io.LimitReader(rd, int64(f.size)+1))
	default:
		return nil, fmt.Errorf("unsupported 7z compression method %x", f.method)
	}
}
func (s sevenStreams) unpack(file *os.File, end int64) ([][]byte, error) {
	off := int64(32) + int64(s.offset)
	var result [][]byte
	for i, f := range s.folders {
		n := s.packed[i]
		if int64(n) > end-off || int64(n) > max(DefaultMaxBytes, int64(f.size))+maxHeader {
			return nil, errSeven
		}
		src := make([]byte, n)
		if _, err := file.ReadAt(src, off); err != nil {
			return nil, err
		}
		off += int64(n)
		if s.checks != nil && !s.checks[i].ok(src) {
			return nil, errSeven
		}
		data, err := f.decode(src)
		if err != nil {
			return nil, err
		}
		if len(data) != f.size || !f.crc.ok(data) {
			return nil, errSeven
		}
		for range f.count {
			j := len(result)
			size := s.sizes[j]
			part := data[:size]
			data = data[size:]
			if s.sub != nil && !s.sub[j].ok(part) {
				return nil, errSeven
			}
			result = append(result, part)
		}
	}
	return result, nil
}
func sevenHeader(file *os.File) (sevenReader, int64, error) {
	var h [32]byte
	if _, err := io.ReadFull(file, h[:]); err != nil {
		return sevenReader{}, 0, err
	}
	u := binary.LittleEndian
	off, size := u.Uint64(h[12:]), u.Uint64(h[20:])
	if !bytes.Equal(h[:6], magic7z) || h[6] != 0 || crc32.ChecksumIEEE(h[12:]) != u.Uint32(h[8:]) || size > maxHeader || off > 1<<62 {
		return sevenReader{}, 0, errSeven
	}
	end := 32 + int64(off)
	b := make([]byte, size)
	if _, err := file.ReadAt(b, end); err != nil {
		return sevenReader{}, 0, err
	}
	if crc32.ChecksumIEEE(b) != u.Uint32(h[28:]) {
		return sevenReader{}, 0, errSeven
	}
	r := sevenReader{b: b}
	if len(b) > 0 && b[0] == 23 {
		r.one()
		s, err := r.streams(maxHeader)
		if err != nil {
			return r, 0, err
		}
		streams, err := s.unpack(file, end)
		if err != nil {
			return r, 0, err
		}
		if len(streams) != 1 {
			return r, 0, errSeven
		}
		r = sevenReader{b: streams[0]}
	}
	return r, end, nil
}

type sevenEntry struct {
	name       string
	empty, dir bool
}

func (r *sevenReader) entries() ([]sevenEntry, error) {
	n := r.num(maxEntries)
	entries := make([]sevenEntry, n)
	var empty []bool
	seen := map[byte]bool{}
	for tag := r.one(); tag != 0; tag = r.one() {
		p := sevenReader{b: r.take(r.num(maxHeader))}
		if r.bad || seen[tag] && tag != 25 {
			return nil, errSeven
		}
		seen[tag] = true
		switch tag {
		case 14:
			for i, v := range p.flag(n) {
				if v {
					entries[i].empty = true
					entries[i].dir = true
					empty = append(empty, true)
				}
			}
		case 15:
			flags := p.flag(len(empty))
			j := 0
			for i, e := range entries {
				if e.empty {
					entries[i].dir = !flags[j]
					j++
				}
			}
		case 17:
			if p.one() != 0 {
				return nil, errSeven
			}
			for i := range entries {
				var chars []uint16
				for {
					b := p.take(2)
					if p.bad {
						return nil, errSeven
					}
					v := binary.LittleEndian.Uint16(b)
					if v == 0 {
						break
					}
					chars = append(chars, v)
				}
				name := strings.ReplaceAll(string(utf16.Decode(chars)), "\\", "/")
				if !filepath.IsLocal(name) || strings.Contains(name, ":") || filepath.Clean(name) == "." {
					return nil, fmt.Errorf("unsafe 7z path %q", name)
				}
				entries[i].name = filepath.Clean(name)
			}
		case 16:
			return nil, errors.New("unsupported 7z anti-item")
		default:
			continue
		}
		if p.bad || len(p.b) != 0 {
			return nil, errSeven
		}
	}
	if r.bad || n > 0 && !seen[17] || r.one() != 0 || r.bad {
		return nil, errSeven
	}
	return entries, nil
}
func extract7z(path, dest string, maxBytes int64) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	r, end, err := sevenHeader(file)
	if err != nil {
		return nil, err
	}
	if len(r.b) == 0 {
		return []string{}, nil
	}
	if r.one() != 1 {
		return nil, errSeven
	}
	tag := r.one()
	var s sevenStreams
	if tag == 4 {
		s, err = r.streams(int(min(maxBytes, 1<<31-1)))
		if err != nil {
			return nil, err
		}
		tag = r.one()
	}
	if tag == 0 && !r.bad && len(s.folders) == 0 {
		return []string{}, nil
	}
	if tag != 5 {
		return nil, errSeven
	}
	entries, err := r.entries()
	if err != nil {
		return nil, err
	}
	count := 0
	for _, e := range entries {
		if !e.empty {
			count++
		}
	}
	if count != len(s.sizes) {
		return nil, errSeven
	}
	parts, err := s.unpack(file, end)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dest, 0755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var files []string
	for _, e := range entries {
		dir := filepath.Dir(e.name)
		if e.dir {
			dir = e.name
		}
		if err = root.MkdirAll(dir, 0755); err != nil {
			return nil, err
		}
		if e.dir {
			continue
		}
		var data []byte
		if !e.empty {
			data = parts[0]
			parts = parts[1:]
		}
		out, err := root.OpenFile(e.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return nil, err
		}
		_, err = out.Write(data)
		closeErr := out.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		files = append(files, filepath.Join(dest, e.name))
	}
	return files, nil
}
