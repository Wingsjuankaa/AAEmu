package geometry

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func nativeHeightTestQuad(t *testing.T, heights [4]uint16) *NativeTerrainCellSamplesV1 {
	t.Helper()
	p := nativeTestParse(t, 33)
	at := int(p.offsets[p.leaves[0]])
	binary.LittleEndian.PutUint32(p.data[at+29:], 0)
	binary.LittleEndian.PutUint32(p.data[at+33:], math.Float32bits(1.0/32))
	for i, xy := range [][2]int{{3, 4}, {4, 4}, {3, 5}, {4, 5}} {
		// Low bits are retained metadata; GetHeight's quad masks all five.
		binary.LittleEndian.PutUint16(p.data[at+45+2*(xy[0]*33+xy[1]):], heights[i]<<5|31)
	}
	return p
}

func TestNativeTerrainSourceHeightUsesOriginalTriangleAndZeroRules(t *testing.T) {
	p := nativeHeightTestQuad(t, [4]uint16{10, 30, 50, 100})
	for _, tc := range []struct{ x, y, want float32 }{
		{6.5, 8.5, 25}, // lower triangle; bilinear would incorrectly give26.875
		{7.5, 9.5, 70}, // upper triangle; bilinear would incorrectly give71.875
		{6.5, 9.5, 45}, // exact diagonal uses the upper SSE branch
		{6, 8, 10},
	} {
		got, err := p.SourceHeightAt(tc.x, tc.y)
		if err != nil || math.Float32bits(got) != math.Float32bits(tc.want) {
			t.Fatal(tc, got, err)
		}
	}
	// The original consumer tests every corner, including h11 which has no
	// weight in the lower triangle. It does not silently use three valid ones.
	p = nativeHeightTestQuad(t, [4]uint16{10, 30, 50, 0})
	if got, err := p.SourceHeightAt(6.5, 8.5); err != nil || got != 0 {
		t.Fatal("zero corner branch", got, err)
	}
	p = nativeHeightTestQuad(t, [4]uint16{10, 30, 50, 100})
	at := int(p.offsets[p.leaves[0]])
	binary.LittleEndian.PutUint32(p.data[at+29:], math.Float32bits(-200))
	if got, err := p.SourceHeightAt(6.5, 8.5); err != nil || got != 0 {
		t.Fatal("negative interpolated terrain clamps to original zero", got, err)
	}
}

func TestNativeTerrainSourceHeightCoarseQuadKeepsBaseNodeAtBoundary(t *testing.T) {
	p := nativeTestParse(t, 2)
	// Source corners3/259/131/387, from the existing original-layout fixture.
	// The four unit samples around q3/4 are43/51/47/55.
	for _, tc := range []struct{ x, y, want float32 }{{6.5, 8.5, 46}, {63.5, 8.5, 274}} {
		got, err := p.SourceHeightAt(tc.x, tc.y)
		if err != nil || got != tc.want {
			t.Fatal("coarse source reconstruction or cross-leaf quad changed", tc, got, err)
		}
	}
	for _, side := range []uint16{2, 5, 9, 17, 33} {
		p := nativeTestParse(t, side)
		for _, xy := range [][2]int{{3, 4}, {31, 31}, {32, 32}, {511, 511}} {
			sample, err := p.Sample(xy[0], xy[1])
			row := p.leaves[(xy[0]>>5)*16+(xy[1]>>5)]
			quad := p.sourceHeightQuad(int(p.offsets[row]), xy[0], xy[1], side)
			if err != nil || math.Float32bits(quad[0]) != math.Float32bits(sample.SourceHeight) {
				t.Fatal("quad origin lost accepted original sample", side, xy, quad, sample, err)
			}
		}
	}
}

func TestNativeTerrainSourceHeightDomainAndExplicitAbsentBuffer(t *testing.T) {
	p := nativeTestParse(t, 0)
	if got, err := p.SourceHeightAt(6.5, 8.5); err != nil || got != 0 {
		t.Fatal("observed missing-buffer branch", got, err)
	}
	p = nativeTestParse(t, 33)
	if got, err := p.SourceHeightAt(1.5, 8); err != nil || got != 0 {
		t.Fatal("native outer query guard", got, err)
	}
	for _, xy := range [][2]float32{{-1, 8}, {1024, 8}, {8, 1024}, {float32(math.NaN()), 8}, {8, float32(math.Inf(1))}} {
		if _, err := p.SourceHeightAt(xy[0], xy[1]); !errors.Is(err, ErrNativeTerrainRange) {
			t.Fatal("source domain must not fabricate a surface", xy, err)
		}
	}
	var absent *NativeTerrainCellSamplesV1
	if _, err := absent.SourceHeightAt(6, 8); !errors.Is(err, ErrNativeTerrainRange) {
		t.Fatal(err)
	}
}

func TestNativeTerrainSourceHeightPreservesTranslatedArchiveAndExplicitFrame(t *testing.T) {
	p := nativeTestParse(t, 2)
	for _, offset := range p.offsets {
		at := int(offset)
		for _, field := range []int{4, 8, 16, 20} {
			shift := float32(3072)
			if field == 8 || field == 20 {
				shift = 2048
			}
			binary.LittleEndian.PutUint32(p.data[at+field:], math.Float32bits(nativeTerrainFloat(p.data, at+field)+shift))
		}
	}
	shifted, err := parseNativeTerrainOwned(p.data, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	node, _ := shifted.Node(0)
	if node.ArchivedBounds.Min.X != 3072 || node.ArchivedBounds.Min.Y != 2048 || node.OriginMeters != [2]int32{0, 1024} {
		t.Fatal("archive bounds must not become implicit logical frame", node)
	}
	if got, err := shifted.SourceHeightAt(6.5, 1032.5); err != nil || got != 46 {
		t.Fatal("explicit source frame changes height", got, err)
	}
	if _, err := shifted.SourceHeightAt(6.5, 8.5); !errors.Is(err, ErrNativeTerrainRange) {
		t.Fatal("unmapped frame accepted", err)
	}
	// One misplaced child cannot borrow the valid translated root.
	child := int(shifted.offsets[1])
	binary.LittleEndian.PutUint32(shifted.data[child+4:], math.Float32bits(3073))
	if _, err := parseNativeTerrainOwned(shifted.data, 0, 1); !errors.Is(err, ErrNativeTerrainProfile) {
		t.Fatal("incoherent translated child accepted", err)
	}
}
