package cfb

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"
)

const (
	sectSizeV3     = 512
	miniSectSizeV3 = 64
	miniCutoffV3   = 4096
	dirEntSize     = 128
	entsPerSec     = sectSizeV3 / dirEntSize // 4

	wNoStream   uint32 = 0xFFFFFFFF
	wFreeSect   uint32 = 0xFFFFFFFF
	wEndOfChain uint32 = 0xFFFFFFFE
	wFatSect    uint32 = 0xFFFFFFFD
)

// Writer builds a deterministic MS-CFB v3 (512-byte sector) compound file.
type Writer struct {
	root *writeNode
}

type writeNode struct {
	name     string
	objType  byte // 5=root, 1=storage, 2=stream
	data     []byte
	children []*writeNode
}

// NewWriter creates an empty CFB writer with a Root Entry.
func NewWriter() *Writer {
	return &Writer{
		root: &writeNode{
			name:    "Root Entry",
			objType: 5,
		},
	}
}

// AddStream adds a stream at a slash-separated path (e.g. "FileHeader" or
// "BodyText/Section0"), creating intermediate storage nodes as needed.
func (w *Writer) AddStream(path string, data []byte) error {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return fmt.Errorf("cfb: empty stream path")
	}
	cur := w.root
	for i := 0; i < len(parts)-1; i++ {
		cur = cur.ensureStorage(parts[i])
	}
	name := parts[len(parts)-1]
	cp := make([]byte, len(data))
	copy(cp, data)
	cur.children = append(cur.children, &writeNode{
		name:    name,
		objType: 2,
		data:    cp,
	})
	return nil
}

func (n *writeNode) ensureStorage(name string) *writeNode {
	for _, ch := range n.children {
		if ch.objType == 1 && strings.EqualFold(ch.name, name) {
			return ch
		}
	}
	st := &writeNode{name: name, objType: 1}
	n.children = append(n.children, st)
	return st
}

type flatNode struct {
	node       *writeNode
	id         uint32
	left       uint32
	right      uint32
	child      uint32
	startSect  uint32
	streamSize uint64
}

// Bytes serializes the compound file into a deterministic CFB v3 byte slice.
func (w *Writer) Bytes() ([]byte, error) {
	// Flatten directory tree and build balanced BST links per parent.
	var nodes []*flatNode
	var flatten func(n *writeNode) uint32
	flatten = func(n *writeNode) uint32 {
		id := uint32(len(nodes))
		fn := &flatNode{
			node:       n,
			id:         id,
			left:       wNoStream,
			right:      wNoStream,
			child:      wNoStream,
			startSect:  wEndOfChain,
			streamSize: uint64(len(n.data)),
		}
		nodes = append(nodes, fn)

		if len(n.children) > 0 {
			sorted := make([]*writeNode, len(n.children))
			copy(sorted, n.children)
			sort.Slice(sorted, func(i, j int) bool {
				return compareNames(sorted[i].name, sorted[j].name) < 0
			})
			childIDs := make([]uint32, len(sorted))
			for i, ch := range sorted {
				childIDs[i] = flatten(ch)
			}
			fn.child = buildBST(nodes, childIDs)
		}
		return id
	}
	flatten(w.root)

	// Allocate sectors:
	// 1) Stream data sectors
	// 2) Directory sectors
	// 3) FAT sectors (up to 109 FAT sectors fit directly in header DIFAT)
	var sectors [][]byte
	var fat []uint32

	allocChain := func(data []byte) uint32 {
		if len(data) == 0 {
			return wEndOfChain
		}
		nSect := divRoundUp(len(data), sectSizeV3)
		start := uint32(len(sectors))
		for i := 0; i < nSect; i++ {
			sec := make([]byte, sectSizeV3)
			lo := i * sectSizeV3
			hi := lo + sectSizeV3
			if hi > len(data) {
				hi = len(data)
			}
			copy(sec, data[lo:hi])
			sectors = append(sectors, sec)
			if i+1 < nSect {
				fat = append(fat, start+uint32(i)+1)
			} else {
				fat = append(fat, wEndOfChain)
			}
		}
		return start
	}

	// 1) Allocate regular streams (>= 4096) in FAT, small streams (< 4096) in MiniStream.
	var miniData bytes.Buffer
	var miniFAT []uint32

	allocMiniChain := func(data []byte) uint32 {
		if len(data) == 0 {
			return wEndOfChain
		}
		nMini := divRoundUp(len(data), miniSectSizeV3)
		start := uint32(len(miniFAT))
		for i := 0; i < nMini; i++ {
			sec := make([]byte, miniSectSizeV3)
			lo := i * miniSectSizeV3
			hi := lo + miniSectSizeV3
			if hi > len(data) {
				hi = len(data)
			}
			copy(sec, data[lo:hi])
			miniData.Write(sec)
			if i+1 < nMini {
				miniFAT = append(miniFAT, start+uint32(i)+1)
			} else {
				miniFAT = append(miniFAT, wEndOfChain)
			}
		}
		return start
	}

	for _, fn := range nodes {
		if fn.node.objType == 2 && len(fn.node.data) > 0 {
			if len(fn.node.data) < miniCutoffV3 {
				fn.startSect = allocMiniChain(fn.node.data)
			} else {
				fn.startSect = allocChain(fn.node.data)
			}
		}
	}

	// Store MiniStream in Root Entry (nodes[0]) and build MiniFAT sectors.
	miniFatStart := wEndOfChain
	miniFatCount := uint32(0)
	if miniData.Len() > 0 {
		nodes[0].startSect = allocChain(miniData.Bytes())
		nodes[0].streamSize = uint64(miniData.Len())

		entriesPerSect := sectSizeV3 / 4 // 128
		for len(miniFAT)%entriesPerSect != 0 {
			miniFAT = append(miniFAT, wFreeSect)
		}
		mfBytes := make([]byte, len(miniFAT)*4)
		for i, v := range miniFAT {
			binary.LittleEndian.PutUint32(mfBytes[i*4:], v)
		}
		miniFatStart = allocChain(mfBytes)
		miniFatCount = uint32(len(miniFAT) / entriesPerSect)
	}

	// Build directory stream.
	dirSects := divRoundUp(len(nodes), entsPerSec)
	dirBuf := make([]byte, dirSects*sectSizeV3)
	for i, fn := range nodes {
		writeDirEntry(dirBuf[i*dirEntSize:(i+1)*dirEntSize], fn)
	}
	dirStart := allocChain(dirBuf)

	// Compute number of FAT sectors needed (fixed-point iteration).
	entriesPerFAT := sectSizeV3 / 4 // 128
	fatSects := 1
	for {
		total := len(fat) + fatSects
		need := divRoundUp(total, entriesPerFAT)
		if need <= fatSects {
			break
		}
		fatSects = need
	}
	if fatSects > 109 {
		return nil, fmt.Errorf("cfb: too many FAT sectors (%d > 109)", fatSects)
	}

	fatStart := uint32(len(sectors))
	for i := 0; i < fatSects; i++ {
		fat = append(fat, wFatSect)
	}
	// Pad FAT to full sectors with freeSect.
	for len(fat)%entriesPerFAT != 0 {
		fat = append(fat, wFreeSect)
	}
	for i := 0; i < fatSects; i++ {
		sec := make([]byte, sectSizeV3)
		for j := 0; j < entriesPerFAT; j++ {
			binary.LittleEndian.PutUint32(sec[j*4:], fat[i*entriesPerFAT+j])
		}
		sectors = append(sectors, sec)
	}

	// Build 512-byte CFB v3 header.
	hdr := make([]byte, sectSizeV3)
	copy(hdr[0:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	binary.LittleEndian.PutUint16(hdr[0x18:], 0x003E) // minor version
	binary.LittleEndian.PutUint16(hdr[0x1A:], 0x0003) // major version 3
	binary.LittleEndian.PutUint16(hdr[0x1C:], 0xFFFE) // little-endian BOM
	binary.LittleEndian.PutUint16(hdr[0x1E:], 9)      // sector shift (512)
	binary.LittleEndian.PutUint16(hdr[0x20:], 6)      // mini sector shift (64)
	binary.LittleEndian.PutUint32(hdr[0x2C:], uint32(fatSects))
	binary.LittleEndian.PutUint32(hdr[0x30:], dirStart)
	binary.LittleEndian.PutUint32(hdr[0x38:], miniCutoffV3) // miniCutoff = 4096 (Windows OLE32 required)
	binary.LittleEndian.PutUint32(hdr[0x3C:], miniFatStart)
	binary.LittleEndian.PutUint32(hdr[0x40:], miniFatCount)
	binary.LittleEndian.PutUint32(hdr[0x44:], wEndOfChain) // difatStart
	binary.LittleEndian.PutUint32(hdr[0x48:], 0)           // difatCount

	for i := 0; i < 109; i++ {
		v := wFreeSect
		if i < fatSects {
			v = fatStart + uint32(i)
		}
		binary.LittleEndian.PutUint32(hdr[0x4C+i*4:], v)
	}

	var out bytes.Buffer
	out.Grow((1 + len(sectors)) * sectSizeV3)
	out.Write(hdr)
	for _, s := range sectors {
		out.Write(s)
	}
	return out.Bytes(), nil
}

func buildBST(nodes []*flatNode, ids []uint32) uint32 {
	if len(ids) == 0 {
		return wNoStream
	}
	mid := len(ids) / 2
	rootID := ids[mid]
	nodes[rootID].left = buildBST(nodes, ids[:mid])
	nodes[rootID].right = buildBST(nodes, ids[mid+1:])
	return rootID
}

func writeDirEntry(dst []byte, fn *flatNode) {
	u16 := utf16.Encode([]rune(fn.node.name))
	if len(u16) > 31 {
		u16 = u16[:31]
	}
	for i, c := range u16 {
		binary.LittleEndian.PutUint16(dst[i*2:], c)
	}
	// Null terminator is already 0; name byte length includes null terminator.
	binary.LittleEndian.PutUint16(dst[0x40:], uint16((len(u16)+1)*2))
	dst[0x42] = fn.node.objType
	dst[0x43] = 1 // black node
	binary.LittleEndian.PutUint32(dst[0x44:], fn.left)
	binary.LittleEndian.PutUint32(dst[0x48:], fn.right)
	binary.LittleEndian.PutUint32(dst[0x4C:], fn.child)
	binary.LittleEndian.PutUint32(dst[0x74:], fn.startSect)
	binary.LittleEndian.PutUint64(dst[0x78:], fn.streamSize)
}
