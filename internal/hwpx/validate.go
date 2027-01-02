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
	data, err := readZipEntryLimited(contentHPF, MaxEntryDecompressedBytes)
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

// ValidateStructure checks package references and the XML document envelopes.
func ValidateStructure(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if err := checkZipEntryCount(zr, MaxZipEntries); err != nil {
		return err
	}
	if err := ValidatePackageRefs(data); err != nil {
		return err
	}
	names := make(map[string]bool, len(zr.File))
	remaining := MaxDocDecompressedBytes
	for _, file := range zr.File {
		if names[file.Name] {
			return fmt.Errorf("hwpx: duplicate package entry %q", file.Name)
		}
		names[file.Name] = true
		if !strings.HasSuffix(file.Name, ".xml") && !strings.HasSuffix(file.Name, ".hpf") {
			continue
		}
		xmlData, err := readZipEntryLimited(file, min(MaxEntryDecompressedBytes, remaining))
		if err != nil {
			return fmt.Errorf("hwpx: %s: %w", file.Name, err)
		}
		remaining -= int64(len(xmlData))
		if err := validateXMLDocument(xmlData); err != nil {
			return fmt.Errorf("hwpx: %s: %w", file.Name, err)
		}
	}
	return nil
}

func validateXMLDocument(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	depth, roots := 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(t)) != "" {
				return fmt.Errorf("text outside XML root element")
			}
		}
	}
	if roots != 1 {
		return fmt.Errorf("expected exactly one XML root element")
	}
	return nil
}
