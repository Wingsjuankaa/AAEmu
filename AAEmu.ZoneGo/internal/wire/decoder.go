package wire

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf8"
)

// Decoder is a bounded cursor. Failed reads never advance beyond the input and
// poison the whole decode; callers publish state only after Done succeeds.
type Decoder struct {
	data []byte
	pos  int
	err  error
}

func NewDecoder(b []byte) *Decoder { return &Decoder{data: b} }
func (d *Decoder) Fail()           { d.err = ErrBody }
func (d *Decoder) Err() error      { return d.err }
func (d *Decoder) Pos() int        { return d.pos }
func (d *Decoder) Done() bool      { return d.err == nil && d.pos == len(d.data) }
func (d *Decoder) Take(n int) []byte {
	if d.err != nil || n < 0 || n > len(d.data)-d.pos {
		d.Fail()
		return nil
	}
	b := d.data[d.pos : d.pos+n]
	d.pos += n
	return b
}
func (d *Decoder) U8() byte {
	b := d.Take(1)
	if b == nil {
		return 0
	}
	return b[0]
}
func (d *Decoder) U16() uint16 {
	b := d.Take(2)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}
func (d *Decoder) U24() uint32 {
	b := d.Take(3)
	if b == nil {
		return 0
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
}
func (d *Decoder) U32() uint32 {
	b := d.Take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}
func (d *Decoder) U64() uint64 {
	b := d.Take(8)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}
func (d *Decoder) F32() float32 {
	v := math.Float32frombits(d.U32())
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		d.Fail()
	}
	return v
}
func (d *Decoder) Bool() bool { return d.U8() != 0 }
func (d *Decoder) Text() string {
	n := d.U16()
	if n > 32767 {
		d.Fail()
		return ""
	}
	b := d.Take(int(n))
	if !utf8.Valid(b) {
		d.Fail()
	}
	return strings.Trim(string(b), "\x00")
}
func (d *Decoder) PISC(count int) []uint32 {
	if count < 0 || count > 1024 {
		d.Fail()
		return nil
	}
	values := make([]uint32, count)
	for i := 0; i < count; i += 4 {
		pish := d.U8()
		for j := 0; j < min(4, count-i); j++ {
			n := ((pish >> (2 * j)) & 3) + 1
			for k := byte(0); k < n; k++ {
				values[i+j] |= uint32(d.U8()) << (8 * k)
			}
		}
	}
	return values
}

type Position struct {
	Raw     [11]byte
	X, Y, Z float32
}

func (d *Decoder) Position() Position {
	var p Position
	b := d.Take(11)
	if b == nil {
		return p
	}
	copy(p.Raw[:], b)
	p.X = 8 * float32(binary.LittleEndian.Uint32(b)) / 4096
	p.Y = 8 * float32(binary.LittleEndian.Uint32(b[4:])) / 4096
	if b[10]&0x80 != 0 {
		p.X = -p.X
	}
	if b[10]&0x40 != 0 {
		p.Y = -p.Y
	}
	z := uint32(b[8]) | uint32(b[9])<<8 | uint32(b[10]&0x3f)<<16
	p.Z = float32(math.RoundToEven((float64(z)*0.00000023841858*4196-100)*10000) / 10000)
	return p
}
