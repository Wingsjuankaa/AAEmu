package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func nativeTestCell(side uint16) []byte {
	b := make([]byte, 160)
	for i, v := range []uint32{24, 0, 4096, 2, 64, 128} {
		binary.LittleEndian.PutUint32(b[i*4:], v)
	}
	for i := 24; i < 160; i++ {
		b[i] = byte(i * 7)
	} // opaque header bits need not become floats
	row := 0
	var walk func(int, int, int)
	walk = func(x, y, width int) {
		at := len(b)
		b = append(b, make([]byte, 45)...)
		binary.LittleEndian.PutUint32(b[at:], 5)
		for i, v := range []float32{float32(x), float32(y), 0, float32(x + width), float32(y + width), 500} {
			binary.LittleEndian.PutUint32(b[at+4+i*4:], math.Float32bits(v))
		}
		b[at+28] = 0xe3
		binary.LittleEndian.PutUint32(b[at+29:], math.Float32bits(3))
		binary.LittleEndian.PutUint32(b[at+33:], math.Float32bits(.125))
		n := uint16(0)
		if width == 64 {
			n = side
		}
		binary.LittleEndian.PutUint16(b[at+37:], n)
		binary.LittleEndian.PutUint16(b[at+39:], 0xa55a)
		binary.LittleEndian.PutUint32(b[at+41:], 3)
		for i := 0; i < int(n)*int(n); i++ {
			u := uint16((i&2047)<<5) | uint16(i&31)
			if n == 2 {
				u = []uint16{0x15, 0x41f, 0x803, 0xc10}[i]
			}
			if i == 0 {
				u = 0x15
			}
			var v [2]byte
			binary.LittleEndian.PutUint16(v[:], u)
			b = append(b, v[:]...)
		}
		for i := 0; i < 5; i++ {
			var v [4]byte
			binary.LittleEndian.PutUint32(v[:], uint32(row*5+i))
			b = append(b, v[:]...)
		}
		b = append(b, 0x81, 0x82, 0x83)
		b = append(b, make([]byte, 36)...)
		row++
		if width > 64 {
			h := width / 2
			for c := 0; c < 4; c++ {
				walk(x+(c&1)*h, y+(c>>1)*h, h)
			}
		}
	}
	walk(0, 0, 1024)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)))
	return b
}
func nativeTestParse(t *testing.T, side uint16) *NativeTerrainCellSamplesV1 {
	t.Helper()
	v, e := parseNativeTerrainOwned(nativeTestCell(side), 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestNativeTerrainSamplesAndLOD(t *testing.T) {
	for _, tc := range []struct {
		side  uint16
		shift uint8
		inv   float32
	}{{0, 0, 1}, {2, 5, 1.0 / 32}, {5, 3, 1.0 / 8}, {9, 2, 1.0 / 4}, {17, 1, .5}, {33, 0, 1}} {
		p := nativeTestParse(t, tc.side)
		n, ok := p.Node(4)
		if !ok || n.Side != tc.side || n.Shift != tc.shift || n.InverseLOD != tc.inv || n.SampleOffset != n.RecordOffset+45 || n.SidePaddingRaw != 0xa55a || n.FlagsRaw != 0xe3 {
			t.Fatal(tc, n)
		}
		if n.WidthMeters != 64 || n.OriginMeters != [2]int32{0, 0} || n.SurfaceBytes != 3 || n.TrailerOffset != n.SurfaceOffset+3 {
			t.Fatal("node layout", n)
		}
		got, e := p.Sample(0, 0)
		if e != nil {
			t.Fatal(e)
		}
		rawType, present := got.TypeLow5()
		if tc.side == 0 {
			if got.HasSamples || present || !got.Hole || got.SourceHeight != 0 {
				t.Fatal("absent samples", got)
			}
			continue
		}
		if !got.HasSamples || !present || rawType != 21 || got.Hole || got.SourceHeight != 3 {
			t.Fatal("bit4 must remain type, not height", got, rawType)
		}
	}
	p := nativeTestParse(t, 2)
	for _, tc := range []struct {
		x, y int
		h    float32
	}{{0, 0, 3}, {16, 16, 195}, {31, 31, 375}, {32, 32, 3}, {511, 511, 375}} {
		got, e := p.Sample(tc.x, tc.y)
		if e != nil || got.SourceHeight != tc.h {
			t.Fatal(tc, got, e)
		}
	}
	// A hole is the type result. Height remains a separate source computation.
	raw := nativeTestCell(33)
	p, e := parseNativeTerrainOwned(raw, 7, 7)
	if e != nil {
		t.Fatal(e)
	}
	at := p.offsets[4] + 45
	binary.LittleEndian.PutUint16(raw[at:], 0x41f)
	// Reparse owned test data after mutation; public callers cannot retain this alias.
	p, e = parseNativeTerrainOwned(raw, 7, 7)
	if e != nil {
		t.Fatal(e)
	}
	got, e := p.Sample(0, 0)
	ty, present := got.TypeLow5()
	if e != nil || !present || ty != 31 || !got.Hole || got.SourceHeight != 131 || got.GlobalQ != [2]uint16{3584, 3584} {
		t.Fatal(got, ty, present, e)
	}
	n, _ := p.Node(4)
	if n.OriginMeters != [2]int32{7168, 7168} {
		t.Fatal(n)
	}
	_, e = p.Sample(511, 511)
	if e != nil {
		t.Fatal(e)
	}
}

func TestNativeTerrainBoundsOwnershipAndSharing(t *testing.T) {
	raw := nativeTestCell(2)
	path := filepath.Join(t.TempDir(), "heightmap.dat")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(raw)
	p, e := LoadNativeTerrainCellSamplesV1(path, hex.EncodeToString(sum[:]), 7, 7)
	if e != nil {
		t.Fatal(e)
	}
	if p.InputSHA256() != hex.EncodeToString(sum[:]) || p.InputBytes() != len(raw) || p.IndexBytes() != 1876 || p.RetainedBytes() != len(raw)+1910 || p.NodeCount() != 341 {
		t.Fatal("provenance/budget")
	}
	x, y := p.Cell()
	if x != 7 || y != 7 {
		t.Fatal(x, y)
	}
	header := p.Header160()
	header[0] = 0
	var copied [160]byte
	if n, e := p.CopyBytes(0, copied[:]); e != nil || n != 160 || copied[0] != 24 {
		t.Fatal(n, e)
	}
	copied[0] = 0
	if e := os.WriteFile(path, make([]byte, len(raw)), 0600); e != nil {
		t.Fatal(e)
	}
	v, e := p.Sample(16, 16)
	if e != nil || v.SourceHeight != 195 || v.GlobalQ != [2]uint16{3600, 3600} {
		t.Fatal("owned input", v, e)
	}
	if _, e = LoadNativeTerrainCellSamplesV1(path, hex.EncodeToString(sum[:]), 0, 0); e == nil {
		t.Fatal("changed source accepted")
	}
	if _, e = LoadNativeTerrainCellSamplesV1("not-opened", "", -1, 0); !errors.Is(e, ErrNativeTerrainRange) {
		t.Fatal(e)
	}
	for _, xy := range [][2]int{{-1, 0}, {0, -1}, {512, 0}, {0, 512}, {math.MaxInt, 0}} {
		if _, e = p.Sample(xy[0], xy[1]); !errors.Is(e, ErrNativeTerrainRange) {
			t.Fatal(xy, e)
		}
	}
	for _, row := range []int{-1, 341, math.MaxInt} {
		if _, ok := p.Node(row); ok {
			t.Fatal(row)
		}
		if _, ok := p.RawSample(row, 0, 0); ok {
			t.Fatal(row)
		}
	}
	if _, ok := p.RawSample(4, 2, 0); ok {
		t.Fatal("sample range")
	}
	if _, e = p.CopyBytes(math.MaxUint32, copied[:]); !errors.Is(e, ErrNativeTerrainRange) {
		t.Fatal(e)
	}
	allocs := testing.AllocsPerRun(1000, func() {
		v, e := p.Sample(31, 31)
		if e != nil || v.SourceHeight != 375 {
			panic("sample")
		}
	})
	if allocs != 0 {
		t.Fatal("sample allocated", allocs)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 2000; j++ {
				s, e := p.Sample(j%512, (j*7)%512)
				if e != nil || !s.HasSamples {
					t.Error("shared query", e)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestNativeTerrainRejectsUnsupportedOrTruncated(t *testing.T) {
	base := nativeTestCell(2)
	for _, n := range []int{0, 4, 159, 160, 204, len(base) - 1} {
		b := append([]byte(nil), base[:n]...)
		if n >= 8 {
			binary.LittleEndian.PutUint32(b[4:], uint32(n))
		}
		if _, e := parseNativeTerrainOwned(b, 0, 0); e == nil {
			t.Fatal("truncated", n)
		}
	}
	for _, tc := range []struct {
		name    string
		mut     func([]byte)
		profile bool
	}{
		{"version", func(b []byte) { binary.LittleEndian.PutUint32(b, 23) }, true},
		{"unit", func(b []byte) { binary.LittleEndian.PutUint32(b[12:], 3) }, true},
		{"mapunits", func(b []byte) { binary.LittleEndian.PutUint32(b[8:], 8192) }, true},
		{"sector", func(b []byte) { binary.LittleEndian.PutUint32(b[16:], 128) }, true},
		{"table", func(b []byte) { binary.LittleEndian.PutUint32(b[20:], 64) }, true},
		{"nodes", func(b []byte) { binary.LittleEndian.PutUint32(b[160:], 4) }, true},
		{"side1", func(b []byte) { binary.LittleEndian.PutUint16(b[160+37:], 1) }, true},
		{"sidehuge", func(b []byte) { binary.LittleEndian.PutUint16(b[160+37:], 65535) }, true},
		{"sideunobserved", func(b []byte) { binary.LittleEndian.PutUint16(b[160+37:], 3) }, true},
		{"extraoverflow", func(b []byte) { binary.LittleEndian.PutUint32(b[160+41:], math.MaxUint32) }, false},
		{"origin", func(b []byte) { binary.LittleEndian.PutUint32(b[164:], math.Float32bits(1)) }, true},
		{"nanoffset", func(b []byte) { binary.LittleEndian.PutUint32(b[160+29:], 0x7fc00000) }, true},
		{"infrange", func(b []byte) { binary.LittleEndian.PutUint32(b[160+33:], 0x7f800000) }, true},
		{"overflowrange", func(b []byte) { binary.LittleEndian.PutUint32(b[160+33:], math.Float32bits(math.MaxFloat32)) }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), base...)
			tc.mut(b)
			_, e := parseNativeTerrainOwned(b, 0, 0)
			if e == nil || !errors.Is(e, ErrNativeTerrain) || (tc.profile && !errors.Is(e, ErrNativeTerrainProfile)) {
				t.Fatal(e)
			}
		})
	}
	b := append(append([]byte(nil), base...), 0)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)))
	if _, e := parseNativeTerrainOwned(b, 0, 0); e == nil {
		t.Fatal("trailing data")
	}
	if _, e := parseNativeTerrainOwned(base, 8, 0); !errors.Is(e, ErrNativeTerrainRange) {
		t.Fatal(e)
	}
}

func FuzzNativeTerrain(f *testing.F) {
	f.Add(nativeTestCell(2))
	f.Add(nativeTestCell(0))
	f.Add([]byte("terrain"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > MaxNativeTerrainBytes {
			return
		}
		p, e := parseNativeTerrainOwned(b, 0, 0)
		if e != nil {
			return
		}
		if p.NodeCount() != 341 {
			t.Fatal("count")
		}
		for _, q := range [][2]int{{0, 0}, {31, 31}, {511, 511}} {
			if _, e := p.Sample(q[0], q[1]); e != nil {
				t.Fatal(e)
			}
			v, e := p.SourceHeightAt(float32(q[0]*2)+.25, float32(q[1]*2)+.75)
			if e == nil && (!nativeTerrainFinite(v) || v < 0) || e != nil && !errors.Is(e, ErrNativeTerrainProfile) {
				t.Fatal("invalid source height result", v, e)
			}
		}
	})
}

// Vectors are Python derivations of verified native read order/SSE, never DLL captures.
func TestNativeTerrainOriginalDerivedVectors(t *testing.T) {
	vectorPath, assetPath := os.Getenv("AAEMU_NATIVE_TERRAIN_VECTORS"), os.Getenv("AAEMU_NATIVE_TERRAIN_ASSET")
	if vectorPath == "" || assetPath == "" {
		t.Skip("optional original asset and Python vectors")
	}
	b, e := os.ReadFile(vectorPath)
	if e != nil {
		t.Fatal(e)
	}
	var v struct {
		SHA           string `json:"asset_sha256"`
		Count         int    `json:"node_count"`
		EOF           int    `json:"eof"`
		RawSHA        string `json:"all_sample_stream_sha256"`
		ProjectionSHA string `json:"masked_height_then_low5_stream_sha256"`
		QuerySHA      string `json:"query_stream_sha256"`
		Nodes         []struct {
			Node          int       `json:"node"`
			Offset        uint32    `json:"offset"`
			Side          uint16    `json:"side_u16"`
			Padding       uint16    `json:"side_high_u16_raw"`
			Flags         byte      `json:"has_holes_raw"`
			SampleOffset  uint32    `json:"sample_offset"`
			SampleBytes   uint32    `json:"sample_bytes"`
			SampleSHA     string    `json:"samples_sha256"`
			OffsetBits    string    `json:"offset_bits_le"`
			RangeBits     string    `json:"range_bits_le"`
			Shift         uint8     `json:"shift"`
			InverseBits   string    `json:"inverse_lod_bits_le"`
			LODOffset     uint32    `json:"lod_offset"`
			LODWords      [5]uint32 `json:"lod_dwords_raw"`
			SurfaceOffset uint32    `json:"surface_bytes_offset"`
			SurfaceBytes  uint32    `json:"surface_bytes"`
			SurfaceHex    string    `json:"surface_raw_hex"`
			TrailerOffset uint32    `json:"trailer36_offset"`
			TrailerSHA    string    `json:"trailer36_sha256"`
		} `json:"nodes"`
		Queries []struct {
			Q          [2]int `json:"qxy"`
			Node       uint16 `json:"node"`
			HeightBits string `json:"height_bits_le"`
			Type       byte   `json:"type_low5"`
			Hole       bool   `json:"hole"`
		} `json:"queries"`
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	p, e := LoadNativeTerrainCellSamplesV1(assetPath, v.SHA, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	if p.NodeCount() != v.Count || p.InputBytes() != v.EOF || p.SampleStreamSHA256() != v.RawSHA || p.SourceProjectionSHA256() != v.ProjectionSHA || len(v.Queries) != 6400 {
		t.Fatal("full stream provenance/projection")
	}
	bits := func(x float32) string {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], math.Float32bits(x))
		return hex.EncodeToString(b[:])
	}
	for _, want := range v.Nodes {
		n, ok := p.Node(want.Node)
		if !ok || n.RecordOffset != want.Offset || n.Side != want.Side || n.SidePaddingRaw != want.Padding || n.FlagsRaw != want.Flags || n.SampleOffset != want.SampleOffset || n.SampleBytes != want.SampleBytes || n.Shift != want.Shift || bits(n.InverseLOD) != want.InverseBits || bits(n.HeightOffset) != want.OffsetBits || bits(n.Range) != want.RangeBits || n.LODOffset != want.LODOffset || n.SurfaceOffset != want.SurfaceOffset || n.SurfaceBytes != want.SurfaceBytes || n.TrailerOffset != want.TrailerOffset {
			t.Fatal("node", want.Node, n)
		}
		raw := make([]byte, n.SampleBytes)
		if _, e = p.CopyBytes(n.SampleOffset, raw); e != nil {
			t.Fatal(e)
		}
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != want.SampleSHA {
			t.Fatal("sample grid", want.Node)
		}
		var lod [20]byte
		p.CopyBytes(n.LODOffset, lod[:])
		for i := 0; i < 5; i++ {
			if binary.LittleEndian.Uint32(lod[i*4:]) != want.LODWords[i] {
				t.Fatal("LOD", want.Node)
			}
		}
		extra := make([]byte, n.SurfaceBytes)
		p.CopyBytes(n.SurfaceOffset, extra)
		if hex.EncodeToString(extra) != want.SurfaceHex {
			t.Fatal("opaque surface bytes", want.Node)
		}
		var tail [36]byte
		p.CopyBytes(n.TrailerOffset, tail[:])
		if fmt.Sprintf("%x", sha256.Sum256(tail[:])) != want.TrailerSHA {
			t.Fatal("trailer", want.Node)
		}
	}
	digest := sha256.New()
	var record [17]byte
	for _, want := range v.Queries {
		got, e := p.Sample(want.Q[0], want.Q[1])
		ty, present := got.TypeLow5()
		if e != nil || !got.HasSamples || !present || got.NodeIndex != want.Node || bits(got.SourceHeight) != want.HeightBits || ty != want.Type || got.Hole != want.Hole {
			t.Fatal("query", want, got, e)
		}
		node, _ := p.Node(int(got.NodeIndex))
		quad := p.sourceHeightQuad(int(node.RecordOffset), want.Q[0], want.Q[1], node.Side)
		if bits(quad[0]) != want.HeightBits {
			t.Fatal("height quad lost original independently derived sample", want, quad)
		}
		binary.LittleEndian.PutUint32(record[:], uint32(want.Q[0]))
		binary.LittleEndian.PutUint32(record[4:], uint32(want.Q[1]))
		binary.LittleEndian.PutUint32(record[8:], uint32(got.NodeIndex))
		binary.LittleEndian.PutUint32(record[12:], math.Float32bits(got.SourceHeight))
		record[16] = ty
		digest.Write(record[:])
	}
	if hex.EncodeToString(digest.Sum(nil)) != v.QuerySHA {
		t.Fatal("6400 vector stream")
	}
}
