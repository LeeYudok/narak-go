// Package archive detects and extracts zip, tar, gzip, tar.gz, and 7z archives
// using pure Go standard library decoders.
package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"narak/internal/detect"
	"narak/internal/textenc"
)

// DefaultMaxBytes limits total extracted bytes per archive to guard against zip bombs.
const DefaultMaxBytes int64 = 256 << 20

// Kind identifies a supported archive container.
type Kind int

const (
	KindNone Kind = iota
	KindZip
	KindTar
	KindGzip
	KindTarGz
	Kind7z
)

var magic7z = []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}

// Detect inspects file magic bytes (and ProbeFile for ZIP) to identify whether
// path is an extractable archive. Document containers such as .xlsx/.docx/.hwpx
// return KindNone.
func Detect(path string) Kind {
	f, err := os.Open(path)
	if err != nil {
		return KindNone
	}
	defer f.Close()

	var head [512]byte
	n, err := io.ReadFull(f, head[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return KindNone
	}
	buf := head[:n]

	if bytes.HasPrefix(buf, magic7z) {
		return Kind7z
	}
	if len(buf) >= 2 && buf[0] == 0x1F && buf[1] == 0x8B {
		lower := strings.ToLower(path)
		if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
			return KindTarGz
		}
		if hasTarInsideGzip(path) {
			return KindTarGz
		}
		return KindGzip
	}
	if len(buf) >= 4 && buf[0] == 'P' && buf[1] == 'K' && buf[2] == 0x03 && buf[3] == 0x04 {
		p, perr := detect.ProbeFile(path)
		if perr == nil && p.Format == detect.FormatZip {
			return KindZip
		}
		return KindNone
	}
	if len(buf) >= 265 && string(buf[257:262]) == "ustar" {
		return KindTar
	}
	if strings.EqualFold(filepath.Ext(path), ".tar") && len(buf) >= 512 {
		return KindTar
	}
	return KindNone
}

func hasTarInsideGzip(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	defer gr.Close()
	var hdr [512]byte
	n, err := io.ReadFull(gr, hdr[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	return n >= 265 && string(hdr[257:262]) == "ustar"
}

// Extract unpacks path into destDir and returns the list of extracted file paths.
// If maxBytes <= 0, DefaultMaxBytes is used.
func Extract(path, destDir string, maxBytes int64) ([]string, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	kind := Detect(path)
	switch kind {
	case KindZip:
		return extractZip(path, destDir, maxBytes)
	case KindTar:
		return extractTarFile(path, destDir, maxBytes)
	case KindTarGz:
		return extractTarGz(path, destDir, maxBytes)
	case KindGzip:
		return extractGzip(path, destDir, maxBytes)
	case Kind7z:
		return extract7z(path, destDir, maxBytes)
	default:
		return nil, fmt.Errorf("unsupported archive: %s", path)
	}
}

func safeDestPath(destDir, name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe archive entry path: %q", name)
	}
	target := filepath.Join(destDir, clean)
	rel, err := filepath.Rel(destDir, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive entry escapes destination: %q", name)
	}
	return target, nil
}

func copyLimited(dst io.Writer, src io.Reader, remaining *int64) error {
	if *remaining <= 0 {
		return fmt.Errorf("archive exceeds max extracted size")
	}
	lr := io.LimitReader(src, *remaining+1)
	n, err := io.Copy(dst, lr)
	if err != nil {
		return err
	}
	if n > *remaining {
		return fmt.Errorf("archive exceeds max extracted size")
	}
	*remaining -= n
	return nil
}

func extractZip(path, destDir string, maxBytes int64) ([]string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	rem := maxBytes
	var files []string
	for _, f := range zr.File {
		entryName := f.Name
		if !utf8.ValidString(entryName) {
			entryName = string(textenc.ToUTF8([]byte(entryName)))
		}
		target, err := safeDestPath(destDir, entryName)
		if err != nil {
			return nil, err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return nil, err
		}
		cerr := copyLimited(out, rc, &rem)
		out.Close()
		rc.Close()
		if cerr != nil {
			return nil, cerr
		}
		files = append(files, target)
	}
	return files, nil
}

func extractTarFile(path, destDir string, maxBytes int64) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return extractTarReader(f, destDir, maxBytes)
}

func extractTarGz(path, destDir string, maxBytes int64) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gr.Close()
	return extractTarReader(gr, destDir, maxBytes)
}

func extractTarReader(r io.Reader, destDir string, maxBytes int64) ([]string, error) {
	tr := tar.NewReader(r)
	rem := maxBytes
	var files []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeDir && filepath.Clean(filepath.FromSlash(hdr.Name)) == "." {
			continue
		}
		target, err := safeDestPath(destDir, hdr.Name)
		if err != nil {
			return nil, err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return nil, err
			}
			cerr := copyLimited(out, tr, &rem)
			out.Close()
			if cerr != nil {
				return nil, cerr
			}
			files = append(files, target)
		}
	}
	return files, nil
}

func extractGzip(path, destDir string, maxBytes int64) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gr.Close()

	base := filepath.Base(path)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	if name == "" || name == base {
		name = base + ".out"
	}
	target, err := safeDestPath(destDir, name)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, err
	}
	rem := maxBytes
	cerr := copyLimited(out, gr, &rem)
	out.Close()
	if cerr != nil {
		return nil, cerr
	}
	return []string{target}, nil
}
