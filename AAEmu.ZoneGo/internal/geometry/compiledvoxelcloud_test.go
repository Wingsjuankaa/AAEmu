package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unsafe"
)

func voxelCloudPut(b []byte, at int, n uint32) { binary.LittleEndian.PutUint32(b[at:], n) }
func voxelCloudSHA(b []byte) string            { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func voxelCloudVoxel(flags byte, count int32, blocks ...[]byte) []byte {
	b := make([]byte, 4+CompiledVoxelHeaderBytes)
	voxelCloudPut(b, 0, 6)
	voxelCloudPut(b, 4+0x27, 5)
	b[4+0x43] = flags
	if flags&0x20 != 0 {
		b = binary.LittleEndian.AppendUint32(b, uint32(count))
		for _, block := range blocks {
			b = binary.LittleEndian.AppendUint32(b, uint32(len(block)))
			b = append(b, block...)
		}
	}
	return b
}
func voxelCloudCloud(material int32) []byte {
	b := make([]byte, 83)
	voxelCloudPut(b, 0, 14)
	voxelCloudPut(b, 4+0x4b, uint32(material))
	return b
}
func voxelCloudIndex(t testing.TB, payload []byte, materials int) (*CompiledObjectCell, *CompiledPlacements) {
	t.Helper()
	c, e := parseCompiledCellOwned(placementCellFixture(1, materials, compiledNodeFixture(0, payload)))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVoxelArchiveLab(c)
	if e != nil {
		t.Fatal(e)
	}
	return c, p
}

func TestCompiledVoxelCloudRawFieldsBlocksAndProfiles(t *testing.T) {
	v := voxelCloudVoxel(0xff, 2, []byte{0x80, 0xff, 0x7f}, nil)
	c := voxelCloudCloud(-1)
	wantBounds := [6]uint32{0x80000000, 0x7fc12345, 0x7f800000, 0xff800000, 1, 0x7fa00001}
	for i, word := range wantBounds {
		voxelCloudPut(v, 4+4*i, word)
		voxelCloudPut(c, 4+4*i, word)
	}
	for i := 0; i < 9; i++ {
		voxelCloudPut(c, 4+0x27+4*i, 0x7fc54321+uint32(i))
	}
	oldRecords := [][]byte{placementBrushFixture(0, 0), vegetationReferenceFixture(-32768), placementDecalFixture(0xff000000), waterRoadFixture(11, 0, 0), waterRoadFixture(13, -1, 0)}
	prefix := bytes.Join(oldRecords, nil)
	root := compiledNodeFixture(1, append(append(append([]byte(nil), prefix...), v...), c...), compiledNodeFixture(0, voxelCloudVoxel(0, 0)))
	cell, e := parseCompiledCellOwned(placementCellFixture(1, 1, root))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVoxelArchiveLab(cell)
	if e != nil || p.RecordCount() != 8 || p.cell != cell || len(p.records) != cap(p.records) || p.IndexBytes() != 64 || unsafe.Sizeof(compiledPlacementIndex{}) != 8 {
		t.Fatal("shared index", e)
	}
	oldCell, _ := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, prefix)))
	old, e := IndexCompiledPlacementsWaterRoadLab(oldCell)
	if e != nil {
		t.Fatal(e)
	}
	for row := range oldRecords {
		a, _ := old.Record(row)
		b, _ := p.Record(row)
		if a != b {
			t.Fatal("legacy metadata changed", row, a, b)
		}
	}
	x, e := p.Voxel(5)
	if e != nil || x.BoundsBits != wantBounds || x.VersionRaw != 5 || x.FlagsRaw != 0xff || !x.HasBlockCount || x.BlockCountRaw != 2 || x.BlockCount != 2 || x.FixedHeader != (CompiledPlacementByteSpan{0, 198775}) {
		t.Fatal(x, e)
	}
	for i, want := range []CompiledVoxelBlockReference{{0, 198779, CompiledPlacementByteSpan{198783, 3}}, {1, 198786, CompiledPlacementByteSpan{198790, 0}}} {
		got, e := p.VoxelBlockSpan(5, i)
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}
	y, e := p.DistanceCloud(6)
	if e != nil || y.BoundsBits != wantBounds || y.MaterialIndex != -1 {
		t.Fatal(y, e)
	}
	for i, word := range y.PositionBits {
		if word != 0x7fc54321+uint32(i) {
			t.Fatal("cloud position")
		}
	}
	for i, word := range y.Field33Words {
		if word != 0x7fc54324+uint32(i) {
			t.Fatal("cloud fields")
		}
	}
	child, _ := p.Record(7)
	if child.Node != 1 || child.PayloadOffset != 0 || child.Bytes != 198779 {
		t.Fatal(child)
	}
	for _, raw := range [][]byte{v, c} {
		cc, _ := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, raw)))
		for _, index := range []func(*CompiledObjectCell) (*CompiledPlacements, error){IndexCompiledPlacements, IndexCompiledPlacementsVegetationLab, IndexCompiledPlacementsWaterRoadLab} {
			if q, e := index(cc); q != nil || !errors.Is(e, ErrCompiledPlacements) {
				t.Fatal("strict profile widened", e)
			}
		}
	}
	for _, input := range []struct {
		flags byte
		count int32
	}{{0xdf, 0}, {0x20, 0}, {0x20, -1}, {0xff, math.MinInt32}} {
		_, q := voxelCloudIndex(t, voxelCloudVoxel(input.flags, input.count), 0)
		got, _ := q.Voxel(0)
		if got.FlagsRaw != input.flags || got.HasBlockCount != (input.flags&32 != 0) || got.BlockCountRaw != input.count || got.BlockCount != 0 {
			t.Fatal("absent count versus explicit signed zero/negative", got)
		}
	}
}

func TestCompiledVoxelCloudRejectBoundariesAndNodeBorrow(t *testing.T) {
	bad := func(payload []byte) {
		t.Helper()
		c, e := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, payload)))
		if e != nil {
			t.Fatal(e)
		}
		if p, e := IndexCompiledPlacementsVoxelArchiveLab(c); p != nil || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("partial index", len(payload), e)
		}
	}
	v := voxelCloudVoxel(0x20, 2, []byte{1, 2, 3}, nil)
	// Deliberately selected boundaries, not every prefix of the 198775B header.
	for _, end := range []int{1, 3, 4, 42, 43, 44, 70, 71, 72, 198778, 198779, 198780, 198782, 198783, 198786, 198789, 198790, len(v) - 1} {
		bad(v[:end])
	}
	c := voxelCloudCloud(0)
	for end := 1; end < len(c); end++ {
		bad(c[:end])
	}
	for _, version := range []uint32{0, 4, 6, 0xffffffff, 0x80000005} {
		r := voxelCloudVoxel(0, 0)
		voxelCloudPut(r, 43, version)
		bad(r)
	}
	for _, count := range []uint32{1, math.MaxInt32} {
		r := voxelCloudVoxel(32, 0)
		voxelCloudPut(r, 198779, count)
		bad(r)
	}
	for _, length := range []uint32{math.MaxInt32, 0xffffffff, 0xfffffffc, 0x80000000} {
		r := voxelCloudVoxel(32, 1, nil)
		voxelCloudPut(r, 198783, length)
		bad(append(r, c...))
	}
	for _, kind := range []uint32{3, 7, 0xffffffff} {
		b := binary.LittleEndian.AppendUint32(nil, kind)
		bad(append(append(voxelCloudVoxel(0, 0), b...), c...))
	}
	for n := 1; n <= 3; n++ {
		bad(append(voxelCloudVoxel(0, 0), make([]byte, n)...))
	}
	bad(voxelCloudCloud(1))
	bad(voxelCloudCloud(math.MaxInt32))
	for _, material := range []int32{-1, math.MinInt32} {
		_, p := voxelCloudIndex(t, voxelCloudCloud(material), 0)
		got, _ := p.DistanceCloud(0)
		if got.MaterialIndex != material {
			t.Fatal(got)
		}
	}
	// File bytes exist after the parent payload, but belong to its child node.
	r := voxelCloudVoxel(32, 1, []byte{1, 2, 3})
	root := compiledNodeFixture(1, r[:len(r)-1], compiledNodeFixture(0, c))
	cc, e := parseCompiledCellOwned(placementCellFixture(1, 1, root))
	if e != nil {
		t.Fatal(e)
	}
	if p, e := IndexCompiledPlacementsVoxelArchiveLab(cc); p != nil || !errors.Is(e, ErrCompiledPlacements) {
		t.Fatal("borrowed child bytes", e)
	}
}

func TestCompiledVoxelCloudRawBodyReaderOwnershipAndZero(t *testing.T) {
	r := voxelCloudVoxel(32, 1, []byte{1, 2, 3})
	raw := placementCellFixture(0, 0, compiledNodeFixture(0, r))
	expected := voxelCloudSHA(raw)
	path := filepath.Join(t.TempDir(), "cell")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := LoadCompiledObjectCell(path, expected)
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVoxelArchiveLab(c)
	if e != nil {
		t.Fatal(e)
	}
	body, e := p.RawBody(0)
	if e != nil || body.Bytes() != uint32(len(r)-4) || body.cell != c {
		t.Fatal(e)
	}
	it, e := p.VoxelBlocks(0)
	if e != nil || it.body.cell != c {
		t.Fatal(e)
	}
	clear(raw)
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	var last [8]byte
	if n, e := body.ReadAt(last[:], int64(body.Bytes())-3); n != 3 || !errors.Is(e, io.EOF) || !bytes.Equal(last[:3], []byte{1, 2, 3}) {
		t.Fatal(n, e, last)
	}
	for _, off := range []int64{-1, int64(body.Bytes()) + 1, math.MaxInt64} {
		if n, e := body.ReadAt(last[:], off); n != 0 || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal(off, n, e)
		}
	}
	if n, e := body.ReadAt(nil, int64(body.Bytes())); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	if n, e := body.ReadAt(last[:1], int64(body.Bytes())); n != 0 || !errors.Is(e, io.EOF) {
		t.Fatal(n, e)
	}
	if _, e := (CompiledPlacementBody{}).ReadAt(nil, 0); !errors.Is(e, ErrCompiledPlacements) {
		t.Fatal(e)
	}
	if (CompiledPlacementBody{}).Bytes() != 0 {
		t.Fatal("zero body length")
	}
	for _, q := range []*CompiledPlacements{nil, {}} {
		if _, e := q.RawBody(0); e == nil {
			t.Fatal("zero RawBody")
		}
		if _, e := q.Voxel(0); e == nil {
			t.Fatal("zero Voxel")
		}
		if _, e := q.DistanceCloud(0); e == nil {
			t.Fatal("zero Cloud")
		}
		if _, e := q.VoxelBlocks(0); e == nil {
			t.Fatal("zero iterator")
		}
	}
	for _, i := range []int{-1, 1, math.MaxInt} {
		if _, e := p.VoxelBlockSpan(0, i); e == nil {
			t.Fatal("block bounds", i)
		}
		if _, e := p.RawBody(i); i != 0 && e == nil {
			t.Fatal("row bounds", i)
		}
	}
	if _, e := p.DistanceCloud(0); e == nil {
		t.Fatal("wrong kind")
	}
	var zero CompiledVoxelBlockIterator
	var nilIt *CompiledVoxelBlockIterator
	for _, q := range []*CompiledVoxelBlockIterator{&zero, nilIt} {
		if _, ok, e := q.Next(); ok || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("zero Next", e)
		}
	}
	// Body/iterator retain the immutable owner even after other handles die.
	p = nil
	c = nil
	runtime.GC()
	if _, ok, e := it.Next(); !ok || e != nil {
		t.Fatal("iterator lifetime", e)
	}
	last = [8]byte{}
	if _, e := body.ReadAt(last[:3], int64(body.Bytes())-3); e != nil || last[2] != 3 {
		t.Fatal("body lifetime", e)
	}
}

func TestCompiledVoxelCloudIteratorClonesSharedZeroAllocation(t *testing.T) {
	r := voxelCloudVoxel(32, 3, []byte{1, 2, 3}, nil, []byte{4, 5})
	c, p := voxelCloudIndex(t, r, 0)
	before := sha256.Sum256(c.data)
	it, e := p.VoxelBlocks(0)
	if e != nil {
		t.Fatal(e)
	}
	first, ok, e := it.Next()
	if e != nil || !ok || first.Index != 0 {
		t.Fatal(e)
	}
	clone := it
	a, ok, e := it.Next()
	b, ok2, e2 := clone.Next()
	if e != nil || e2 != nil || !ok || !ok2 || a != b || a.Index != 1 || a.Data.Bytes != 0 {
		t.Fatal("cloned cursor", e, e2)
	}
	for _, q := range []*CompiledVoxelBlockIterator{&it, &clone} {
		if v, ok, e := q.Next(); !ok || e != nil || v.Index != 2 {
			t.Fatal(e)
		}
		for range 2 {
			if v, ok, e := q.Next(); ok || e != nil || v != (CompiledVoxelBlockReference{}) {
				t.Fatal("repeated EOF", v, e)
			}
		}
	}
	body, _ := p.RawBody(0)
	var dst [16]byte
	if n := testing.AllocsPerRun(100, func() {
		_, _ = p.Voxel(0)
		_, _ = p.VoxelBlockSpan(0, 2)
		b, _ := p.RawBody(0)
		_, _ = b.ReadAt(dst[:], 0)
		q, _ := p.VoxelBlocks(0)
		for {
			_, ok, e := q.Next()
			if e != nil {
				panic(e)
			}
			if !ok {
				break
			}
		}
	}); n != 0 {
		t.Fatal("view/getter/iterator allocations", n)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				q, _ := p.VoxelBlocks(0)
				for i := 0; i < 3; i++ {
					v, ok, e := q.Next()
					if e != nil || !ok || v.Index != uint32(i) {
						t.Error("shared cursor", e)
						return
					}
				}
				var copy [4]byte
				if _, e := body.ReadAt(copy[:], 0); e != nil {
					t.Error(e)
				}
				copy[0] ^= 255
			}
		}()
	}
	wg.Wait()
	if sha256.Sum256(c.data) != before {
		t.Fatal("immutable owner changed")
	}
}

func voxelCloudBoundaryInputs() map[string][]byte {
	cloud := voxelCloudCloud(0)
	base := voxelCloudVoxel(0, 0)
	two := voxelCloudVoxel(32, 2, []byte("xyz"), nil)
	m := map[string][]byte{"cloud-fixed79": cloud, "voxel-version5-no-tail": base, "no-tail-does-not-consume-next-type14": append(append([]byte(nil), base...), cloud...), "two-blocks-including-zero": two, "two-blocks-then-cloud-no-resync": append(append([]byte(nil), two...), cloud...)}
	for _, n := range []int{0, 1, 3, 4, 40, 82} {
		m["cloud-truncated-"+strconv.Itoa(n)] = cloud[:n]
	}
	for _, n := range []int{4, 43, len(base) - 1} {
		m["voxel-fixed-truncated-"+strconv.Itoa(n)] = base[:n]
	}
	v := voxelCloudVoxel(0, 0)
	voxelCloudPut(v, 43, 4)
	m["invalid-version-no-guess"] = v
	for _, n := range []int32{0, -1, math.MinInt32} {
		m["count-"+strconv.Itoa(int(n))] = voxelCloudVoxel(32, n)
	}
	for _, n := range []int{198779, 198780, 198782, len(two) - 1} {
		m["tail-truncated-"+strconv.Itoa(n)] = two[:n]
	}
	for _, n := range []int32{1, math.MaxInt32} {
		m["positive-count-without-length-"+strconv.Itoa(int(n))] = voxelCloudVoxel(32, n)
	}
	for _, n := range []int32{-1, -4, math.MinInt32, math.MaxInt32} {
		v := voxelCloudVoxel(32, 1, nil)
		voxelCloudPut(v, 198783, uint32(n))
		m["length-"+strconv.Itoa(int(n))] = v
	}
	return m
}

func TestCompiledVoxelCloudIndependentBoundariesAndOriginalClouds(t *testing.T) {
	boundary, original := os.Getenv("ZONEGO_VOXEL_BOUNDARY_VECTORS"), os.Getenv("ZONEGO_VOXEL_ORIGINAL_VECTORS")
	if boundary == "" || original == "" {
		t.Skip("explicit pinned native-derived boundary and original cloud records")
	}
	load := func(path, sha string) []byte {
		t.Helper()
		b, e := os.ReadFile(path)
		if e != nil || voxelCloudSHA(b) != sha {
			t.Fatal("corpus identity", path, e)
		}
		return b
	}
	b := load(boundary, "11e6c018a58913f559de0b435dea7e8e8dcf752b7830f1319963c4710a4bb986")
	var corpus struct {
		Cases []struct {
			Name       string
			InputSHA   string `json:"input_sha256"`
			InputBytes int    `json:"input_bytes"`
			Accepted   bool
			Bytes      uint32 `json:"record_bytes"`
			Spans      []struct {
				Offset uint32 `json:"body_offset"`
				Bytes  uint32
			} `json:"block_spans"`
		}
	}
	if e := json.Unmarshal(b, &corpus); e != nil || len(corpus.Cases) != 28 {
		t.Fatal("boundary corpus", e)
	}
	inputs := voxelCloudBoundaryInputs()
	if len(inputs) != 28 {
		t.Fatal("fixture count", len(inputs))
	}
	for _, v := range corpus.Cases {
		r, found := inputs[v.Name]
		if !found || len(r) != v.InputBytes || voxelCloudSHA(r) != v.InputSHA {
			t.Fatal("independent fixture mismatch", v.Name)
		}
		kind := uint32(6)
		if strings.HasPrefix(v.Name, "cloud") {
			kind = 14
		}
		width, e := compiledVoxelCloudRecordBytes(kind, r)
		if (e == nil) != v.Accepted || v.Accepted && width != v.Bytes {
			t.Fatal(v.Name, width, e)
		}
		if !v.Accepted {
			continue
		}
		_, p := voxelCloudIndex(t, r, 1)
		if kind == 6 {
			q, _ := p.VoxelBlocks(0)
			for i, want := range v.Spans {
				got, ok, e := q.Next()
				if !ok || e != nil || got.Index != uint32(i) || got.Data != (CompiledPlacementByteSpan{want.Offset, want.Bytes}) {
					t.Fatal("independent span", v.Name, got, e)
				}
			}
			if _, ok, e := q.Next(); ok || e != nil {
				t.Fatal(e)
			}
		}
	}
	b = load(original, "4f6592bfccadebb8acb9a484c531561570200173edb5bd8e9f1137c69a854d89")
	var originals struct {
		Vectors []struct {
			Record  struct{ Kind uint32 }
			Details struct {
				Raw      string `json:"raw_hex"`
				SHA      string `json:"record_SHA256"`
				Material int32  `json:"material_i32"`
			}
		}
	}
	if e := json.Unmarshal(b, &originals); e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, v := range originals.Vectors {
		if v.Record.Kind != 14 {
			continue
		}
		r, e := hex.DecodeString(v.Details.Raw)
		if e != nil || voxelCloudSHA(r) != v.Details.SHA {
			t.Fatal(e)
		}
		_, p := voxelCloudIndex(t, r, 1)
		got, e := p.DistanceCloud(0)
		if e != nil || got.MaterialIndex != v.Details.Material {
			t.Fatal(e)
		}
		for i, w := range got.BoundsBits {
			if w != binary.LittleEndian.Uint32(r[4+4*i:]) {
				t.Fatal("original bounds")
			}
		}
		for i, w := range got.PositionBits {
			if w != binary.LittleEndian.Uint32(r[4+39+4*i:]) {
				t.Fatal("original pos")
			}
		}
		for i, w := range got.Field33Words {
			if w != binary.LittleEndian.Uint32(r[4+51+4*i:]) {
				t.Fatal("original fields")
			}
		}
		body, _ := p.RawBody(0)
		var raw [79]byte
		if n, e := body.ReadAt(raw[:], 0); n != 79 || e != nil || !bytes.Equal(raw[:], r[4:]) {
			t.Fatal("original body", e)
		}
		n++
	}
	if n != 2 {
		t.Fatal("original cloud count", n)
	}
	t.Log("independent boundaries=28 original raw cloud records=2; dense original voxel not copied")
}

func FuzzCompiledVoxelCloudReferences(f *testing.F) {
	for _, tail := range [][]byte{nil, {0, 0, 0, 0}, {0xff, 0xff, 0xff, 0xff}, {2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, voxelCloudCloud(0)} {
		f.Add(tail, int32(5), uint8(32))
	}
	f.Add([]byte{}, int32(5), uint8(0))
	f.Add([]byte{}, int32(4), uint8(0))
	f.Fuzz(func(t *testing.T, tail []byte, version int32, flags uint8) {
		if len(tail) > 4096 {
			return
		}
		raw := voxelCloudVoxel(0, 0)
		voxelCloudPut(raw, 43, uint32(version))
		raw[71] = flags
		raw = append(raw, tail...)
		c, e := parseCompiledCellOwned(placementCellFixture(1, 1, compiledNodeFixture(0, raw)))
		if e != nil {
			t.Fatal(e)
		}
		before := sha256.Sum256(c.data)
		p, e := IndexCompiledPlacementsVoxelArchiveLab(c)
		q, e2 := IndexCompiledPlacementsVoxelArchiveLab(c)
		if (e == nil) != (e2 == nil) {
			t.Fatal("nondeterministic")
		}
		if e != nil {
			if p != nil || q != nil {
				t.Fatal("partial index")
			}
		} else {
			var total uint32
			for row := 0; row < p.RecordCount(); row++ {
				m, e := p.Record(row)
				if e != nil || m.PayloadOffset != total {
					t.Fatal(e)
				}
				total += m.Bytes
				b, e := p.RawBody(row)
				if e != nil || b.Bytes() != m.Bytes-4 {
					t.Fatal(e)
				}
				var dst [8]byte
				if _, e := b.ReadAt(dst[:], 0); e != nil {
					t.Fatal(e)
				}
				if m.Kind == 6 {
					v, e := p.Voxel(row)
					if e != nil {
						t.Fatal(e)
					}
					it, e := p.VoxelBlocks(row)
					if e != nil {
						t.Fatal(e)
					}
					var n uint32
					for {
						block, ok, e := it.Next()
						if e != nil {
							t.Fatal(e)
						}
						if !ok {
							break
						}
						if block.Index != n || uint64(block.Data.BodyOffset)+uint64(block.Data.Bytes) > uint64(b.Bytes()) {
							t.Fatal("span")
						}
						n++
					}
					if n != v.BlockCount {
						t.Fatal("block count")
					}
				}
			}
			if total != uint32(len(raw)) || p.IndexBytes() != 8*p.RecordCount() {
				t.Fatal("extent/index")
			}
		}
		if sha256.Sum256(c.data) != before {
			t.Fatal("mutable owner")
		}
	})
}
