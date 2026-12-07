package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"
)

func waterRoadFixture(kind uint32, a, b int32) []byte {
	h, n := 63, int64(a)
	if n < 0 {
		n = 0
	}
	if kind == 11 {
		h = 119
		n = int64(a) + int64(b)
	}
	r := make([]byte, 4+h+12*int(n))
	binary.LittleEndian.PutUint32(r, kind)
	for i := range r[4:] {
		r[4+i] = byte(31 + 29*i)
	}
	body := r[4:]
	for i, w := range [6]uint32{0x80000000, 0x7fc12345, 0x7f800000, 0xff800000, 1, 0x7fa00001} {
		binary.LittleEndian.PutUint32(body[4*i:], w)
	}
	if kind == 11 {
		body[39] = 3
		binary.LittleEndian.PutUint64(body[43:], 0xfedcba9876543210)
		binary.LittleEndian.PutUint32(body[51:], 0xffffffff)
		binary.LittleEndian.PutUint32(body[103:], uint32(a))
		binary.LittleEndian.PutUint32(body[115:], uint32(b))
	} else {
		binary.LittleEndian.PutUint32(body[39:], uint32(a))
		binary.LittleEndian.PutUint32(body[59:], 0xa5000000)
	}
	for i := 0; i < int(n); i++ {
		for j, w := range [3]uint32{0x80000000, 0x7fc54321, 0xff800000} {
			binary.LittleEndian.PutUint32(body[h+12*i+4*j:], w+uint32(i))
		}
	}
	return r
}
func waterRoadIndex(t testing.TB, objects, materials int, payload []byte) (*CompiledObjectCell, *CompiledPlacements) {
	t.Helper()
	c, e := parseCompiledCellOwned(placementCellFixture(objects, materials, compiledNodeFixture(0, payload)))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsWaterRoadLab(c)
	if e != nil {
		t.Fatal(e)
	}
	return c, p
}
func TestCompiledWaterRoadRawOffsetsAndSignedCounts(t *testing.T) {
	w, r := waterRoadFixture(11, 2, 1), waterRoadFixture(13, 2, 0)
	c, p := waterRoadIndex(t, 0, 1, append(append([]byte(nil), w...), r...))
	if p.cell != c || p.IndexBytes() != 16 || unsafe.Sizeof(compiledPlacementIndex{}) != 8 {
		t.Fatal("ownership/index")
	}
	a, e := p.WaterVolume(0)
	if e != nil || a.VolumeTypeRaw != 3 || a.Field2BRaw != 0xfedcba9876543210 || a.MaterialIndex != -1 || a.PointStreams != [2]CompiledPlacementPointStream{{119, 2}, {143, 1}} {
		t.Fatal(a, e)
	}
	b, e := p.Road(1)
	if e != nil || b.PointCountRaw != 2 || b.MaterialWord != 0xa5000000 || b.MaterialIndex != 0 || b.MaterialHighByte != 0xa5 || b.PointStream != (CompiledPlacementPointStream{63, 2}) {
		t.Fatal(b, e)
	}
	if a.BoundsBits != b.BoundsBits || a.BoundsBits != [6]uint32{0x80000000, 0x7fc12345, 0x7f800000, 0xff800000, 1, 0x7fa00001} {
		t.Fatal("raw float words")
	}
	for i := range a.Field47Words {
		if a.Field47Words[i] != binary.LittleEndian.Uint32(w[4+71+4*i:]) || b.Field2BWords[i] != binary.LittleEndian.Uint32(r[4+43+4*i:]) {
			t.Fatal("opaque field offsets")
		}
	}
	for stream, n := range []int{2, 1} {
		for i := 0; i < n; i++ {
			got, e := p.WaterVolumePointBits(0, stream, i)
			want := i
			if stream == 1 {
				want += 2
			}
			if e != nil || got != [3]uint32{0x80000000 + uint32(want), 0x7fc54321 + uint32(want), 0xff800000 + uint32(want)} {
				t.Fatal(got, e)
			}
		}
	}
	for _, count := range []int32{0, -1, -2147483648} {
		_, q := waterRoadIndex(t, 0, 1, waterRoadFixture(13, count, 0))
		v, e := q.Road(0)
		if e != nil || v.PointCountRaw != count || v.PointStream.Count != 0 {
			t.Fatal(v, e)
		}
		if _, e = q.RoadPointBits(0, 0); e == nil {
			t.Fatal("fabricated point")
		}
	}
	_, empty := waterRoadIndex(t, 0, 0, waterRoadFixture(11, 0, 0))
	v, _ := empty.WaterVolume(0)
	if v.PointStreams != [2]CompiledPlacementPointStream{{119, 0}, {119, 0}} {
		t.Fatal(v)
	}
	for _, row := range []int{-1, 2, int(^uint(0) >> 1)} {
		if _, e = p.WaterVolume(row); e == nil {
			t.Fatal("row")
		}
	}
	for _, stream := range []int{-1, 2} {
		if _, e = p.WaterVolumePointBits(0, stream, 0); e == nil {
			t.Fatal("stream")
		}
	}
	for _, point := range []int{-1, 2, int(^uint(0) >> 1)} {
		if _, e = p.RoadPointBits(1, point); e == nil {
			t.Fatal("point")
		}
	}
	if _, e = p.Road(0); e == nil {
		t.Fatal("kind")
	}
	if _, e = p.WaterVolume(1); e == nil {
		t.Fatal("kind")
	}
	for _, q := range []*CompiledPlacements{nil, {}} {
		if _, e = q.WaterVolumePointBits(0, 0, 0); e == nil {
			t.Fatal("zero")
		}
		if _, e = q.RoadPointBits(0, 0); e == nil {
			t.Fatal("zero")
		}
	}
}
func TestCompiledWaterRoadMixedProfilesAndNodeOffsets(t *testing.T) {
	records := [][]byte{placementBrushFixture(0, 0), vegetationReferenceFixture(-32768), placementDecalFixture(0xff000000), waterRoadFixture(11, 1, 0), waterRoadFixture(13, 1, 0)}
	payload := bytes.Join(records, nil)
	root := compiledNodeFixture(1, payload, compiledNodeFixture(0, waterRoadFixture(13, -1, 0)))
	c, e := parseCompiledCellOwned(placementCellFixture(1, 1, root))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsWaterRoadLab(c)
	if e != nil || p.RecordCount() != 6 {
		t.Fatal(e)
	}
	off := uint32(0)
	for i, r := range records {
		m, e := p.Record(i)
		n, _ := c.Node(0)
		if e != nil || m.Node != 0 || m.PayloadOffset != off || m.FileOffset != n.PayloadOffset+off || m.Bytes != uint32(len(r)) {
			t.Fatal(m, e)
		}
		got := make([]byte, len(r))
		if _, e = p.ReadRecordAt(i, got, 0); e != nil || !bytes.Equal(got, r) {
			t.Fatal("raw")
		}
		off += uint32(len(r))
	}
	m, _ := p.Record(5)
	if m.Node != 1 || m.PayloadOffset != 0 || m.Bytes != 67 {
		t.Fatal(m)
	}
	for _, index := range []func(*CompiledObjectCell) (*CompiledPlacements, error){IndexCompiledPlacements, IndexCompiledPlacementsVegetationLab} {
		if q, e := index(c); q != nil || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("legacy widened", e)
		}
	}
	oldc, old := placementIndexFixture(t)
	newp, e := IndexCompiledPlacementsWaterRoadLab(oldc)
	if e != nil || newp.IndexBytes() != old.IndexBytes() {
		t.Fatal(e)
	}
	for i := 0; i < old.RecordCount(); i++ {
		a, _ := old.Record(i)
		b, _ := newp.Record(i)
		if a != b {
			t.Fatal("legacy metadata")
		}
	}
}
func TestCompiledWaterRoadRejectWholeTruncatedOrUnknown(t *testing.T) {
	bad := func(payload []byte, materials int) {
		t.Helper()
		c, e := parseCompiledCellOwned(placementCellFixture(1, materials, compiledNodeFixture(1, placementBrushFixture(0, 0), compiledNodeFixture(0, payload))))
		if e != nil {
			t.Fatal(e)
		}
		p, e := IndexCompiledPlacementsWaterRoadLab(c)
		if p != nil || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("partial index", len(payload), e)
		}
	}
	for _, r := range [][]byte{waterRoadFixture(11, 2, 1), waterRoadFixture(13, 2, 0), waterRoadFixture(11, 0, 0), waterRoadFixture(13, -1, 0)} {
		for end := 1; end < len(r); end++ {
			bad(r[:end], 1)
		}
		for n := 1; n <= 3; n++ {
			bad(append(append([]byte(nil), r...), make([]byte, n)...), 1)
		}
	}
	for _, kind := range []uint32{6, 14, 0xffffffff} {
		u := make([]byte, 4)
		binary.LittleEndian.PutUint32(u, kind)
		bad(append(append(waterRoadFixture(13, 0, 0), u...), waterRoadFixture(11, 0, 0)...), 1)
	}
	for _, counts := range [][2]uint32{{0xffffffff, 1}, {0x80000000, 0xffffffff}, {0xffffffff, 0xffffffff}, {357913941, 0}} {
		r := waterRoadFixture(11, 0, 0)
		binary.LittleEndian.PutUint32(r[107:], counts[0])
		binary.LittleEndian.PutUint32(r[119:], counts[1])
		bad(r, 1)
	}
	for _, count := range []uint32{0x40000000, 0x7fffffff} {
		r := waterRoadFixture(13, 0, 0)
		binary.LittleEndian.PutUint32(r[43:], count)
		bad(r, 1)
	}
	r := waterRoadFixture(11, 0, 0)
	binary.LittleEndian.PutUint32(r[55:], 1)
	bad(r, 1)
	r = waterRoadFixture(13, 0, 0)
	binary.LittleEndian.PutUint32(r[63:], 0xff000001)
	bad(r, 1)
}
func TestCompiledWaterRoadOwnershipAndZeroAllocation(t *testing.T) {
	raw := placementCellFixture(0, 1, compiledNodeFixture(0, append(waterRoadFixture(11, 2, 1), waterRoadFixture(13, 2, 0)...)))
	h := sha256.Sum256(raw)
	path := filepath.Join(t.TempDir(), "cell")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := LoadCompiledObjectCell(path, hex.EncodeToString(h[:]))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsWaterRoadLab(c)
	if e != nil {
		t.Fatal(e)
	}
	before := sha256.Sum256(c.data)
	clear(raw)
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	want, _ := p.WaterVolumePointBits(0, 0, 0)
	var scratch [32]byte
	if n := testing.AllocsPerRun(1000, func() {
		_, _ = p.WaterVolume(0)
		_, _ = p.Road(1)
		_, _ = p.WaterVolumePointBits(0, 0, 0)
		_, _ = p.RoadPointBits(1, 0)
		_, _ = p.ReadRawAt(0, scratch[:], 0)
	}); n != 0 {
		t.Fatal("getter allocations", n)
	}
	value, _ := p.WaterVolume(0)
	value.BoundsBits[0] = 0
	clear(scratch[:])
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				v, e := p.WaterVolumePointBits(0, 0, 0)
				if e != nil || v != want {
					t.Error("shared", e)
				}
			}
		}()
	}
	wg.Wait()
	if sha256.Sum256(c.data) != before {
		t.Fatal("mutation")
	}
}
func TestCompiledWaterRoadOriginalStaticVectors(t *testing.T) {
	path := os.Getenv("ZONEGO_WATER_ROAD_VECTORS")
	if path == "" {
		t.Skip("optional original archival corpus")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(raw)
	if hex.EncodeToString(h[:]) != os.Getenv("ZONEGO_WATER_ROAD_VECTORS_SHA") {
		t.Fatal("corpus SHA")
	}
	var corpus struct {
		Vectors []struct {
			Kind         uint32
			RawHex       string `json:"raw_hex"`
			RecordSHA    string `json:"record_sha256"`
			Bounds       [6]uint32
			KindByte     byte `json:"kind_byte"`
			Key          uint64
			Material     int32
			RawCount     int32  `json:"raw_count"`
			MaterialWord uint32 `json:"material_word"`
			Words        [4]uint32
			Streams      []struct{ Offset, Count uint32 }
			Points       [][][3]uint32
		}
	}
	if e = json.Unmarshal(raw, &corpus); e != nil {
		t.Fatal(e)
	}
	triples := 0
	if len(corpus.Vectors) != 12 {
		t.Fatal("record count")
	}
	for _, v := range corpus.Vectors {
		r, e := hex.DecodeString(v.RawHex)
		if e != nil {
			t.Fatal(e)
		}
		rh := sha256.Sum256(r)
		if hex.EncodeToString(rh[:]) != v.RecordSHA {
			t.Fatal("original SHA")
		}
		_, p := waterRoadIndex(t, 17, 11, r)
		m, _ := p.Record(0)
		if m.Bytes != uint32(len(r)) || m.Kind != v.Kind {
			t.Fatal(m)
		}
		copyraw := make([]byte, len(r))
		if _, e = p.ReadRecordAt(0, copyraw, 0); e != nil || !bytes.Equal(copyraw, r) {
			t.Fatal("full raw mismatch")
		}
		if v.Kind == 11 {
			a, e := p.WaterVolume(0)
			if e != nil || a.BoundsBits != v.Bounds || a.Field2BRaw != v.Key || a.VolumeTypeRaw != v.KindByte || a.MaterialIndex != v.Material || a.Field47Words != v.Words {
				t.Fatal(a, e)
			}
			for s, stream := range v.Streams {
				if a.PointStreams[s] != (CompiledPlacementPointStream{stream.Offset, stream.Count}) {
					t.Fatal("span")
				}
			}
		} else {
			a, e := p.Road(0)
			if e != nil || a.BoundsBits != v.Bounds || a.PointCountRaw != v.RawCount || a.MaterialWord != v.MaterialWord || a.MaterialIndex != v.MaterialWord&0xffffff || a.MaterialHighByte != byte(v.MaterialWord>>24) || a.Field2BWords != v.Words || a.PointStream != (CompiledPlacementPointStream{v.Streams[0].Offset, v.Streams[0].Count}) {
				t.Fatal(a, e)
			}
		}
		for s, points := range v.Points {
			for i, want := range points {
				var got [3]uint32
				var e error
				if v.Kind == 11 {
					got, e = p.WaterVolumePointBits(0, s, i)
				} else {
					got, e = p.RoadPointBits(0, i)
				}
				if e != nil || got != want {
					t.Fatal("original point", s, i, got, want, e)
				}
				triples++
			}
		}
	}
	if triples != 270 {
		t.Fatal("triples", triples)
	}
}
func FuzzCompiledWaterRoadReferences(f *testing.F) {
	for _, r := range [][]byte{waterRoadFixture(11, 2, 1), waterRoadFixture(13, 2, 0), waterRoadFixture(13, -1, 0), append(waterRoadFixture(11, 0, 0), waterRoadFixture(13, 0, 0)...), {6, 0, 0, 0}} {
		f.Add(r)
	}
	f.Fuzz(func(t *testing.T, payload []byte) {
		if len(payload) > 65536 {
			t.Skip()
		}
		c, e := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, payload)))
		if e != nil {
			t.Fatal(e)
		}
		before := sha256.Sum256(c.data)
		p, e := IndexCompiledPlacementsWaterRoadLab(c)
		q, e2 := IndexCompiledPlacementsWaterRoadLab(c)
		if (e == nil) != (e2 == nil) {
			t.Fatal("nondeterministic")
		}
		if e != nil {
			if p != nil || q != nil {
				t.Fatal("partial")
			}
		} else {
			var total uint32
			for i := 0; i < p.RecordCount(); i++ {
				m, e := p.Record(i)
				if e != nil || m.PayloadOffset != total {
					t.Fatal("framing")
				}
				total += m.Bytes
				if m.Kind == 11 {
					v, e := p.WaterVolume(i)
					if e != nil {
						t.Fatal(e)
					}
					for s, stream := range v.PointStreams {
						if stream.Count > 0 {
							if _, e = p.WaterVolumePointBits(i, s, int(stream.Count)-1); e != nil {
								t.Fatal(e)
							}
						}
					}
				}
				if m.Kind == 13 {
					v, e := p.Road(i)
					if e != nil {
						t.Fatal(e)
					}
					if v.PointStream.Count > 0 {
						if _, e = p.RoadPointBits(i, int(v.PointStream.Count)-1); e != nil {
							t.Fatal(e)
						}
					}
				}
			}
			if total != uint32(len(payload)) {
				t.Fatal("unconsumed bytes")
			}
		}
		if sha256.Sum256(c.data) != before {
			t.Fatal("mutation")
		}
	})
}
