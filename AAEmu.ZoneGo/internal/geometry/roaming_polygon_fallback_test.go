package geometry

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestArchivedRoamingFallbackInstructionVectors(t *testing.T) {
	// Reuse the established ordered-ray vectors, not a second invented oracle.
	var vectors struct {
		XY []struct {
			Label    string       `json:"label"`
			Polygon  [][2]float32 `json:"polygon"`
			BBox     []float32    `json:"bbox_explicit"`
			Point    [2]float32   `json:"point_xy"`
			Expected bool         `json:"expected"`
		} `json:"xy_cases"`
	}
	raw, err := os.ReadFile("testdata/area_query_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.XY) != 30 {
		t.Fatal("instruction vector scope changed")
	}
	for _, v := range vectors.XY {
		t.Run(v.Label, func(t *testing.T) {
			points := make([]Vec3, len(v.Polygon))
			for i, p := range v.Polygon {
				points[i] = Vec3{p[0], p[1], float32(i * 100)}
			}
			var bounds *Bounds
			if v.BBox != nil {
				bounds = &Bounds{Min: Vec3{X: v.BBox[0], Y: v.BBox[1]}, Max: Vec3{X: v.BBox[2], Y: v.BBox[3]}}
			}
			got, err := ContainsArchivedRoamingPolygonFallbackIEEE(points, Vec3{v.Point[0], v.Point[1], -10000}, bounds)
			invalid := len(points) < 3 || bounds != nil && bounds.Min.X > bounds.Max.X
			if invalid {
				if got || !errors.Is(err, ErrRoamingPolygonFallback) {
					t.Fatalf("unsupported profile admitted: %v %v", got, err)
				}
				return
			}
			if err != nil || got != v.Expected {
				t.Fatalf("got %v %v, want %v", got, err, v.Expected)
			}
		})
	}
}

func TestArchivedRoamingFallbackRejectsUnknownWithoutMutation(t *testing.T) {
	points := []Vec3{{0, 0, 0}, {4, 0, 2}, {4, 4, 4}, {0, 4, 6}}
	before := append([]Vec3(nil), points...)
	for _, bad := range []Vec3{{X: float32(math.NaN())}, {Y: float32(math.Inf(1))}, {Z: float32(math.Inf(-1))}} {
		if ok, err := ContainsArchivedRoamingPolygonFallbackIEEE(points, bad, nil); ok || err == nil {
			t.Fatal("nonfinite query admitted")
		}
	}
	if !reflect.DeepEqual(points, before) {
		t.Fatal("borrowed source mutated")
	}
	points[3].X = float32(math.Inf(1))
	outside := &Bounds{Min: Vec3{X: 10, Y: 10}, Max: Vec3{X: 20, Y: 20}}
	if ok, err := ContainsArchivedRoamingPolygonFallbackIEEE(points, Vec3{}, outside); ok || !errors.Is(err, ErrAreaQueryNonfinite) {
		t.Fatal("invalid source hidden by bbox rejection")
	}
	large := float32(math.MaxFloat32)
	points = []Vec3{{-large, -1, 0}, {large, 1, 0}, {large, -1, 0}}
	if ok, err := ContainsArchivedRoamingPolygonFallbackIEEE(points, Vec3{}, nil); ok || !errors.Is(err, ErrAreaQueryArithmetic) {
		t.Fatalf("overflow treated as known containment: %v %v", ok, err)
	}
	if ok, err := ContainsArchivedRoamingPolygonFallbackIEEE(make([]Vec3, MaxAreaRecordPoints+1), Vec3{}, nil); ok || !errors.Is(err, ErrRoamingPolygonFallback) {
		t.Fatal("unbounded polygon admitted")
	}
}

func TestArchivedRoamingFallbackBorrowsWithoutAllocations(t *testing.T) {
	points := []Vec3{{0, 0, 0}, {4, 0, 2}, {4, 4, 4}, {0, 4, 6}}
	bounds := &Bounds{Min: Vec3{}, Max: Vec3{X: 4, Y: 4}}
	var got bool
	var err error
	allocs := testing.AllocsPerRun(1000, func() { got, err = ContainsArchivedRoamingPolygonFallbackIEEE(points, Vec3{2, 2, -100}, bounds) })
	if !got || err != nil || allocs != 0 {
		t.Fatalf("got %v %v, allocations %v", got, err, allocs)
	}
}
