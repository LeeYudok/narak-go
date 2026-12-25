package archive

import (
	"encoding/binary"
	"errors"
)

var errLZ = errors.New("invalid 7z LZMA stream")

// The range decoder consumes one chunk. Probabilities persist across LZMA2
// chunks unless the control byte explicitly resets the model.
type rangeDecoder struct {
	src        []byte
	code, span uint32
	bad        bool
}

func (r *rangeDecoder) normalize() {
	if r.span < 1<<24 {
		if len(r.src) == 0 {
			r.bad = true
			return
		}
		r.span <<= 8
		r.code = r.code<<8 | uint32(r.src[0])
		r.src = r.src[1:]
	}
}
func (r *rangeDecoder) bit(p *uint16) int {
	bound := (r.span >> 11) * uint32(*p)
	v := 0
	if r.code < bound {
		r.span = bound
		*p += (2048 - *p) >> 5
	} else {
		r.span -= bound
		r.code -= bound
		*p -= *p >> 5
		v = 1
	}
	r.normalize()
	return v
}
func (r *rangeDecoder) tree(p []uint16, n int) int {
	x := 1
	for range n {
		x = x*2 + r.bit(&p[x])
	}
	return x - (1 << n)
}
func (r *rangeDecoder) reverse(p []uint16, n int) uint32 {
	x := 1
	var v uint32
	for i := range n {
		b := r.bit(&p[x-1])
		x = x*2 + b
		v |= uint32(b) << i
	}
	return v
}
func (r *rangeDecoder) length(p []uint16, pos int) int {
	if r.bit(&p[0]) == 0 {
		return 2 + r.tree(p[2+pos*8:], 3)
	}
	if r.bit(&p[1]) == 0 {
		return 10 + r.tree(p[130+pos*8:], 3)
	}
	return 18 + r.tree(p[258:], 8)
}

type lzModel struct {
	lc, lp, pb, state, base int
	rep                     [4]uint32
	probs                   []uint16
}

func (m *lzModel) reset(prop byte, second bool) error {
	m.lc = int(prop) % 9
	m.lp = int(prop) / 9 % 5
	m.pb = int(prop) / 45
	if m.pb > 4 || second && m.lc+m.lp > 4 {
		return errLZ
	}
	m.state = 0
	m.rep = [4]uint32{}
	m.probs = make([]uint16, 2048+(768<<(m.lc+m.lp)))
	for i := range m.probs {
		m.probs[i] = 1024
	}
	return nil
}

// Distances are stored minus one. The four most recent matches can be
// referenced again without coding another distance.
func (r *rangeDecoder) distance(p []uint16, n int) uint32 {
	slot := r.tree(p[min(n-2, 3)*64:], 6)
	if slot < 4 {
		return uint32(slot)
	}
	bits := slot/2 - 1
	d := uint32(2+slot%2) << bits
	if slot < 14 {
		return d + r.reverse(p[256+int(d)-slot:], bits)
	}
	for i := bits - 1; i >= 4; i-- {
		r.span >>= 1
		if r.code >= r.span {
			r.code -= r.span
			d |= 1 << i
		}
		r.normalize()
	}
	return d + r.reverse(p[370:], 4)
}

func (m *lzModel) chunk(src, out []byte, end int) ([]byte, error) {
	if len(src) < 5 || src[0] != 0 || m.probs == nil {
		return nil, errLZ
	}
	r := rangeDecoder{src: src[5:], span: 0xffffffff, code: binary.BigEndian.Uint32(src[1:])}
	p := m.probs
	for len(out) < end && !r.bad {
		pos := len(out) - m.base
		ps := pos & ((1 << m.pb) - 1)
		s := m.state
		if r.bit(&p[s*16+ps]) == 0 {
			prev := 0
			if pos > 0 {
				prev = int(out[len(out)-1])
			}
			ctx := ((pos & ((1 << m.lp) - 1)) << m.lc) + (prev >> (8 - m.lc))
			lit := p[2048+768*ctx:]
			x := 1
			if s >= 7 {
				if uint64(m.rep[0]) >= uint64(pos) {
					return nil, errLZ
				}
				match := out[len(out)-1-int(m.rep[0])]
				for x < 256 {
					b := int(match >> 7)
					match <<= 1
					v := r.bit(&lit[256+b*256+x])
					x = x*2 + v
					if b != v {
						break
					}
				}
			}
			for x < 256 {
				x = x*2 + r.bit(&lit[x])
			}
			out = append(out, byte(x))
			m.state = [12]int{0, 0, 0, 0, 1, 2, 3, 4, 5, 6, 4, 5}[s]
			continue
		}
		n := 0
		if r.bit(&p[192+s]) == 0 {
			n = r.length(p[432:], ps)
			d := r.distance(p[1460:], n)
			m.rep = [4]uint32{d, m.rep[0], m.rep[1], m.rep[2]}
			m.state = 7
			if s >= 7 {
				m.state = 10
			}
		} else {
			if r.bit(&p[204+s]) == 0 {
				if r.bit(&p[240+s*16+ps]) == 0 {
					n = 1
					m.state = 9
					if s >= 7 {
						m.state = 11
					}
				}
			} else {
				i := 1
				if r.bit(&p[216+s]) != 0 {
					i = 2 + r.bit(&p[228+s])
				}
				d := m.rep[i]
				copy(m.rep[1:], m.rep[:i])
				m.rep[0] = d
			}
			if n == 0 {
				n = r.length(p[946:], ps)
				m.state = 8
				if s >= 7 {
					m.state = 11
				}
			}
		}
		if n > end-len(out) || uint64(m.rep[0]) >= uint64(pos) {
			return nil, errLZ
		}
		for range n {
			out = append(out, out[len(out)-1-int(m.rep[0])])
		}
	}
	if r.bad {
		return nil, errLZ
	}
	return out, nil
}

func decodeLZ(src, props []byte, size int, second bool) ([]byte, error) {
	var m lzModel
	out := make([]byte, 0, min(size, 65536))
	if !second {
		if len(props) != 5 || m.reset(props[0], false) != nil {
			return nil, errLZ
		}
		return m.chunk(src, out, size)
	}
	if len(props) != 1 || props[0] > 40 {
		return nil, errLZ
	}
	var prop byte
	needDict, needProp, needReset := true, true, true
	for len(src) > 0 {
		c := src[0]
		src = src[1:]
		if c == 0 {
			if len(out) != size || len(src) != 0 {
				return nil, errLZ
			}
			return out, nil
		}
		if len(src) < 2 {
			return nil, errLZ
		}
		if c == 1 || c >= 224 {
			m.base = len(out)
			needDict = false
			needProp = true
		}
		if needDict {
			return nil, errLZ
		}
		n := int(binary.BigEndian.Uint16(src)) + 1
		src = src[2:]
		if c <= 2 {
			if n > len(src) || n > size-len(out) {
				return nil, errLZ
			}
			out = append(out, src[:n]...)
			src = src[n:]
			needReset = true
			continue
		}
		if c < 128 || len(src) < 2 {
			return nil, errLZ
		}
		n += int(c&31) << 16
		packed := int(binary.BigEndian.Uint16(src)) + 1
		src = src[2:]
		if c >= 192 {
			if len(src) == 0 {
				return nil, errLZ
			}
			prop = src[0]
			src = src[1:]
			needProp = false
		}
		if c >= 160 {
			if needProp || m.reset(prop, true) != nil {
				return nil, errLZ
			}
			needReset = false
		}
		if needReset || packed > len(src) || n > size-len(out) {
			return nil, errLZ
		}
		var err error
		out, err = m.chunk(src[:packed], out, len(out)+n)
		if err != nil {
			return nil, err
		}
		src = src[packed:]
	}
	return nil, errLZ
}
