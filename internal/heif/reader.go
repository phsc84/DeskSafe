package heif

import (
	"bytes"
	"encoding/binary"
)

// box is one ISO BMFF box: its type and payload.
type box struct {
	typ  string
	data []byte
	off  int // payload offset in the file, for error messages
}

// boxes splits b into boxes; every size is checked against b (IM-4c).
func boxes(b []byte, base int) ([]box, error) {
	var out []box
	for pos := 0; pos < len(b); {
		if len(b)-pos < 8 {
			return nil, invalid("truncated box header at %d", base+pos)
		}
		size := uint64(be32(b[pos:]))
		typ := string(b[pos+4 : pos+8])
		hdr := 8
		switch size {
		case 1:
			if len(b)-pos < 16 {
				return nil, invalid("truncated large box at %d", base+pos)
			}
			size, hdr = binary.BigEndian.Uint64(b[pos+8:]), 16
		case 0:
			size = uint64(len(b) - pos)
		}
		if size < uint64(hdr) || size > uint64(len(b)-pos) {
			return nil, invalid("box %q at %d has size %d", typ, base+pos, size)
		}
		out = append(out, box{typ: typ, data: b[pos+hdr : pos+int(size)], off: base + pos + hdr})
		pos += int(size)
	}
	return out, nil
}

// reader reads big-endian fields and remembers the first error.
type reader struct {
	b   []byte
	pos int
	err error
	box string
}

func (r *reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 || len(r.b)-r.pos < n {
		r.err = invalid("box %q is too short", r.box)
		return false
	}
	return true
}

func (r *reader) u8() uint8 {
	if !r.need(1) {
		return 0
	}
	r.pos++
	return r.b[r.pos-1]
}

func (r *reader) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	r.pos += 2
	return binary.BigEndian.Uint16(r.b[r.pos-2:])
}

func (r *reader) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	r.pos += 4
	return binary.BigEndian.Uint32(r.b[r.pos-4:])
}

func (r *reader) uN(n int) uint64 {
	switch n {
	case 0:
		return 0
	case 4:
		return uint64(r.u32())
	case 8:
		if !r.need(8) {
			return 0
		}
		r.pos += 8
		return binary.BigEndian.Uint64(r.b[r.pos-8:])
	}
	r.err = invalid("box %q has a field size of %d bytes", r.box, n)
	return 0
}

func (r *reader) fourcc() string {
	if !r.need(4) {
		return ""
	}
	r.pos += 4
	return string(r.b[r.pos-4 : r.pos])
}

func (r *reader) cstring() string {
	if r.err != nil {
		return ""
	}
	i := bytes.IndexByte(r.b[r.pos:], 0)
	if i < 0 {
		s := string(r.b[r.pos:])
		r.pos = len(r.b)
		return s
	}
	s := string(r.b[r.pos : r.pos+i])
	r.pos += i + 1
	return s
}

func (r *reader) bytes(n int) []byte {
	if !r.need(n) {
		return nil
	}
	r.pos += n
	return r.b[r.pos-n : r.pos]
}

func (r *reader) rest() []byte {
	if r.err != nil {
		return nil
	}
	b := r.b[r.pos:]
	r.pos = len(r.b)
	return b
}

// fullBox reads version and flags.
func (r *reader) fullBox() (version uint8, flags uint32) {
	v := r.u32()
	return uint8(v >> 24), v & 0xffffff
}

func be32(b []byte) uint32 { return binary.BigEndian.Uint32(b) }
