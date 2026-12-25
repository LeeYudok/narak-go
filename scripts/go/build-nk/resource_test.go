package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestParseVersion(t *testing.T) {
	got, err := parseVersion("1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	want := [4]uint16{1, 2, 3, 4}
	if got != want {
		t.Fatalf("parseVersion = %v, want %v", got, want)
	}
}

func TestBuildResourceObjectDeterministic(t *testing.T) {
	info, err := newVersionInfo(config{
		product:     defaultProduct,
		description: defaultDescription,
		version:     defaultVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := buildResourceObject("amd64", info)
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildResourceObject("amd64", info)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("resource objects differ for identical input")
	}
	if got := binary.LittleEndian.Uint16(first[0:]); got != machineAMD64 {
		t.Fatalf("machine = %#x, want %#x", got, machineAMD64)
	}
	if got := binary.LittleEndian.Uint32(first[8:]); got == 0 {
		t.Fatal("symbol table offset is zero")
	}
}

func TestVersionInfoOptionalCompanyCopyright(t *testing.T) {
	info, err := newVersionInfo(config{
		product:     defaultProduct,
		description: defaultDescription,
		version:     defaultVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	value, err := buildVersionInfo(info)
	if err != nil {
		t.Fatal(err)
	}
	if int(binary.LittleEndian.Uint16(value[0:])) != len(value) {
		t.Fatalf("VERSIONINFO length = %d, actual %d", binary.LittleEndian.Uint16(value[0:]), len(value))
	}
	if bytes.Contains(value, utf16Value("CompanyName")) {
		t.Fatal("VERSIONINFO contains CompanyName key without a company value")
	}
	if bytes.Contains(value, utf16Value("LegalCopyright")) {
		t.Fatal("VERSIONINFO contains LegalCopyright key without a copyright value")
	}

	info.company = "TestCompany"
	info.copyright = "TestCopyright"
	value, err = buildVersionInfo(info)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(value, utf16Value("TestCompany")) {
		t.Fatal("VERSIONINFO does not contain the UTF-16 company name")
	}
	if !bytes.Contains(value, utf16Value("TestCopyright")) {
		t.Fatal("VERSIONINFO does not contain the UTF-16 copyright")
	}
}

func TestResourceDataEntryPointsToVersionPayload(t *testing.T) {
	info, err := newVersionInfo(config{
		product:     defaultProduct,
		description: defaultDescription,
		version:     defaultVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	version, err := buildVersionInfo(info)
	if err != nil {
		t.Fatal(err)
	}
	section, relocationOffset := buildResourceSection(version)
	if relocationOffset != rsrcDataEntryOffset {
		t.Fatalf("relocation offset = %d, want %d (OffsetToData field)", relocationOffset, rsrcDataEntryOffset)
	}
	if got := int(binary.LittleEndian.Uint32(section[rsrcDataEntryOffset:])); got != rsrcDataOffset {
		t.Fatalf("resource data offset = %d, want %d", got, rsrcDataOffset)
	}
	if got := int(binary.LittleEndian.Uint32(section[rsrcDataEntryOffset+4:])); got != len(version) {
		t.Fatalf("resource data size = %d, want %d", got, len(version))
	}
	if got := int(binary.LittleEndian.Uint32(section[rsrcDataEntryOffset+8:])); got != codePageUnicode {
		t.Fatalf("resource code page = %#x, want %#x", got, codePageUnicode)
	}
}

// TestResourceDirectoryChain pins the Windows tree shape:
// root -> type -> id -> language -> data entry (three directories).
func TestResourceDirectoryChain(t *testing.T) {
	info, err := newVersionInfo(config{
		product:     defaultProduct,
		description: defaultDescription,
		version:     defaultVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	version, err := buildVersionInfo(info)
	if err != nil {
		t.Fatal(err)
	}
	section, _ := buildResourceSection(version)

	dirents := func(base int) (id uint32, next uint32) {
		e := section[base+16:]
		return binary.LittleEndian.Uint32(e), binary.LittleEndian.Uint32(e[4:])
	}

	if _, n := dirents(rsrcRootOffset); n != rsrcTypeOffset|0x80000000 {
		t.Fatalf("root entry = %#x, want type dir %#x", n, rsrcTypeOffset|0x80000000)
	}
	if _, n := dirents(rsrcTypeOffset); n != rsrcNameOffset|0x80000000 {
		t.Fatalf("type entry = %#x, want id dir %#x", n, rsrcNameOffset|0x80000000)
	}
	id, n := dirents(rsrcNameOffset)
	if id != uint32(langEnglishUS) || n != rsrcDataEntryOffset {
		t.Fatalf("language entry = (%#x, %#x), want (%#x, %#x) data entry",
			id, n, uint32(langEnglishUS), rsrcDataEntryOffset)
	}
	if n&0x80000000 != 0 {
		t.Fatal("language entry must not have the subdirectory flag")
	}
}
