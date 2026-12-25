package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// ValidatePackageRefs verifies that required OWPML package entries and all
// manifest items declared in Contents/content.hpf exist in the HWPX archive.
func ValidatePackageRefs(hwpxBytes []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(hwpxBytes), int64(len(hwpxBytes)))
	if err != nil {
		return fmt.Errorf("hwpx: open zip: %w", err)
	}
	entries := make(map[string]bool, len(zr.File))
	var contentHPF *zip.File
	hasSection := false
	for _, f := range zr.File {
		entries[f.Name] = true
		if f.Name == "Contents/content.hpf" {
			contentHPF = f
		}
		if strings.HasPrefix(f.Name, "Contents/section") && strings.HasSuffix(f.Name, ".xml") {
			hasSection = true
		}
	}
	if contentHPF == nil {
		return fmt.Errorf("hwpx: missing required entry Contents/content.hpf")
	}
	if !entries["Contents/header.xml"] {
		return fmt.Errorf("hwpx: missing required entry Contents/header.xml")
	}
	if !hasSection {
		return fmt.Errorf("hwpx: missing required Contents/section*.xml entry")
	}
	rc, err := contentHPF.Open()
	if err != nil {
		return fmt.Errorf("hwpx: open Contents/content.hpf: %w", err)
	}
	data, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		return fmt.Errorf("hwpx: read Contents/content.hpf: %w", err)
	}
	var pkg struct {
		Items []struct {
			Href string `xml:"href,attr"`
		} `xml:"manifest>item"`
	}
	if err := xml.Unmarshal(data, &pkg); err != nil {
		return fmt.Errorf("hwpx: parse Contents/content.hpf: %w", err)
	}
	for _, item := range pkg.Items {
		if item.Href == "" {
			continue
		}
		href := strings.TrimPrefix(item.Href, "/")
		if !entries[href] && !entries["Contents/"+href] {
			return fmt.Errorf("hwpx: manifest href %q missing from package", item.Href)
		}
	}
	return nil
}
