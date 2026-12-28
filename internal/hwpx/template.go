package hwpx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"

	"narak/internal/docir"
)

// MergeTemplate injects body's blocks at the end of tplBytes's Contents/section0.xml
// (after a page break) and replaces any {{key}} placeholders in section0.xml with
// XML-escaped values from vars. All other entries in the template archive are
// preserved, with any newly registered styles injected into Contents/header.xml.
func MergeTemplate(tplBytes []byte, body *docir.Document, vars map[string]string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(tplBytes), int64(len(tplBytes)))
	if err != nil {
		return nil, fmt.Errorf("hwpx template: open zip: %w", err)
	}

	if err := checkZipEntryCount(zr, MaxZipEntries); err != nil {
		return nil, fmt.Errorf("hwpx template: %w", err)
	}
	remaining := MaxDocDecompressedBytes
	entries := make(map[string][]byte, len(zr.File))
	order := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		data, err := readZipEntryLimited(f, min(MaxEntryDecompressedBytes, remaining))
		if err != nil {
			return nil, fmt.Errorf("hwpx template: read %s: %w", f.Name, err)
		}
		remaining -= int64(len(data))
		entries[f.Name] = data
		order = append(order, f.Name)
	}

	secRaw, ok := entries["Contents/section0.xml"]
	if !ok {
		return nil, fmt.Errorf("hwpx template: missing Contents/section0.xml")
	}
	secXML := string(secRaw)
	for k, v := range vars {
		secXML = strings.ReplaceAll(secXML, "{{"+k+"}}", docir.EscapeXML(v))
	}

	const closeTag = "</hs:sec>"
	idx := strings.LastIndex(secXML, closeTag)
	if idx < 0 {
		return nil, fmt.Errorf("hwpx template: Contents/section0.xml missing %s", closeTag)
	}

	reg := newStyleRegistry()
	if hdrRaw, hasHdr := entries["Contents/header.xml"]; hasHdr {
		reg = newStyleRegistryFor(hdrRaw)
	}
	var binItems []binItem
	var bodyBuf strings.Builder
	if body != nil {
		nd := body.Normalize()
		reg.registerTabs(nd.Tabs)
		reg.registerNumberings(nd.Numberings)
		reg.registerBullets(nd.Bullets)
		var blocks []docir.Block
		for _, s := range nd.Sections {
			blocks = append(blocks, s.Blocks...)
		}
		if len(blocks) > 0 {
			bodyBuf.WriteString(`  <hp:p id="90000" paraPrIDRef="0" styleIDRef="0" pageBreak="1" columnBreak="0" merged="0"><hp:run charPrIDRef="0"><hp:t/></hp:run></hp:p>` + "\n")
			writeBlocksXML(&bodyBuf, blocks, reg, &binItems, 90001, "")
		}
	}

	mergedSec := secXML[:idx] + bodyBuf.String() + secXML[idx:]
	entries["Contents/section0.xml"] = []byte(mergedSec)

	if hdrRaw, hasHdr := entries["Contents/header.xml"]; hasHdr {
		entries["Contents/header.xml"] = injectHeaderStyles(hdrRaw, reg)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range order {
		method := zip.Deflate
		if name == "mimetype" || name == "version.xml" {
			method = zip.Store
		}
		if err := docir.AddZipEntry(zw, name, method, entries[name]); err != nil {
			return nil, err
		}
	}
	for _, bi := range binItems {
		if err := docir.AddZipEntry(zw, bi.href, zip.Deflate, bi.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("hwpx template: close zip: %w", err)
	}
	return buf.Bytes(), nil
}

// TemplateSlots returns the unique {{slot}} placeholder names found in
// tplBytes's Contents/section0.xml in order of first appearance.
func TemplateSlots(tplBytes []byte) ([]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(tplBytes), int64(len(tplBytes)))
	if err != nil {
		return nil, fmt.Errorf("hwpx template: open zip: %w", err)
	}
	for _, f := range zr.File {
		if f.Name != "Contents/section0.xml" {
			continue
		}
		data, err := readZipEntryLimited(f, MaxEntryDecompressedBytes)
		if err != nil {
			return nil, fmt.Errorf("hwpx template: read %s: %w", f.Name, err)
		}
		s := string(data)
		seen := make(map[string]bool)
		var slots []string
		for {
			i := strings.Index(s, "{{")
			if i < 0 {
				break
			}
			s = s[i+2:]
			j := strings.Index(s, "}}")
			if j < 0 {
				break
			}
			name := strings.TrimSpace(s[:j])
			if name != "" && !seen[name] {
				seen[name] = true
				slots = append(slots, name)
			}
			s = s[j+2:]
		}
		return slots, nil
	}
	return nil, fmt.Errorf("hwpx template: missing Contents/section0.xml")
}
