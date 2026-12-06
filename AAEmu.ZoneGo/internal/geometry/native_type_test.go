package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"
)

// The r575 native reader loads a little-endian word at record offset 56.
// These fixtures keep the following two flag bytes distinct from both type bytes.
func TestNativeTypeWordPreservesRecordAndCanonicalBytes(t *testing.T) {
	for _, want := range []uint16{0x0002, 0x0004, 0x0102, 0x0202, 0x0402, 0xff02, 0x0104, 0x0204, 0x0404, 0xff04, 0x8000, 0xffff} {
		t.Run(fmt.Sprintf("%04x", want), func(t *testing.T) {
			b, _ := squareBytes()
			for row := 0; row < 2; row++ {
				at := 32 + row*60
				binary.LittleEndian.PutUint16(b[at+56:], want)
				b[at+58], b[at+59] = byte(0xa5+row), byte(0x5a-row)
			}
			g, err := parseNetMission(b)
			if err != nil {
				t.Fatal(err)
			}
			for row := 0; row < 2; row++ {
				n, err := g.Node(row)
				if err != nil {
					t.Fatal(err)
				}
				if uint16(n.Type) != want || n.Flags0 != byte(0xa5+row) || n.Flags1 != byte(0x5a-row) {
					t.Errorf("row %d: type=%04x flags=%02x,%02x; want type=%04x and distinct trailing flags", row, n.Type, n.Flags0, n.Flags1, want)
				}
				var encoded bytes.Buffer
				if err := binary.Write(&encoded, binary.LittleEndian, n); err != nil {
					t.Fatal(err)
				}
				if encoded.Len() != 60 || !bytes.Equal(encoded.Bytes(), b[32+row*60:32+(row+1)*60]) {
					t.Errorf("row %d: node no longer serializes to its exact 60 source bytes", row)
				}
			}
			// IDs already ascend and the fixture's link booleans are zero, so the
			// independent canonical reference is the entire original byte stream.
			wantHash := sha256.Sum256(b)
			got, err := g.CanonicalSHA256()
			if err != nil || got != hex.EncodeToString(wantHash[:]) {
				t.Fatalf("complete canonical bytes differ: %s %v", got, err)
			}
		})
	}
}

func TestNativeTypeHighWordCannotAliasTriangle(t *testing.T) {
	for _, high := range []byte{0x01, 0x02, 0x04, 0xff} {
		t.Run(fmt.Sprintf("%02x02", high), func(t *testing.T) {
			b, v := squareBytes()
			b[32+57] = high
			g, err := parseNetMission(b)
			if err != nil {
				t.Fatal(err)
			}
			verts, err := parseVertices(v)
			if err != nil {
				t.Fatal(err)
			}
			if m, err := NewNavMesh(g, verts); m != nil || !errors.Is(err, ErrGeometry) {
				t.Errorf("strict mesh accepted unsupported type %02x02: mesh=%v err=%v", high, m != nil, err)
			}
			if m, _, err := NewTriangleProfile(g, verts); m != nil || !errors.Is(err, ErrGeometry) {
				t.Errorf("mixed profile accepted unsupported type %02x02: mesh=%v err=%v", high, m != nil, err)
			}
		})
	}
}

func TestNativeTypeHighWordCannotAliasExcludedType4(t *testing.T) {
	for _, high := range []byte{0x01, 0x02, 0x04, 0xff} {
		t.Run(fmt.Sprintf("%02x04", high), func(t *testing.T) {
			b, v := mixedGraphBytes()
			b[32+2*60+57] = high
			g, err := parseNetMission(b)
			if err != nil {
				t.Fatal(err)
			}
			verts, err := parseVertices(v)
			if err != nil {
				t.Fatal(err)
			}
			m, report, err := NewTriangleProfile(g, verts)
			if m != nil || !errors.Is(err, ErrGeometry) || report.ExcludedType4Nodes != 0 {
				t.Errorf("unsupported type %02x04 silently excluded as type 4: mesh=%v report=%+v err=%v", high, m != nil, report, err)
			}
		})
	}
}
