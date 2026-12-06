package wire

import (
	"reflect"
	"testing"
)

func TestPISCWidthsAndSignedLengthString(t *testing.T) {
	// PacketStream WritePisc's four 2-bit widths: 1,2,3,4 bytes.
	d := NewDecoder([]byte{0xe4, 1, 0, 1, 0, 0, 1, 0xff, 0xff, 0xff, 0xff})
	if got := d.PISC(4); !d.Done() || !reflect.DeepEqual(got, []uint32{1, 256, 65536, 0xffffffff}) {
		t.Fatalf("PISC: %v %v", got, d.Err())
	}
	for _, b := range [][]byte{{0xe4}, {0xe4, 1, 0, 1}, {0xff, 0xff}, {2, 0, 0xc0, 0x80}} {
		d := NewDecoder(b)
		_ = d.Text()
		if d.Done() {
			t.Fatal("invalid text accepted")
		}
	}
	d = NewDecoder([]byte{4, 0, 0, 0xc3, 0xb1, 0})
	if s := d.Text(); s != "ñ" || !d.Done() {
		t.Fatalf("UTF-8/trim: %q", s)
	}
}
