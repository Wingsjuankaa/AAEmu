package geometry

import (
	"encoding/binary"
	"math"
	"testing"
)

func syntheticHeightmap(leaves, size int) []byte {
	b := make([]byte, 160)
	b[0] = 24
	for i, v := range []uint32{4096, 2, 64, 128, math.Float32bits(0.0625), math.Float32bits(100)} {
		binary.LittleEndian.PutUint32(b[8+i*4:], v)
	}
	add := func(x, y float32, n int) {
		at := len(b)
		b = append(b, make([]byte, 101+n*n*2)...)
		b[at] = 5
		width := float32(64)
		if n == 0 {
			width = 1024
		}
		for i, v := range []float32{x, y, 0, x + width, y + width, 200} {
			binary.LittleEndian.PutUint32(b[at+4+i*4:], math.Float32bits(v))
		}
		binary.LittleEndian.PutUint32(b[at+29:], math.Float32bits(10))
		binary.LittleEndian.PutUint32(b[at+33:], math.Float32bits(0.25))
		binary.LittleEndian.PutUint32(b[at+37:], uint32(n))
		for x := 0; x < n; x++ {
			for y := 0; y < n; y++ {
				binary.LittleEndian.PutUint16(b[at+45+2*(x*n+y):], uint16((x+2*y)*16|5))
			}
		}
	}
	add(1024, 3072, 0)
	for i := 0; i < leaves; i++ {
		add(float32(1024+(i/16)*64), float32(3072+(i%16)*64), size)
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)))
	return b
}

func TestHeightmapOriginalSamplesAndSmallGridInterpolation(t *testing.T) {
	for _, size := range []int{5, 9, 17, 33} {
		h, err := parseHeightmap(syntheticHeightmap(256, size))
		if err != nil {
			t.Fatal(err)
		}
		if h.NodeCount() != 257 || h.Header().UnitMeters != 2 {
			t.Fatal("header/nodes")
		}
		raw, ok := h.RawSample(1, size-1, size-1)
		if !ok || raw != uint16(3*(size-1)*16|5) {
			t.Fatal("sample mutated/expanded")
		}
		if _, ok := h.RawSample(1, size, 0); ok {
			t.Fatal("out of bounds sample")
		}
		s, err := NewTerrainSurface(h)
		if err != nil {
			t.Fatal(err)
		}
		spacing := float32(64) / float32(size-1)
		// Half an X sample plus one full Y sample = 2.5 source units.
		v, ok := s.At(spacing/2, spacing)
		if !ok || v.Height != 20 || v.NodeSize != size || v.Metadata != [4]byte{5, 5, 5, 5} {
			t.Fatalf("size %d: %+v", size, v)
		}
		// A distant point must not repeat the first four samples (legacy upscale issue).
		v, ok = s.At(2*spacing, 3*spacing)
		if !ok || v.Height != 42 {
			t.Fatalf("distant sample %d: %+v", size, v)
		}
		for _, xy := range [][2]float32{{-1, 0}, {0, -1}, {1024, 0}, {0, 1024}, {float32(math.NaN()), 0}, {0, float32(math.Inf(1))}} {
			if _, ok := s.At(xy[0], xy[1]); ok {
				t.Fatal("fabricated floor outside cell")
			}
		}
		for _, xy := range [][2]float32{{0, 0}, {64, 64}, {1023.9, 1023.9}} {
			if _, ok := s.At(xy[0], xy[1]); !ok {
				t.Fatal("valid cell coordinate")
			}
		}
	}
}

func TestHeightmapRejectsMalformedAndUncoveredSurface(t *testing.T) {
	valid := syntheticHeightmap(1, 9)
	for n := 0; n < len(valid); n++ {
		if _, err := parseHeightmap(valid[:n]); err == nil {
			t.Fatalf("accepted truncation %d", n)
		}
	}
	mutate := func(offset int, value uint32) []byte {
		b := append([]byte(nil), valid...)
		binary.LittleEndian.PutUint32(b[offset:], value)
		return b
	}
	for _, b := range [][]byte{
		mutate(0, 25), mutate(0, 24|1<<16), mutate(160, 6), mutate(160+37, 0xffffffff),
		mutate(160+41, 0xffffffff), mutate(160+4, math.Float32bits(float32(math.Inf(1)))),
		mutate(160+33, math.Float32bits(-1)), mutate(160+33, math.Float32bits(math.MaxFloat32)), append(append([]byte(nil), valid...), 0),
	} {
		if _, err := parseHeightmap(b); err == nil {
			t.Fatal("accepted malformed heightmap")
		}
	}
	h, err := parseHeightmap(valid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewTerrainSurface(h); err == nil {
		t.Fatal("accepted missing leaf coverage")
	}
	b := syntheticHeightmap(256, 9)
	// Duplicate two leaf origins; the cell index must reject overlaps.
	second := 160 + 101 + (101 + 9*9*2)
	copy(b[second+4:second+28], b[160+101+4:160+101+28])
	h, err = parseHeightmap(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewTerrainSurface(h); err == nil {
		t.Fatal("accepted overlapping leaves")
	}
}

func TestHeightmapUnknownHoleMaskDoesNotCreateFloor(t *testing.T) {
	b := syntheticHeightmap(256, 9)
	b[160+101+28] = 1
	h, err := parseHeightmap(b)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewTerrainSurface(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.At(1, 1); ok {
		t.Fatal("unknown hole mask became solid ground")
	}
	if _, ok := s.At(65, 65); !ok {
		t.Fatal("unaffected tile lost")
	}
}

func TestTerrainQueriesDoNotAllocate(t *testing.T) {
	h, err := parseHeightmap(syntheticHeightmap(256, 17))
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewTerrainSurface(h)
	if err != nil {
		t.Fatal(err)
	}
	var sample SurfaceSample
	allocations := testing.AllocsPerRun(1000, func() {
		sample, _ = s.At(305.5, 67.25)
	})
	if allocations != 0 || sample.Height == 0 {
		t.Fatalf("query allocations: %v; sample: %+v", allocations, sample)
	}
}

func FuzzHeightmap(f *testing.F) {
	f.Add(syntheticHeightmap(1, 9))
	f.Add([]byte{})
	f.Add(syntheticHeightmap(256, 17))
	f.Fuzz(func(t *testing.T, b []byte) {
		h, err := parseHeightmap(b)
		if err != nil {
			return
		}
		_ = h.CanonicalSHA256()
		if _, ok := h.Node(-1); ok {
			t.Fatal("negative node")
		}
		if _, ok := h.Node(h.NodeCount()); ok {
			t.Fatal("node past end")
		}
		for i := 0; i < h.NodeCount(); i++ {
			n, _ := h.Node(i)
			if n.Size > 0 {
				if _, ok := h.RawSample(i, n.Size-1, n.Size-1); !ok {
					t.Fatal("last sample")
				}
			}
		}
		if s, err := NewTerrainSurface(h); err == nil {
			_, _ = s.At(511.25, 511.5)
		}
	})
}
