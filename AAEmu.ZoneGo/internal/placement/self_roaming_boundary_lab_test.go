package placement

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func selfBoundaryFixtureLab(t testing.TB) *Scene {
	t.Helper()
	s, err := parse([]byte(strings.Replace(areaScene, "    points\n", "    roamingArea 19\n    points\n", 1)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSelfRoamingBoundaryLabBorrowsOriginalGeometry(t *testing.T) {
	s := selfBoundaryFixtureLab(t)
	before := s.CanonicalSHA256()
	b, err := NewSelfRoamingBoundaryLab(s, 19)
	if err != nil || b.scene != s || b.SpawnerID() != 19 || b.Name() != "19" || b.VertexCount() != 3 {
		t.Fatal(b, err)
	}
	v, ok := b.Vertex(1)
	if !ok || v != (Vec3{2, 0, 1}) {
		t.Fatal(v, ok)
	}
	v.X = 100
	again, _ := b.Vertex(1)
	if again.X != 2 || s.CanonicalSHA256() != before {
		t.Fatal("source mutated or copied view changed")
	}
	var copied Vec3
	if allocs := testing.AllocsPerRun(1000, func() { copied, _ = b.Vertex(1) }); allocs != 0 || copied.X != 2 {
		t.Fatalf("borrowed vertex view allocates/copies a buffer: %v", allocs)
	}
	for _, i := range []int{-1, 3, 1000} {
		if _, ok := b.Vertex(i); ok {
			t.Fatal("invented vertex")
		}
	}
	var nilBoundary *SelfRoamingBoundaryLab
	if _, ok := nilBoundary.Vertex(0); ok {
		t.Fatal("nil boundary")
	}
}

func TestSelfRoamingBoundaryLabRejectsUnprovenSourceRelations(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Scene)
	}{
		{"missing area reference", func(s *Scene) { s.placements[0].HasRoamingArea = false }},
		{"named area", func(s *Scene) { s.placements[0].RoamingArea = "other" }},
		{"numeric alias", func(s *Scene) { s.placements[0].RoamingArea = "019" }},
		{"point spawner", func(s *Scene) { s.placements[0].Area = false }},
		{"authored path", func(s *Scene) { s.placements[0].PathCount = 1 }},
		{"combat area", func(s *Scene) { s.combatAreas = []combatReference{{0, "combat"}} }},
		{"different triangle vertex", func(s *Scene) { s.triangles[0].C.X = .25 }},
		{"degenerate triangle", func(s *Scene) { s.triangles[0].C = s.triangles[0].A }},
		{"zero triangle rate", func(s *Scene) { s.triangles[0].Rate = 0 }},
		{"missing triangle", func(s *Scene) { s.placements[0].TriangleCount = 0 }},
		{"duplicate boundary vertex", func(s *Scene) { s.points[2] = s.points[0] }},
		{"preparation bound", func(s *Scene) { s.placements[0].PointCount = MaxSelfRoamingBoundaryVerticesLab + 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := selfBoundaryFixtureLab(t)
			test.change(s)
			before := *s
			before.placements = append([]Placement(nil), s.placements...)
			before.points = append([]Point(nil), s.points...)
			before.triangles = append([]Triangle(nil), s.triangles...)
			before.paths = append([]Path(nil), s.paths...)
			before.index = append([]reference(nil), s.index...)
			before.combatAreas = append([]combatReference(nil), s.combatAreas...)
			b, err := NewSelfRoamingBoundaryLab(s, 19)
			if b != nil || !errors.Is(err, ErrSelfRoamingBoundaryLab) || !reflect.DeepEqual(s, &before) {
				t.Fatal("unproven source admitted/mutated", b, err)
			}
		})
	}
	if b, e := NewSelfRoamingBoundaryLab(nil, 19); b != nil || e == nil {
		t.Fatal("nil scene")
	}
	if b, e := NewSelfRoamingBoundaryLab(selfBoundaryFixtureLab(t), 20); b != nil || e == nil {
		t.Fatal("missing source")
	}
}

func TestSelfRoamingBoundaryLabRejectsOverlapsAndAcceptsSourceWinding(t *testing.T) {
	makeSquare := func() *Scene {
		s := selfBoundaryFixtureLab(t)
		s.points = []Point{{Position: Vec3{0, 0, 1}}, {Position: Vec3{4, 0, 1}}, {Position: Vec3{4, 4, 1}}, {Position: Vec3{0, 4, 1}}}
		s.placements[0].PointCount = 4
		s.placements[0].TriangleCount = 2
		s.triangles = []Triangle{{s.points[0].Position, s.points[1].Position, s.points[2].Position, .5}, {s.points[0].Position, s.points[2].Position, s.points[3].Position, .5}}
		return s
	}
	s := makeSquare()
	s.triangles[1].B, s.triangles[1].C = s.triangles[1].C, s.triangles[1].B
	if _, err := NewSelfRoamingBoundaryLab(s, 19); err != nil {
		t.Fatal("original per-face winding must not change boundary", err)
	}
	s = makeSquare()
	s.triangles[1] = s.triangles[0]
	if _, err := NewSelfRoamingBoundaryLab(s, 19); err == nil {
		t.Fatal("duplicate face covered missing boundary")
	}
	if !boundarySegmentsMeetLab(Vec3{0, 0, 0}, Vec3{4, 4, 0}, Vec3{0, 4, 0}, Vec3{4, 0, 0}) || !boundarySegmentsMeetLab(Vec3{0, 0, 0}, Vec3{4, 0, 0}, Vec3{2, 0, 0}, Vec3{6, 0, 0}) || boundarySegmentsMeetLab(Vec3{0, 0, 0}, Vec3{1, 0, 0}, Vec3{2, 0, 0}, Vec3{3, 0, 0}) {
		t.Fatal("crossing/touch/collinear preparation gate")
	}
}

func TestSelfRoamingBoundaryLabOriginal179Topology(t *testing.T) {
	path := os.Getenv("ZONEGO_SELF_ROAMING_SOURCE")
	if path == "" {
		t.Skip("explicit original179 source required")
	}
	s, err := Load(path, "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf")
	if err != nil {
		t.Fatal(err)
	}
	if s.Count() != 329 || s.TriangleCount() != 571 || s.PathCount() != 23 {
		t.Fatal("original179 identity/counts changed")
	}
	before := s.CanonicalSHA256()
	accepted := map[uint32]int{}
	rejected := map[uint32]string{}
	for i := 0; i < s.Count(); i++ {
		p, _ := s.Placement(i)
		if !p.Area {
			continue
		}
		b, e := NewSelfRoamingBoundaryLab(s, p.ID)
		if e != nil {
			rejected[p.ID] = e.Error()
			continue
		}
		accepted[p.ID] = b.VertexCount()
		for j := 0; j < b.VertexCount(); j++ {
			v, _ := b.Vertex(j)
			original, _ := s.Point(int(p.PointStart) + j)
			if !reflect.DeepEqual(v, original.Position) {
				t.Fatal("source vertex changed")
			}
		}
	}
	if accepted[4905] != 28 || s.CanonicalSHA256() != before {
		t.Fatalf("original4905 boundary not proven: accepted %v rejected %v", accepted, rejected)
	}
	witness := struct {
		SourceSHA256, SceneCanonicalSHA256                string
		Accepted                                          map[uint32]int
		Rejected                                          map[uint32]string
		NativeRegistrationAccepted, RuntimeActorsAccepted bool
	}{"e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf", before, accepted, rejected, false, false}
	if out := os.Getenv("ZONEGO_SELF_ROAMING_RESULT"); out != "" {
		raw, e := json.MarshalIndent(witness, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, append(raw, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("original self-area boundaries %d accepted, %d rejected; no runtime actors", len(accepted), len(rejected))
}
