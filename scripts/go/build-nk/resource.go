package main

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	rtVersion       = 16
	langEnglishUS   = 0x0409
	codePageUnicode = 0x04B0

	machineAMD64 = 0x8664
	machineARM64 = 0xAA64

	relAMD64Addr32NB = 3
	relARM64Addr32NB = 2

	rsrcRootOffset      = 0
	rsrcTypeOffset      = 24
	rsrcNameOffset      = 48
	rsrcDataEntryOffset = 72
	rsrcDataOffset      = 88
)

type versionInfo struct {
	version     [4]uint16
	company     string
	product     string
	description string
	copyright   string
}

func newVersionInfo(cfg config) (versionInfo, error) {
	v, err := parseVersion(cfg.version)
	if err != nil {
		return versionInfo{}, err
	}
	return versionInfo{
		version:     v,
		company:     cfg.company,
		product:     cfg.product,
		description: cfg.description,
		copyright:   cfg.copyright,
	}, nil
}

func parseVersion(text string) ([4]uint16, error) {
	var out [4]uint16
	parts := strings.Split(text, ".")
	if len(parts) == 0 || len(parts) > 4 {
		return out, fmt.Errorf("version %q must have one to four numeric parts", text)
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return out, fmt.Errorf("version %q part %d: %w", text, i+1, err)
		}
		out[i] = uint16(n)
	}
	return out, nil
}

func buildResourceObject(goarch string, info versionInfo) ([]byte, error) {
	var machine, relocation uint16
	switch goarch {
	case "amd64":
		machine = machineAMD64
		relocation = relAMD64Addr32NB
	case "arm64":
		machine = machineARM64
		relocation = relARM64Addr32NB
	default:
		return nil, fmt.Errorf("windows/%s resource objects are not supported", goarch)
	}
	version, err := buildVersionInfo(info)
	if err != nil {
		return nil, err
	}
	section, relocationOffset := buildResourceSection(version)
	return buildCOFF(machine, relocation, section, relocationOffset)
}

func buildVersionInfo(info versionInfo) ([]byte, error) {
	fixed := buildFixedFileInfo(info.version)
	stringTable, err := buildStringTable(info)
	if err != nil {
		return nil, err
	}
	stringFileInfo, err := versionBlock("StringFileInfo", nil, 0, 1, [][]byte{stringTable})
	if err != nil {
		return nil, err
	}
	translation := make([]byte, 4)
	binary.LittleEndian.PutUint32(translation, uint32(codePageUnicode)<<16|langEnglishUS)
	translationBlock, err := versionBlock("Translation", translation, 4, 0, nil)
	if err != nil {
		return nil, err
	}
	varFileInfo, err := versionBlock("VarFileInfo", nil, 0, 1, [][]byte{translationBlock})
	if err != nil {
		return nil, err
	}
	return versionBlock("VS_VERSION_INFO", fixed, uint16(len(fixed)), 0,
		[][]byte{stringFileInfo, varFileInfo})
}

func buildStringTable(info versionInfo) ([]byte, error) {
	values := [][2]string{
		{"FileDescription", info.description},
		{"FileVersion", formatVersion(info.version)},
		{"InternalName", "nk"},
		{"OriginalFilename", "nk.exe"},
		{"ProductName", info.product},
		{"ProductVersion", formatVersion(info.version)},
	}
	if info.company != "" {
		values = append(values, [2]string{"CompanyName", info.company})
	}
	if info.copyright != "" {
		values = append(values, [2]string{"LegalCopyright", info.copyright})
	}
	children := make([][]byte, 0, len(values))
	for _, value := range values {
		encoded := utf16Value(value[1])
		block, err := versionBlock(value[0], encoded, uint16(len(encoded)/2), 1, nil)
		if err != nil {
			return nil, err
		}
		children = append(children, block)
	}
	key := fmt.Sprintf("%04X%04X", langEnglishUS, codePageUnicode)
	return versionBlock(key, nil, 0, 1, children)
}

func versionBlock(key string, value []byte, valueLength, valueType uint16, children [][]byte) ([]byte, error) {
	block := make([]byte, 6)
	binary.LittleEndian.PutUint16(block[2:], valueLength)
	binary.LittleEndian.PutUint16(block[4:], valueType)
	block = append(block, utf16Value(key)...)
	block = align4(block)
	block = append(block, value...)
	block = align4(block)
	for _, child := range children {
		block = append(block, child...)
	}
	if len(block) > 0xFFFF {
		return nil, fmt.Errorf("VERSIONINFO block %q is too large: %d bytes", key, len(block))
	}
	binary.LittleEndian.PutUint16(block, uint16(len(block)))
	return block, nil
}

func buildFixedFileInfo(version [4]uint16) []byte {
	value := make([]byte, 52)
	binary.LittleEndian.PutUint32(value[0:], 0xFEEF04BD)
	binary.LittleEndian.PutUint32(value[4:], 0x00010000)
	binary.LittleEndian.PutUint32(value[8:], uint32(version[0])<<16|uint32(version[1]))
	binary.LittleEndian.PutUint32(value[12:], uint32(version[2])<<16|uint32(version[3]))
	binary.LittleEndian.PutUint32(value[16:], uint32(version[0])<<16|uint32(version[1]))
	binary.LittleEndian.PutUint32(value[20:], uint32(version[2])<<16|uint32(version[3]))
	binary.LittleEndian.PutUint32(value[24:], 0x3F)
	binary.LittleEndian.PutUint32(value[32:], 0x00040004)
	binary.LittleEndian.PutUint32(value[36:], 1)
	return value
}

func utf16Value(text string) []byte {
	units := utf16.Encode([]rune(text))
	units = append(units, 0)
	value := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(value[i*2:], unit)
	}
	return value
}

func align4(value []byte) []byte {
	for len(value)%4 != 0 {
		value = append(value, 0)
	}
	return value
}

func formatVersion(version [4]uint16) string {
	return fmt.Sprintf("%d.%d.%d.%d", version[0], version[1], version[2], version[3])
}

func buildResourceSection(version []byte) ([]byte, uint32) {
	section := make([]byte, rsrcDataOffset)
	writeResourceDirectory(section[rsrcRootOffset:], 1)
	writeResourceDirectoryEntry(section[rsrcRootOffset+16:], rtVersion, rsrcTypeOffset)

	writeResourceDirectory(section[rsrcTypeOffset:], 1)
	writeResourceDirectoryEntry(section[rsrcTypeOffset+16:], 1, rsrcNameOffset)

	writeResourceDirectory(section[rsrcNameOffset:], 1)
	// The language entry points directly to the data entry; the tree is
	// type -> id -> language -> data, three directories, no fourth level.
	writeResourceDataEntryRef(section[rsrcNameOffset+16:], langEnglishUS, rsrcDataEntryOffset)

	// IMAGE_RESOURCE_DATA_ENTRY: OffsetToData, Size, CodePage, Reserved.
	// OffsetToData is section-relative, so the single relocation targets
	// rsrcDataEntryOffset itself.
	binary.LittleEndian.PutUint32(section[rsrcDataEntryOffset:], rsrcDataOffset)
	binary.LittleEndian.PutUint32(section[rsrcDataEntryOffset+4:], uint32(len(version)))
	binary.LittleEndian.PutUint32(section[rsrcDataEntryOffset+8:], codePageUnicode)
	binary.LittleEndian.PutUint32(section[rsrcDataEntryOffset+12:], 0)
	section = append(section, version...)
	return section, rsrcDataEntryOffset
}

func writeResourceDirectory(dst []byte, entries uint16) {
	binary.LittleEndian.PutUint16(dst[12:], 0)
	binary.LittleEndian.PutUint16(dst[14:], entries)
}

func writeResourceDirectoryEntry(dst []byte, id uint32, offset uint32) {
	binary.LittleEndian.PutUint32(dst[0:], id)
	binary.LittleEndian.PutUint32(dst[4:], offset|0x80000000)
}

func writeResourceDataEntryRef(dst []byte, id uint32, offset uint32) {
	binary.LittleEndian.PutUint32(dst[0:], id)
	binary.LittleEndian.PutUint32(dst[4:], offset)
}

func buildCOFF(machine, relocation uint16, section []byte, relocationOffset uint32) ([]byte, error) {
	const (
		coffHeaderSize    = 20
		sectionHeaderSize = 40
		// Go's PE object loader (debug/pe.Reloc, binary.Read) reads each
		// relocation as VirtualAddress(4) + SymbolTableIndex(4) + Type(2).
		relocationSize = 10
		symbolSize     = 18
	)
	relocationsOffset := coffHeaderSize + sectionHeaderSize
	dataOffset := alignOffset(relocationsOffset+relocationSize, 4)
	symbolOffset := dataOffset + len(section)
	stringTableOffset := symbolOffset + symbolSize
	total := stringTableOffset + 4

	object := make([]byte, total)
	binary.LittleEndian.PutUint16(object[0:], machine)
	binary.LittleEndian.PutUint16(object[2:], 1)
	binary.LittleEndian.PutUint32(object[8:], uint32(symbolOffset))
	binary.LittleEndian.PutUint32(object[12:], 1)
	// Characteristics, same value windres.exe emits and akavel/rsrc copies.
	binary.LittleEndian.PutUint16(object[18:], 0x0104)

	sectionHeader := object[coffHeaderSize:]
	copy(sectionHeader[0:8], ".rsrc")
	binary.LittleEndian.PutUint32(sectionHeader[8:], uint32(len(section)))
	binary.LittleEndian.PutUint32(sectionHeader[16:], uint32(len(section)))
	binary.LittleEndian.PutUint32(sectionHeader[20:], uint32(dataOffset))
	binary.LittleEndian.PutUint32(sectionHeader[24:], uint32(relocationsOffset))
	binary.LittleEndian.PutUint16(sectionHeader[32:], 1)
	binary.LittleEndian.PutUint32(sectionHeader[36:], 0x40000040)

	copy(object[dataOffset:], section)
	relocationEntry := object[relocationsOffset:]
	binary.LittleEndian.PutUint32(relocationEntry[0:], relocationOffset)
	binary.LittleEndian.PutUint32(relocationEntry[4:], 0)
	// Type: the 10-byte entry ends here, inside the relocation table.
	// (Writing it 2 bytes later would corrupt the section data.)
	binary.LittleEndian.PutUint16(relocationEntry[8:], relocation)

	symbol := object[symbolOffset:]
	copy(symbol[0:8], ".rsrc")
	binary.LittleEndian.PutUint16(symbol[12:], 1)
	symbol[16] = 3

	binary.LittleEndian.PutUint32(object[stringTableOffset:], 4)
	return object, nil
}

func alignOffset(value, alignment int) int {
	remainder := value % alignment
	if remainder == 0 {
		return value
	}
	return value + alignment - remainder
}
