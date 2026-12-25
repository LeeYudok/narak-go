package hwp

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// BinImage is a decoded embedded raster image from an HWP 5.0 BinData storage.
type BinImage struct {
	Name string
	Ext  string
	Data []byte
}

func isRasterImageExt(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), ".")) {
	case "png", "jpg", "jpeg", "gif", "bmp", "webp":
		return true
	default:
		return false
	}
}

// ExtractImages returns all embedded raster images from the document's BinData
// storage, decompressed when necessary and sorted deterministically by name.
func (d *Document) ExtractImages() []BinImage {
	if d == nil || len(d.BinData) == 0 {
		return nil
	}
	styles := DecodeDocStyles(d.DocInfo)
	seen := make(map[string]bool)
	var out []BinImage

	for _, entry := range styles.BinData {
		ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(entry.Extension), "."))
		if !isRasterImageExt(ext) {
			continue
		}
		data, ok := resolveBinData(d.BinData, entry, d.Header.Compressed())
		if !ok || len(data) == 0 {
			continue
		}
		name := fmt.Sprintf("BIN%04X.%s", entry.StorageID, ext)
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, BinImage{Name: name, Ext: ext, Data: data})
	}

	keys := make([]string, 0, len(d.BinData))
	for k := range d.BinData {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		base := filepath.Base(k)
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(base), "."))
		if !isRasterImageExt(ext) {
			continue
		}
		key := strings.ToLower(base)
		if seen[key] {
			continue
		}
		raw := d.BinData[k]
		if len(raw) == 0 {
			continue
		}
		data := raw
		if d.Header.Compressed() {
			if dec, err := inflateLimited(raw, k, MaxEntryDecompressedBytes); err == nil && len(dec) > 0 {
				data = dec
			}
		}
		seen[key] = true
		out = append(out, BinImage{Name: base, Ext: ext, Data: data})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
