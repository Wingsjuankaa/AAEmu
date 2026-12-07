package geometry

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"testing"
	"unsafe"
)

func placementBrushFixture(object, material int32) []byte {
	b := bytes.Repeat([]byte{0xa5}, CompiledBrushRecordBytes)
	binary.LittleEndian.PutUint32(b, CompiledPlacementBrush)
	raw := b[4:]
	for i, word := range [6]uint32{0x80000000, 0x7fc12345, 0x7f800000, 0xff800000, 0x3f800000, 0} {
		binary.LittleEndian.PutUint32(raw[i*4:], word)
	}
	for i := 0; i < 12; i++ {
		binary.LittleEndian.PutUint32(raw[67+i*4:], 0x80000000+uint32(i))
	}
	binary.LittleEndian.PutUint32(raw[115:], uint32(material))
	binary.LittleEndian.PutUint32(raw[119:], 0x99887766)
	binary.LittleEndian.PutUint32(raw[123:], uint32(object))
	raw[127] = 0xee
	return b
}

func placementDecalFixture(word uint32) []byte {
	b := bytes.Repeat([]byte{0x5a}, CompiledDecalRecordBytes)
	binary.LittleEndian.PutUint32(b, CompiledPlacementDecal)
	binary.LittleEndian.PutUint32(b[4+107:], word)
	return b
}

func placementCellFixture(objects, materials int, root []byte) []byte {
	b := make([]byte, 4+objects*260+4+materials*260)
	binary.LittleEndian.PutUint32(b, uint32(objects))
	binary.LittleEndian.PutUint32(b[4+objects*260:], uint32(materials))
	for i := 0; i < objects; i++ {
		// Embedded NUL plus nonzero tail must remain untouched.
		copy(b[4+i*260:], []byte{0xff, 0, 0x82, 0xee})
	}
	return append(b, root...)
}

func placementIndexFixture(t *testing.T) (*CompiledObjectCell, *CompiledPlacements) {
	t.Helper()
	root := compiledNodeFixture(0x81, placementBrushFixture(0, 1),
		compiledNodeFixture(0, append(placementDecalFixture(0xff000000), placementBrushFixture(-7, -2147483648)...)),
		compiledNodeFixture(0, nil))
	c, err := parseCompiledCellOwned(placementCellFixture(1, 2, root))
	if err != nil {
		t.Fatal(err)
	}
	p, err := IndexCompiledPlacements(c)
	if err != nil {
		t.Fatal(err)
	}
	return c, p
}

func TestCompiledPlacementsSharedIndexRawBitsAndOrder(t *testing.T) {
	c, p := placementIndexFixture(t)
	if p.cell != c || &p.cell.data[0] != &c.data[0] || unsafe.Sizeof(compiledPlacementIndex{}) != 8 || p.IndexBytes() != 24 {
		t.Fatal("payload duplicated or incorrect index size")
	}
	if p.RecordCount() != 3 {
		t.Fatal("record count")
	}
	for row, want := range []struct{ node, offset, kind, size uint32 }{{0, 0, 1, 132}, {1, 0, 9, 115}, {1, 115, 1, 132}} {
		m, err := p.Record(row)
		n, _ := c.Node(int(want.node))
		if err != nil || m.Node != want.node || m.PayloadOffset != want.offset || m.Kind != want.kind || m.Bytes != want.size || m.FileOffset != n.PayloadOffset+want.offset {
			t.Fatalf("record%d: %+v %v", row, m, err)
		}
	}
	b, _ := p.Brush(0)
	if b.StatObjectIndex != 0 || b.MaterialIndex != 1 || b.BoundsBits[1] != 0x7fc12345 || b.BoundsBits[0] != 0x80000000 {
		t.Fatal("brush reference or bounds bits")
	}
	for i, word := range b.TransformBits {
		if word != 0x80000000+uint32(i) {
			t.Fatal("native raw+67 matrix offset or mutation", i, word)
		}
	}
	b, _ = p.Brush(2)
	if b.StatObjectIndex != -7 || b.MaterialIndex != -2147483648 {
		t.Fatal("negative references normalized")
	}
	d, _ := p.Decal(1)
	if d.MaterialWord != 0xff000000 || d.MaterialIndex != 0 || d.MaterialHighByte != 0xff {
		t.Fatal("decal packed word truncated or treated as signed absence")
	}
	name, _ := c.NameRaw(CompiledCellStatObjects, 0)
	if name[0] != 0xff || name[2] != 0x82 || name[3] != 0xee {
		t.Fatal("names changed")
	}
	var complete [132]byte
	if n, err := p.ReadRecordAt(0, complete[:], 0); n != 132 || err != nil || !bytes.Equal(complete[:], placementBrushFixture(0, 1)) {
		t.Fatal("full raw record differs", n, err)
	}
	var raw [128]byte
	if n, err := p.ReadRawAt(0, raw[:], 0); n != 128 || err != nil || raw[127] != 0xee || binary.LittleEndian.Uint32(raw[119:]) != 0x99887766 {
		t.Fatal("raw-body offsets or unknown bytes changed")
	}
}

func TestCompiledPlacementsRejectWholeInvalidProfile(t *testing.T) {
	bad := func(t *testing.T, payload []byte, materials int) {
		t.Helper()
		c, err := parseCompiledCellOwned(placementCellFixture(1, materials, compiledNodeFixture(0, payload)))
		if err != nil {
			t.Fatal("framing fixture invalid", err)
		}
		p, err := IndexCompiledPlacements(c)
		if p != nil || !errors.Is(err, ErrCompiledPlacements) {
			t.Fatal("published incomplete profile", p, err)
		}
	}
	for _, kind := range []uint32{0, 2, 6, 13, 0x0101, 0xffffffff} {
		t.Run("unsupported", func(t *testing.T) {
			payload := make([]byte, 132)
			binary.LittleEndian.PutUint32(payload, kind)
			bad(t, payload, 1)
		})
	}
	for _, record := range [][]byte{placementBrushFixture(0, 0), placementDecalFixture(0)} {
		for end := 1; end < len(record); end++ {
			bad(t, append([]byte(nil), record[:end]...), 1)
		}
	}
	bad(t, append(placementBrushFixture(0, 0), 0), 1)
	bad(t, placementBrushFixture(1, 0), 1)
	bad(t, placementBrushFixture(0x7fffffff, 0), 1)
	bad(t, placementBrushFixture(-1, 1), 1)
	bad(t, placementDecalFixture(0x01000001), 1)
	bad(t, placementDecalFixture(0xffffffff), 1)
	bad(t, placementDecalFixture(0), 0)
	// An invalid later child must not publish a valid prefix index.
	c, err := parseCompiledCellOwned(placementCellFixture(1, 1,
		compiledNodeFixture(1, placementBrushFixture(0, 0), compiledNodeFixture(0, []byte{9}))))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := IndexCompiledPlacements(c); p != nil || !errors.Is(err, ErrCompiledPlacements) {
		t.Fatal("published root before validating children")
	}
	if p, err := IndexCompiledPlacements(nil); p != nil || err == nil {
		t.Fatal("nil cell accepted")
	}
	if p, err := IndexCompiledPlacements(&CompiledObjectCell{}); p != nil || err == nil {
		t.Fatal("uninitialized cell accepted")
	}
	// Absence is valid even when both tables are empty.
	c, _ = parseCompiledCellOwned(placementCellFixture(0, 0, compiledNodeFixture(0, placementBrushFixture(-1, -2))))
	if _, err := IndexCompiledPlacements(c); err != nil {
		t.Fatal("negative absence rejected", err)
	}
	c, _ = parseCompiledCellOwned(placementCellFixture(0, 0, compiledNodeFixture(0, nil)))
	if p, err := IndexCompiledPlacements(c); err != nil || p.RecordCount() != 0 || p.IndexBytes() != 0 {
		t.Fatal("empty payload profile", err)
	}
}

func TestCompiledPlacementsRangesOwnershipConcurrentZeroAlloc(t *testing.T) {
	c, p := placementIndexFixture(t)
	before := c.InputSHA256()
	for _, row := range []int{-1, 3, 100} {
		if _, err := p.Record(row); err == nil {
			t.Fatal("row range")
		}
		if _, err := p.Brush(row); err == nil {
			t.Fatal("brush range")
		}
		if _, err := p.Decal(row); err == nil {
			t.Fatal("decal range")
		}
		if _, err := p.ReadRawAt(row, nil, 0); err == nil {
			t.Fatal("read row range")
		}
	}
	if _, err := p.Brush(1); err == nil {
		t.Fatal("decal reinterpreted as brush")
	}
	if _, err := p.Decal(0); err == nil {
		t.Fatal("brush reinterpreted as decal")
	}
	for _, off := range []int64{-1, 129, 1 << 62} {
		if _, err := p.ReadRawAt(0, nil, off); err == nil {
			t.Fatal("raw offset range")
		}
	}
	var buf [132]byte
	if n, err := p.ReadRawAt(0, buf[:], 0); n != 128 || !errors.Is(err, io.EOF) {
		t.Fatal("short read", n, err)
	}
	if n, err := p.ReadRawAt(0, nil, 128); n != 0 || err != nil {
		t.Fatal("empty EOF read")
	}
	if n, err := p.ReadRawAt(0, buf[:1], 128); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatal("EOF read")
	}
	if _, err := p.ReadRecordAt(0, nil, 133); err == nil {
		t.Fatal("record offset range")
	}
	if _, err := (*CompiledPlacements)(nil).Record(0); err == nil {
		t.Fatal("nil index")
	}
	b, _ := p.Brush(0)
	b.TransformBits[0] = 7
	buf[0] = 7
	again, _ := p.Brush(0)
	if again.TransformBits[0] != 0x80000000 {
		t.Fatal("projection alias")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var scratch [128]byte
			for j := 0; j < 100; j++ {
				b, err := p.Brush(0)
				if err != nil || b.TransformBits[11] != 0x8000000b {
					t.Error("concurrent projection")
				}
				if n, err := p.ReadRawAt(0, scratch[:], 0); n != 128 || err != nil {
					t.Error("concurrent read")
				}
			}
		}()
	}
	wg.Wait()
	if before != c.InputSHA256() {
		t.Fatal("input hash changed")
	}
	if n := testing.AllocsPerRun(100, func() {
		p.Record(0)
		p.Brush(0)
		p.Decal(1)
		p.ReadRawAt(0, buf[:128], 0)
		p.ReadRecordAt(0, buf[:], 0)
	}); n != 0 {
		t.Fatal("reader allocations", n)
	}
}

func FuzzCompiledPlacements(f *testing.F) {
	f.Add(placementCellFixture(1, 1, compiledNodeFixture(0, append(placementBrushFixture(0, 0), placementDecalFixture(0xff000000)...))))
	f.Add(placementCellFixture(0, 0, compiledNodeFixture(1, nil, compiledNodeFixture(0, placementBrushFixture(-7, -1)))))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		c, err := parseCompiledCellOwned(data)
		if err != nil {
			return
		}
		p, err := IndexCompiledPlacements(c)
		if err != nil {
			if p != nil {
				t.Fatal("published invalid prefix")
			}
			return
		}
		var scratch [132]byte
		covered := uint64(0)
		for row := 0; row < p.RecordCount(); row++ {
			m, err := p.Record(row)
			if err != nil || uint64(m.FileOffset)+uint64(m.Bytes) > uint64(len(data)) {
				t.Fatal("published range")
			}
			n, err := p.ReadRecordAt(row, scratch[:m.Bytes], 0)
			if err != nil || n != int(m.Bytes) || !bytes.Equal(scratch[:n], data[m.FileOffset:m.FileOffset+m.Bytes]) {
				t.Fatal("raw bytes changed")
			}
			covered += uint64(m.Bytes)
			switch m.Kind {
			case 1:
				b, err := p.Brush(row)
				if err != nil || b.StatObjectIndex >= int32(c.names[0].count) || b.MaterialIndex >= int32(c.names[1].count) {
					t.Fatal("brush references")
				}
			case 9:
				d, err := p.Decal(row)
				if err != nil || d.MaterialIndex >= c.names[1].count || d.MaterialWord&0xffffff != d.MaterialIndex {
					t.Fatal("decal reference")
				}
			default:
				t.Fatal("unsupported published type")
			}
		}
		payload := uint64(0)
		for row := 0; row < c.NodeCount(); row++ {
			n, _ := c.Node(row)
			payload += uint64(n.PayloadBytes)
		}
		if covered != payload || p.IndexBytes() != p.RecordCount()*8 {
			t.Fatal("profile coverage")
		}
	})
}

func BenchmarkCompiledPlacementReads(b *testing.B) {
	c, err := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, placementBrushFixture(0, 0))))
	if err != nil {
		b.Fatal(err)
	}
	p, err := IndexCompiledPlacements(c)
	if err != nil {
		b.Fatal(err)
	}
	var scratch [128]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Brush(0)
		p.ReadRawAt(0, scratch[:], 0)
	}
}
