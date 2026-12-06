package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
)

func areaQueryBytes(points []Vec3, height, minZ, maxZ float32) []byte {
	const name = "query\x00\xff"
	record := areaTestModifier(name, points)
	o := 4 + len(name)
	for _, field := range []struct {
		offset int
		value  float32
	}{{17, height}, {25, maxZ}, {29, minZ}} {
		binary.LittleEndian.PutUint32(record[o+field.offset:], math.Float32bits(field.value))
	}
	return areaTestBlock([4][][]byte{nil, {record}}, nil)
}

func areaQueryFixture(t testing.TB, points []Vec3, height, minZ, maxZ float32) *AreaBlock {
	t.Helper()
	block, err := parseAreaBlock(areaQueryBytes(points, height, minZ, maxZ), true)
	if err != nil {
		t.Fatal(err)
	}
	return block
}

func TestArchivedModifierIEEEInstructionDerivedVectors(t *testing.T) {
	// Proposed vectors from verified instructions, not captured native outputs.
	var vectors struct {
		Profile string `json:"profile"`
		XY      []struct {
			Label    string       `json:"label"`
			Polygon  [][2]float32 `json:"polygon"`
			BBox     []float32    `json:"bbox_explicit"`
			Point    [2]float32   `json:"point_xy"`
			Expected bool         `json:"expected"`
		} `json:"xy_cases"`
		Z []struct {
			Label    string  `json:"label"`
			Height   float32 `json:"height"`
			Z        float32 `json:"z"`
			MinZ     float32 `json:"min_z"`
			MaxZ     float32 `json:"max_z"`
			Expected bool    `json:"expected"`
		} `json:"z_cases"`
		BBox []struct {
			Label   string       `json:"label"`
			Points  [][3]float32 `json:"points"`
			MinBits [3]string    `json:"expected_min_bits"`
			MaxBits [3]string    `json:"expected_max_bits"`
		} `json:"bbox_cases"`
	}
	raw, err := os.ReadFile("testdata/area_query_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if vectors.Profile != "instruction-derived-proposed-vectors-not-native-captures" || len(vectors.XY) != 30 || len(vectors.Z) != 11 || len(vectors.BBox) != 6 {
		t.Fatal("instruction vector scope changed")
	}
	for _, test := range vectors.XY {
		t.Run("XY/"+test.Label, func(t *testing.T) {
			points := make([]Vec3, len(test.Polygon))
			for i, p := range test.Polygon {
				points[i] = Vec3{p[0], p[1], 0}
			}
			block := areaQueryFixture(t, points, 0, 0, 0)
			index, _ := block.recordIndex(AreaNavigationModifiers, 0)
			var bbox *Bounds
			if test.BBox != nil {
				if len(test.BBox) != 4 {
					t.Fatal("invalid explicit vector bbox")
				}
				bbox = &Bounds{Vec3{test.BBox[0], test.BBox[1], 0}, Vec3{test.BBox[2], test.BBox[3], 0}}
			}
			point := Vec3{test.Point[0], test.Point[1], 0}
			got, err := block.areaQueryXYIEEE(index, point, bbox)
			if err != nil || got != test.Expected {
				t.Fatalf("explicit kernel: %v %v, want %v", got, err, test.Expected)
			}
			// Three bbox-only vectors deliberately supply a bbox unrelated to the
			// polygon. The public modifier API always derives its own native bbox.
			if !strings.HasPrefix(test.Label, "bbox/") {
				got, err = block.ContainsArchivedModifierIEEE(0, point)
				if err != nil || got != test.Expected {
					t.Fatalf("public modifier: %v %v, want %v", got, err, test.Expected)
				}
			}
		})
	}
	square := []Vec3{{0, 0, 0}, {4, 0, 0}, {4, 4, 0}, {0, 4, 0}}
	for _, test := range vectors.Z {
		t.Run("Z/"+test.Label, func(t *testing.T) {
			block := areaQueryFixture(t, square, test.Height, test.MinZ, test.MaxZ)
			got, err := block.ContainsArchivedModifierIEEE(0, Vec3{2, 2, test.Z})
			if err != nil || got != test.Expected {
				t.Fatalf("%v %v, want %v", got, err, test.Expected)
			}
		})
	}
	for _, test := range vectors.BBox {
		t.Run("BBox/"+test.Label, func(t *testing.T) {
			points := make([]Vec3, len(test.Points))
			for i, p := range test.Points {
				points[i] = Vec3{p[0], p[1], p[2]}
			}
			block := areaQueryFixture(t, points, 0, 0, 0)
			index, _ := block.recordIndex(AreaNavigationModifiers, 0)
			bbox, err := block.areaQueryBoundsIEEE(index)
			if err != nil {
				t.Fatal(err)
			}
			for axis, values := range [][2]float32{{bbox.Min.X, bbox.Max.X}, {bbox.Min.Y, bbox.Max.Y}, {bbox.Min.Z, bbox.Max.Z}} {
				if fmt.Sprintf("%08x", math.Float32bits(values[0])) != test.MinBits[axis] || fmt.Sprintf("%08x", math.Float32bits(values[1])) != test.MaxBits[axis] {
					t.Fatalf("axis %d lost native seed/tie bits", axis)
				}
			}
		})
	}
}

func TestArchivedModifierIEEERejectsInvalidInputsAndArithmetic(t *testing.T) {
	block := areaQueryFixture(t, []Vec3{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}}, 0, 0, 0)
	for _, row := range []int{-1, 1, int(^uint(0) >> 1)} {
		if got, err := block.ContainsArchivedModifierIEEE(row, Vec3{1, 1, 0}); got || !errors.Is(err, ErrAreaBlock) {
			t.Fatal("invalid modifier row", row, got, err)
		}
	}
	var nilBlock *AreaBlock
	for _, b := range []*AreaBlock{nilBlock, {}} {
		if got, err := b.ContainsArchivedModifierIEEE(0, Vec3{}); got || !errors.Is(err, ErrAreaBlock) {
			t.Fatal("uninitialized block", got, err)
		}
	}
	for _, bits := range []uint32{0x7fc00001, 0x7f800000, 0xff800000} {
		for axis := 0; axis < 3; axis++ {
			p := Vec3{1, 1, 0}
			switch axis {
			case 0:
				p.X = math.Float32frombits(bits)
			case 1:
				p.Y = math.Float32frombits(bits)
			case 2:
				p.Z = math.Float32frombits(bits)
			}
			if got, err := block.ContainsArchivedModifierIEEE(0, p); got || !errors.Is(err, ErrAreaQueryNonfinite) {
				t.Fatal("nonfinite query accepted", axis, bits, got, err)
			}
		}
	}
	for _, test := range []struct {
		name   string
		points []Vec3
		query  Vec3
	}{
		{"subtraction", []Vec3{{3e38, 0, 0}, {-3e38, 4, 0}, {3e38, 4, 0}}, Vec3{0, 2, 0}},
		{"multiplication", []Vec3{{3e20, 0, 0}, {0, 3e20, 0}, {0, 0, 0}}, Vec3{1e20, 1e20, 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			b := areaQueryFixture(t, test.points, 0, 0, 0)
			if got, err := b.ContainsArchivedModifierIEEE(0, test.query); got || !errors.Is(err, ErrAreaQueryArithmetic) {
				t.Fatal("invented boolean after overflow", got, err)
			}
		})
	}
}

func TestArchivedModifierIEEEPreservesSubnormalProfile(t *testing.T) {
	small := math.Float32frombits(1)
	block := areaQueryFixture(t, []Vec3{{0, 0, 0}, {2 * small, 0, 0}, {0, 4, 0}}, 0, 0, 0)
	for _, test := range []struct {
		y    float32
		want bool
	}{{1, true}, {2, false}} {
		got, err := block.ContainsArchivedModifierIEEE(0, Vec3{small, test.y, 0})
		if err != nil || got != test.want {
			t.Fatalf("declared IEEE subnormals: y=%v got=%v %v", test.y, got, err)
		}
	}
}

func TestArchivedModifierIEEEDoesNotAllocateOrMutateSharedBlock(t *testing.T) {
	block := areaQueryFixture(t, []Vec3{{0, 0, 0}, {4, 0, 0}, {4, 4, 0}, {0, 4, 0}}, 0, 0, 0)
	before := bytes.Clone(block.data)
	allocs := testing.AllocsPerRun(1000, func() {
		got, err := block.ContainsArchivedModifierIEEE(0, Vec3{2, 2, 0})
		if err != nil || !got {
			panic("query changed")
		}
	})
	if allocs != 0 {
		t.Fatalf("query allocated %v objects", allocs)
	}
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				got, err := block.ContainsArchivedModifierIEEE(0, Vec3{2, 2, float32(i)})
				if err != nil || !got {
					t.Error("shared block changed", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if !bytes.Equal(before, block.data) || block.SHA256() != areaTestSHA(before) {
		t.Fatal("query mutated input or provenance")
	}
}

func FuzzArchivedModifierIEEE(f *testing.F) {
	f.Add(areaQueryBytes([]Vec3{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}}, 0, 0, 0), float32(1), float32(1), float32(0))
	f.Add(areaQueryBytes(nil, 1, 0, 1), float32(0), float32(0), float32(0))
	f.Add([]byte{}, float32(0), float32(0), float32(0))
	f.Fuzz(func(t *testing.T, raw []byte, x, y, z float32) {
		if len(raw) > 64*1024 {
			return
		}
		block, err := parseAreaBlock(raw, false)
		if err != nil {
			return
		}
		count, _ := block.SectionCount(AreaNavigationModifiers)
		if count == 0 || block.TotalPoints() > 512 {
			return
		}
		before := sha256.Sum256(raw)
		point := Vec3{x, y, z}
		got, err := block.ContainsArchivedModifierIEEE(0, point)
		again, repeatedErr := block.ContainsArchivedModifierIEEE(0, point)
		if got != again || err != repeatedErr || (err != nil && got) {
			t.Fatal("inconsistent or partial query result")
		}
		if !finiteVector(point) && !errors.Is(err, ErrAreaQueryNonfinite) {
			t.Fatal("nonfinite input escaped query gate")
		}
		if sha256.Sum256(raw) != before {
			t.Fatal("query mutated owned bytes")
		}
	})
}

var areaQueryBenchInside bool

// Synthetic single-modifier throughput only; not Zone memory or retail parity.
func BenchmarkArchivedModifierIEEE(b *testing.B) {
	block := areaQueryFixture(b, []Vec3{{0, 0, 0}, {4, 0, 0}, {4, 4, 0}, {2, 2, 0}, {0, 4, 0}}, 0, 0, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inside, err := block.ContainsArchivedModifierIEEE(0, Vec3{.5, 3, 0})
		if err != nil || !inside {
			b.Fatal(inside, err)
		}
		areaQueryBenchInside = inside
	}
}
