package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"sync"
	"testing"
)

// Reference representation: materialize exactly the loader's two f32 additions
// into another block, then use the previously validated no-offset query. This
// checks the adapter against that representation, not a captured native oracle.
func materializedAreaPointsIEEE(points []Vec3, offset Vec2) ([]Vec3, bool) {
	result := make([]Vec3, len(points))
	for i, p := range points {
		result[i] = Vec3{float32(p.X + offset.X), float32(p.Y + offset.Y), p.Z}
		if !finiteVector(result[i]) {
			return nil, false
		}
	}
	return result, true
}

func TestArchivedModifierOffsetIEEEIsNotInverseQueryTranslation(t *testing.T) {
	// Both X edges collapse to 16384 after ADDSS. Inverse query translation
	// incorrectly reports inside the original narrow rectangle instead.
	points := []Vec3{{-.0001, -1, 0}, {.0001, -1, 0}, {.0001, 1, 0}, {-.0001, 1, 0}}
	block := areaQueryFixture(t, points, 0, 0, 0)
	inside, err := block.ContainsArchivedModifierOffsetIEEE(0, Vec3{16384, 0, 0}, Vec2{16384, 0})
	if err != nil || inside {
		t.Fatalf("collapsed translated rectangle: %v %v", inside, err)
	}
	naive, err := block.ContainsArchivedModifierIEEE(0, Vec3{0, 0, 0})
	if err != nil || !naive {
		t.Fatalf("counterexample no longer distinguishes the unsafe inverse: %v %v", naive, err)
	}
	index, _ := block.recordIndex(AreaNavigationModifiers, 0)
	bounds, err := block.areaQueryBoundsFrameIEEE(index, areaQueryFrameIEEE{offset: Vec2{16384, 0}, applyOffset: true})
	if err != nil || bounds.Min.X != 16384 || bounds.Max.X != 16384 {
		t.Fatalf("ADDSS collapse was not retained: %+v %v", bounds, err)
	}
}

func TestArchivedModifierOffsetIEEEEqualsMaterializedLoaderCoordinates(t *testing.T) {
	shapes := [][]Vec3{nil, {{1, 1, 8}}, {{0, 0, 8}, {4, 0, 8}, {4, 4, 8}, {0, 4, 8}},
		{{0, 0, 8}, {4, 0, 8}, {4, 4, 8}, {2, 2, 8}, {0, 4, 8}},
		{{0, 0, 8}, {4, 4, 8}, {0, 4, 8}, {4, 0, 8}}}
	offsets := []Vec2{{}, {32, -16}, {-16384, 4096}, {100000, -100000}, {math.SmallestNonzeroFloat32, 0}}
	for shape, points := range shapes {
		block := areaQueryFixture(t, points, 1, 7, 9)
		for _, offset := range offsets {
			transformed, ok := materializedAreaPointsIEEE(points, offset)
			if !ok {
				t.Fatal("finite fixture overflowed")
			}
			reference := areaQueryFixture(t, transformed, 1, 7, 9)
			for _, local := range []Vec3{{-1, 1, 8}, {0, 0, 7}, {1, 1, 8}, {4, 2, 9}, {2, 4, 8}, {2, 2, 6}, {2, 2, 10}} {
				query := Vec3{float32(local.X + offset.X), float32(local.Y + offset.Y), local.Z}
				want, wantErr := reference.ContainsArchivedModifierIEEE(0, query)
				got, err := block.ContainsArchivedModifierOffsetIEEE(0, query, offset)
				if got != want || err != wantErr {
					t.Fatalf("shape %d offset %+v query %+v: %v/%v, materialized %v/%v", shape, offset, query, got, err, want, wantErr)
				}
			}
		}
	}
}

func TestArchivedModifierOffsetIEEEPreservesReadAddOrderAndZ(t *testing.T) {
	negativeZero := math.Float32frombits(0x80000000)
	points := []Vec3{{negativeZero, negativeZero, negativeZero}}
	block := areaQueryFixture(t, points, 1, 7, 9)
	index, _ := block.recordIndex(AreaNavigationModifiers, 0)
	raw, _ := block.areaQueryPointFrameIEEE(index, 0, areaQueryFrameIEEE{})
	added, err := block.areaQueryPointFrameIEEE(index, 0, areaQueryFrameIEEE{applyOffset: true})
	if err != nil || math.Float32bits(raw.X) != 0x80000000 || math.Float32bits(raw.Y) != 0x80000000 ||
		math.Float32bits(added.X) != 0 || math.Float32bits(added.Y) != 0 || math.Float32bits(added.Z) != 0x80000000 {
		t.Fatalf("raw and ADDSS(+0) frames conflated or Z translated: %+v %+v %v", raw, added, err)
	}
	added, err = block.areaQueryPointFrameIEEE(index, 0, areaQueryFrameIEEE{offset: Vec2{negativeZero, negativeZero}, applyOffset: true})
	if err != nil || math.Float32bits(added.X) != 0x80000000 || math.Float32bits(added.Y) != 0x80000000 {
		t.Fatalf("negative zero addition: %+v %v", added, err)
	}
	tiny := areaQueryFixture(t, []Vec3{{math.SmallestNonzeroFloat32, 0, 8}}, 0, 0, 0)
	tinyIndex, _ := tiny.recordIndex(AreaNavigationModifiers, 0)
	p, err := tiny.areaQueryPointFrameIEEE(tinyIndex, 0, areaQueryFrameIEEE{offset: Vec2{math.SmallestNonzeroFloat32, 0}, applyOffset: true})
	if err != nil || math.Float32bits(p.X) != 2 || p.Z != 8 {
		t.Fatalf("IEEE subnormal addition or Z changed: %+v %v", p, err)
	}
}

func TestArchivedModifierOffsetIEEERejectsInvalidContextAndOverflow(t *testing.T) {
	block := areaQueryFixture(t, []Vec3{{0, 0, 8}, {4, 0, 8}, {0, 4, 8}}, 1, 7, 9)
	for _, offset := range []Vec2{{float32(math.NaN()), 0}, {0, float32(math.Inf(1))}, {float32(math.Inf(-1)), 0}} {
		if got, err := block.ContainsArchivedModifierOffsetIEEE(0, Vec3{1, 1, 0}, offset); got || !errors.Is(err, ErrAreaQueryNonfinite) {
			t.Fatalf("nonfinite context escaped even outside Z: %v %v", got, err)
		}
	}
	for _, row := range []int{-1, 1} {
		if got, err := block.ContainsArchivedModifierOffsetIEEE(row, Vec3{}, Vec2{}); got || !errors.Is(err, ErrAreaBlock) {
			t.Fatalf("invalid row: %v %v", got, err)
		}
	}
	if got, err := (*AreaBlock)(nil).ContainsArchivedModifierOffsetIEEE(0, Vec3{}, Vec2{}); got || !errors.Is(err, ErrAreaBlock) {
		t.Fatalf("nil block: %v %v", got, err)
	}
	large := areaQueryFixture(t, []Vec3{{math.MaxFloat32, 0, 0}, {0, 4, 0}, {0, 0, 0}}, 0, 0, 0)
	if got, err := large.ContainsArchivedModifierOffsetIEEE(0, Vec3{}, Vec2{math.MaxFloat32, 0}); got || !errors.Is(err, ErrAreaQueryArithmetic) {
		t.Fatalf("translated overflow accepted: %v %v", got, err)
	}
	outsideZ := areaQueryFixture(t, []Vec3{{math.MaxFloat32, 0, 8}, {0, 4, 8}, {0, 0, 8}}, 1, 7, 9)
	if got, err := outsideZ.ContainsArchivedModifierOffsetIEEE(0, Vec3{}, Vec2{math.MaxFloat32, 0}); got || !errors.Is(err, ErrAreaQueryArithmetic) {
		t.Fatalf("outside-Z query hid an invalid prepared frame: %v %v", got, err)
	}
}

func TestArchivedModifierOffsetIEEEResolvesEachRecordWithoutSharedState(t *testing.T) {
	points := [][]Vec3{{{0, 0, 8}, {4, 0, 8}, {4, 4, 8}, {0, 4, 8}},
		{{10, 10, 18}, {14, 10, 18}, {14, 14, 18}, {10, 14, 18}}}
	names := []string{"a", "different-length\x00\xff-record"}
	records := make([][]byte, 2)
	for row := range records {
		records[row] = areaTestModifier(names[row], points[row])
		o := 4 + len(names[row])
		binary.LittleEndian.PutUint32(records[row][o+17:], math.Float32bits(1))
		binary.LittleEndian.PutUint32(records[row][o+25:], math.Float32bits(float32(9+10*row)))
		binary.LittleEndian.PutUint32(records[row][o+29:], math.Float32bits(float32(7+10*row)))
	}
	block, err := parseAreaBlock(areaTestBlock([4][][]byte{nil, records}, nil), true)
	if err != nil {
		t.Fatal(err)
	}
	offset := Vec2{16384, -8192}
	for row := 0; row < 2; row++ {
		for queryRow := 0; queryRow < 2; queryRow++ {
			q := Vec3{offset.X + float32(1+10*queryRow), offset.Y + float32(1+10*queryRow), float32(8 + 10*queryRow)}
			got, err := block.ContainsArchivedModifierOffsetIEEE(row, q, offset)
			if err != nil || got != (row == queryRow) {
				t.Fatalf("row %d, query from %d: %v %v", row, queryRow, got, err)
			}
		}
	}
}

func TestArchivedModifierOffsetIEEESharesOneBufferAcrossContexts(t *testing.T) {
	block := areaQueryFixture(t, []Vec3{{0, 0, 8}, {4, 0, 8}, {4, 4, 8}, {0, 4, 8}}, 1, 7, 9)
	before := bytes.Clone(block.data)
	if allocations := testing.AllocsPerRun(1000, func() {
		got, err := block.ContainsArchivedModifierOffsetIEEE(0, Vec3{16385, -8191, 8}, Vec2{16384, -8192})
		if !got || err != nil {
			panic("offset query changed")
		}
	}); allocations != 0 {
		t.Fatalf("offset query allocated %v objects", allocations)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			offset := Vec2{float32(i * 1024), float32(-i * 512)}
			for iteration := 0; iteration < 100; iteration++ {
				query := Vec3{float32(offset.X + 1), float32(offset.Y + 1), 8}
				if got, err := block.ContainsArchivedModifierOffsetIEEE(0, query, offset); !got || err != nil {
					t.Error("context contaminated another query", got, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	if !bytes.Equal(before, block.data) || block.SHA256() != areaTestSHA(before) {
		t.Fatal("context query changed shared bytes or provenance")
	}
}

func FuzzArchivedModifierOffsetIEEE(f *testing.F) {
	points := []Vec3{{-.0001, -1, 0}, {.0001, -1, 0}, {.0001, 1, 0}, {-.0001, 1, 0}}
	block, err := parseAreaBlock(areaQueryBytes(points, 0, 0, 0), true)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(float32(16384), float32(0), float32(16384), float32(0))
	f.Add(float32(0), float32(0), float32(0), float32(0))
	f.Fuzz(func(t *testing.T, x, y, ox, oy float32) {
		before := sha256.Sum256(block.data)
		point, offset := Vec3{x, y, 0}, Vec2{ox, oy}
		got, err := block.ContainsArchivedModifierOffsetIEEE(0, point, offset)
		if !finiteVector(point) || !finite(ox) || !finite(oy) {
			if got || !errors.Is(err, ErrAreaQueryNonfinite) {
				t.Fatal("nonfinite frame accepted")
			}
		} else if translated, ok := materializedAreaPointsIEEE(points, offset); ok {
			reference := areaQueryFixture(t, translated, 0, 0, 0)
			want, wantErr := reference.ContainsArchivedModifierIEEE(0, point)
			if got != want || err != wantErr {
				t.Fatal("view differs from materialized IEEE loader coordinates", got, err, want, wantErr)
			}
		} else if got || !errors.Is(err, ErrAreaQueryArithmetic) {
			t.Fatal("translated overflow accepted")
		}
		if sha256.Sum256(block.data) != before {
			t.Fatal("view mutated shared data")
		}
	})
}

func BenchmarkArchivedModifierOffsetIEEE(b *testing.B) {
	block := areaQueryFixture(b, []Vec3{{0, 0, 8}, {4, 0, 8}, {4, 4, 8}, {2, 2, 8}, {0, 4, 8}}, 1, 7, 9)
	offset := Vec2{16384, -8192}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := block.ContainsArchivedModifierOffsetIEEE(0, Vec3{16384.5, -8189, 8}, offset)
		if !got || err != nil {
			b.Fatal(got, err)
		}
		areaQueryBenchInside = got
	}
}
