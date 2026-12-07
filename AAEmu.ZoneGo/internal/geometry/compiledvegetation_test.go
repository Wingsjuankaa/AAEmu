package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"
)

func vegetationReferenceFixture(group int16) []byte {
	r := make([]byte, 68)
	binary.LittleEndian.PutUint32(r, 2)
	for i := range r[4:] {
		r[4+i] = byte(19 + 37*i)
	}
	body := r[4:]
	for i, w := range [6]uint32{0x80000000, 0x7fc12345, 0x7f800000, 0xff800000, 0x00000001, 0x7fa54321} {
		binary.LittleEndian.PutUint32(body[4*i:], w)
	}
	for i, w := range [3]uint32{0x7fc45678, 0x7f800000, 0xff800000} {
		binary.LittleEndian.PutUint32(body[0x27+4*i:], w)
	}
	binary.LittleEndian.PutUint32(body[0x33:], 0x7fcabcde)
	binary.LittleEndian.PutUint16(body[0x37:], uint16(group))
	copy(body[0x39:], []byte{0, 127, 255, 17, 34, 51, 68})
	return r
}
func vegetationReferenceIndex(t testing.TB, objects, materials int, payload []byte) (*CompiledObjectCell, *CompiledPlacements) {
	t.Helper()
	c, e := parseCompiledCellOwned(placementCellFixture(objects, materials, compiledNodeFixture(0, payload)))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVegetationLab(c)
	if e != nil {
		t.Fatal(e)
	}
	return c, p
}
func TestCompiledVegetationReferenceRawOffsetsAndGlobalGroup(t *testing.T) {
	if CompiledVegetationRecordBytes != 68 || CompiledPlacementVegetation != 2 {
		t.Fatal("native fixed record contract")
	}
	for _, counts := range [][2]int{{0, 0}, {1, 1}} {
		for _, group := range []int16{-32768, -1, 0, 908, 3287, 32767} {
			raw := vegetationReferenceFixture(group)
			c, p := vegetationReferenceIndex(t, counts[0], counts[1], raw)
			if p.RecordCount() != 1 || p.IndexBytes() != 8 || unsafe.Sizeof(compiledPlacementIndex{}) != 8 || p.cell != c {
				t.Fatal("record/index ownership")
			}
			m, e := p.Record(0)
			wantFile := uint32(4 + 260*counts[0] + 4 + 260*counts[1] + 33)
			if e != nil || m.Kind != 2 || m.Bytes != 68 || m.Node != 0 || m.PayloadOffset != 0 || m.FileOffset != wantFile {
				t.Fatal("metadata", m, e)
			}
			v, e := p.Vegetation(0)
			if e != nil {
				t.Fatal(e)
			}
			if v.BoundsBits != [6]uint32{0x80000000, 0x7fc12345, 0x7f800000, 0xff800000, 1, 0x7fa54321} || v.PositionBits != [3]uint32{0x7fc45678, 0x7f800000, 0xff800000} || v.ScaleBits != 0x7fcabcde || v.GlobalGroupIndex != group || v.TailRaw != [7]byte{0, 127, 255, 17, 34, 51, 68} {
				t.Fatal("packed offsets/raw normalization", v, e)
			}
			var body [64]byte
			if n, e := p.ReadRawAt(0, body[:], 0); n != 64 || e != nil || !bytes.Equal(body[:], raw[4:]) {
				t.Fatal("raw flags/holes changed", n, e)
			}
			var record [68]byte
			if n, e := p.ReadRecordAt(0, record[:], 0); n != 68 || e != nil || !bytes.Equal(record[:], raw) {
				t.Fatal("typeword/body offset", n, e)
			}
			if old, e := IndexCompiledPlacements(c); old != nil || !errors.Is(e, ErrCompiledPlacements) {
				t.Fatal("legacy index accepted type2", e)
			}
		}
	}
	// Raw scale stays archived even outside native cached-scale clamp interval.
	for _, scale := range []uint32{0x80000000, 0, 0x3dcccccc, 0x3dcccccd, 0x40a00000, 0x40a00001, 0x7f800000, 0xff800000, 0x7fc00001} {
		raw := vegetationReferenceFixture(908)
		binary.LittleEndian.PutUint32(raw[4+0x33:], scale)
		_, p := vegetationReferenceIndex(t, 0, 0, raw)
		v, e := p.Vegetation(0)
		if e != nil || v.ScaleBits != scale {
			t.Fatal("scale clamped/interpreted", scale, e)
		}
	}
}
func TestCompiledVegetationReferenceMixedOrderAndLegacy(t *testing.T) {
	veg := vegetationReferenceFixture(3287)
	root := compiledNodeFixture(0x81, append(append(append([]byte(nil), veg...), placementBrushFixture(0, 0)...), placementDecalFixture(0x7f000000)...), compiledNodeFixture(0, veg), compiledNodeFixture(0, append(append([]byte(nil), veg...), placementDecalFixture(0)...)))
	c, e := parseCompiledCellOwned(placementCellFixture(1, 1, root))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVegetationLab(c)
	if e != nil {
		t.Fatal(e)
	}
	want := []struct{ node, offset, kind, size uint32 }{{0, 0, 2, 68}, {0, 68, 1, 132}, {0, 200, 9, 115}, {1, 0, 2, 68}, {2, 0, 2, 68}, {2, 68, 9, 115}}
	if p.RecordCount() != len(want) {
		t.Fatal("count")
	}
	for row, w := range want {
		r, e := p.Record(row)
		n, _ := c.Node(int(w.node))
		if e != nil || r.Node != w.node || r.PayloadOffset != w.offset || r.Kind != w.kind || r.Bytes != w.size || r.FileOffset != n.PayloadOffset+w.offset {
			t.Fatal("mixed offsets", row, r, e)
		}
		if w.kind != 2 {
			if _, e := p.Vegetation(row); !errors.Is(e, ErrCompiledPlacements) {
				t.Fatal("wrong accessor", row, e)
			}
		}
	}
	if old, e := IndexCompiledPlacements(c); old != nil || e == nil {
		t.Fatal("legacy whole-index gate")
	}
	// Opt-in must preserve records1/9 byte for byte when no type2 exists.
	oldCell, old := placementIndexFixture(t)
	extended, e := IndexCompiledPlacementsVegetationLab(oldCell)
	if e != nil || extended.RecordCount() != old.RecordCount() {
		t.Fatal(e)
	}
	for row := 0; row < old.RecordCount(); row++ {
		a, _ := old.Record(row)
		b, _ := extended.Record(row)
		if a != b {
			t.Fatal("legacy record metadata changed")
		}
		var x, y [132]byte
		nx, ex := old.ReadRecordAt(row, x[:a.Bytes], 0)
		ny, ey := extended.ReadRecordAt(row, y[:b.Bytes], 0)
		if nx != ny || ex != ey || !bytes.Equal(x[:nx], y[:ny]) {
			t.Fatal("legacy raw bytes changed")
		}
	}
}
func TestCompiledVegetationReferenceRejectsTruncationAndNoResync(t *testing.T) {
	bad := func(payload []byte) {
		t.Helper()
		c, e := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, payload)))
		if e != nil {
			t.Fatal(e)
		}
		if p, e := IndexCompiledPlacementsVegetationLab(c); p != nil || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("published incomplete index", p, e)
		}
	}
	veg := vegetationReferenceFixture(908)
	for end := 1; end < 68; end++ {
		bad(append([]byte(nil), veg[:end]...))
	}
	for _, kind := range []uint32{0, 6, 11, 13, 14, 0xdeadbeef, 0xffffffff} {
		opaque := make([]byte, 20)
		binary.LittleEndian.PutUint32(opaque, kind)
		bad(append(append(append([]byte(nil), veg...), opaque...), veg...))
	}
	bad(append(append([]byte(nil), veg...), 0))
	c, e := parseCompiledCellOwned(placementCellFixture(0, 0, compiledNodeFixture(1, veg, compiledNodeFixture(0, veg[:67]))))
	if e != nil {
		t.Fatal(e)
	}
	if p, e := IndexCompiledPlacementsVegetationLab(c); p != nil || e == nil {
		t.Fatal("published root before invalid child")
	}
	if p, e := IndexCompiledPlacementsVegetationLab(nil); p != nil || e == nil {
		t.Fatal("nil")
	}
	if p, e := IndexCompiledPlacementsVegetationLab(&CompiledObjectCell{}); p != nil || e == nil {
		t.Fatal("zero cell")
	}
	_, empty := vegetationReferenceIndex(t, 0, 0, nil)
	if empty.RecordCount() != 0 || empty.IndexBytes() != 0 {
		t.Fatal("empty payload")
	}
	var nilIndex *CompiledPlacements
	if _, e := nilIndex.Vegetation(0); !errors.Is(e, ErrCompiledPlacements) {
		t.Fatal("nil accessor")
	}
}

type vegetationReferenceExpected struct {
	Kind, Offset, Bytes uint32
	BoundsBits          [6]uint32
	PositionBits        [3]uint32
	ScaleBits           uint32
	GlobalGroupIndex    int16
	TailRaw             [7]byte
}

func TestCompiledVegetationReferenceOriginalStaticVectors(t *testing.T) {
	path := os.Getenv("ZONEGO_VEGETATION_REFERENCE_VECTORS")
	if path == "" {
		t.Skip("original and static vectors supplied by focused proof")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	sha := sha256.Sum256(b)
	if hex.EncodeToString(sha[:]) != os.Getenv("ZONEGO_VEGETATION_REFERENCE_VECTORS_SHA") {
		t.Fatal("vector SHA")
	}
	var corpus struct {
		Cases []struct {
			Name, RawHex string
			Accept       bool
			Expected     []vegetationReferenceExpected
		}
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if len(corpus.Cases) != 31 {
		t.Fatal("vector count", len(corpus.Cases))
	}
	for _, tc := range corpus.Cases {
		raw, e := hex.DecodeString(tc.RawHex)
		if e != nil {
			t.Fatal(e)
		}
		c, e := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, raw)))
		if e != nil {
			t.Fatal("synthetic container wrapper", e)
		}
		p, e := IndexCompiledPlacementsVegetationLab(c)
		if !tc.Accept {
			if e == nil || p != nil {
				t.Fatal(tc.Name, "accepted unsupported/truncated profile")
			}
			continue
		}
		if e != nil || p.RecordCount() != len(tc.Expected) {
			t.Fatal(tc.Name, e)
		}
		for row, want := range tc.Expected {
			m, e := p.Record(row)
			if e != nil || m.PayloadOffset != want.Offset || m.Kind != want.Kind || m.Bytes != want.Bytes {
				t.Fatal(tc.Name, "metadata", m, e)
			}
			buf := make([]byte, m.Bytes)
			if n, e := p.ReadRecordAt(row, buf, 0); e != nil || n != len(buf) || !bytes.Equal(buf, raw[want.Offset:want.Offset+want.Bytes]) {
				t.Fatal(tc.Name, "record bytes", e)
			}
			if m.Kind == 2 {
				v, e := p.Vegetation(row)
				if e != nil || v.BoundsBits != want.BoundsBits || v.PositionBits != want.PositionBits || v.ScaleBits != want.ScaleBits || v.GlobalGroupIndex != want.GlobalGroupIndex || v.TailRaw != want.TailRaw {
					t.Fatal(tc.Name, "independent source fields", v, e)
				}
			}
		}
	}
}
func TestCompiledVegetationReferenceOwnershipRangesSharingZeroAlloc(t *testing.T) {
	record := vegetationReferenceFixture(3287)
	raw := placementCellFixture(0, 0, compiledNodeFixture(0, record))
	sourceSHA := sha256.Sum256(raw)
	path := filepath.Join(t.TempDir(), "synthetic-object.dat")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := LoadCompiledObjectCell(path, hex.EncodeToString(sourceSHA[:]))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVegetationLab(c)
	if e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, bytes.Repeat([]byte{0xee}, len(raw)), 0600); e != nil {
		t.Fatal(e)
	}
	clear(raw)
	before := sha256.Sum256(c.data)
	want, _ := p.Vegetation(0)
	if p.cell != c || &p.cell.data[0] != &c.data[0] || p.IndexBytes() != 8 {
		t.Fatal("duplicated shared source")
	}
	got := want
	got.BoundsBits[0] = 0
	got.TailRaw[0] = 99
	again, _ := p.Vegetation(0)
	if again != want {
		t.Fatal("detached value alias")
	}
	var scratch [68]byte
	if n, e := p.ReadRecordAt(0, scratch[:], 0); e != nil || n != 68 || !bytes.Equal(scratch[:], record) {
		t.Fatal("verified input not private", e)
	}
	clear(scratch[:])
	p.ReadRecordAt(0, scratch[:], 0)
	if !bytes.Equal(scratch[:], record) {
		t.Fatal("copy accessor aliased")
	}
	for _, row := range []int{-1, 1, 100} {
		if _, e := p.Vegetation(row); !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("row", row, e)
		}
	}
	for _, off := range []int64{-1, 65, 1 << 62} {
		if _, e := p.ReadRawAt(0, scratch[:1], off); !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("offset", off, e)
		}
	}
	if n, e := p.ReadRawAt(0, scratch[:2], 63); n != 1 || !errors.Is(e, io.EOF) || scratch[0] != record[67] {
		t.Fatal("short read", n, e)
	}
	if n, e := p.ReadRawAt(0, scratch[:0], 64); n != 0 || e != nil {
		t.Fatal("empty EOF read", n, e)
	}
	if n, e := p.ReadRawAt(0, scratch[:1], 64); n != 0 || !errors.Is(e, io.EOF) {
		t.Fatal("EOF", n, e)
	}
	if a := testing.AllocsPerRun(200, func() {
		v, e := p.Vegetation(0)
		if e != nil || v != want {
			panic("value")
		}
		_, e = p.ReadRawAt(0, scratch[:64], 0)
		if e != nil {
			panic(e)
		}
	}); a != 0 {
		t.Fatal("getter allocations", a)
	}
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var b [64]byte
			for i := 0; i < 64; i++ {
				v, e := p.Vegetation(0)
				n, readErr := p.ReadRawAt(0, b[:], 0)
				if e != nil || readErr != nil || n != 64 || v != want || !bytes.Equal(b[:], record[4:]) {
					t.Error("shared read")
					return
				}
			}
		}()
	}
	wg.Wait()
	if sha256.Sum256(c.data) != before {
		t.Fatal("source mutation")
	}
}
func FuzzCompiledVegetationReferences(f *testing.F) {
	f.Add(vegetationReferenceFixture(908))
	f.Add(append(append(placementBrushFixture(0, 0), vegetationReferenceFixture(-1)...), placementDecalFixture(0)...))
	f.Fuzz(func(t *testing.T, payload []byte) {
		if len(payload) > 64*1024 {
			return
		}
		c, e := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, append([]byte(nil), payload...))))
		if e != nil {
			t.Fatal("framing wrapper", e)
		}
		before := sha256.Sum256(c.data)
		p, e := IndexCompiledPlacementsVegetationLab(c)
		q, eq := IndexCompiledPlacementsVegetationLab(c)
		if (e == nil) != (eq == nil) {
			t.Fatal("nondeterminism")
		}
		if e == nil {
			if p.RecordCount() != q.RecordCount() {
				t.Fatal("count")
			}
			hasTwo := false
			end := uint32(0)
			for row := 0; row < p.RecordCount(); row++ {
				a, ea := p.Record(row)
				b, eb := q.Record(row)
				if ea != nil || eb != nil || a != b || a.PayloadOffset != end {
					t.Fatal("offsets")
				}
				end += a.Bytes
				if a.Kind == 2 {
					hasTwo = true
					v, e := p.Vegetation(row)
					w, ew := q.Vegetation(row)
					if e != nil || ew != nil || v != w || a.Bytes != 68 {
						t.Fatal("type2")
					}
				}
			}
			if int(end) != len(payload) {
				t.Fatal("incomplete profile")
			}
			if hasTwo {
				if old, e := IndexCompiledPlacements(c); old != nil || e == nil {
					t.Fatal("legacy accepted2")
				}
			}
		} else if p != nil || q != nil {
			t.Fatal("published partial")
		}
		if before != sha256.Sum256(c.data) {
			t.Fatal("mutation")
		}
	})
}
