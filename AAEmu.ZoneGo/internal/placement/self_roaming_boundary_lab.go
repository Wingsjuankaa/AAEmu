package placement

import (
	"errors"
	"strconv"
)

var ErrSelfRoamingBoundaryLab = errors.New("unqualified original self-referenced roaming boundary")

// MaxSelfRoamingBoundaryVerticesLab bounds preparation work, not retail data.
const MaxSelfRoamingBoundaryVerticesLab = 256

// SelfRoamingBoundaryLab borrows the original scene's ordered boundary. It owns
// no vertex, triangle, navigation, actor or query buffers. The scene is immutable.
// This portable data binding is NOT a claim that the retail engine registered
// the shape, used its unindexed query branch or admitted a World actor.
type SelfRoamingBoundaryLab struct {
	scene *Scene
	row   Placement
}

func (b *SelfRoamingBoundaryLab) SpawnerID() uint32 { return b.row.ID }
func (b *SelfRoamingBoundaryLab) Name() string      { return b.row.RoamingArea }
func (b *SelfRoamingBoundaryLab) VertexCount() int  { return int(b.row.PointCount) }
func (b *SelfRoamingBoundaryLab) Vertex(i int) (Vec3, bool) {
	if b == nil || i < 0 || i >= int(b.row.PointCount) {
		return Vec3{}, false
	}
	p, ok := b.scene.Point(int(b.row.PointStart) + i)
	return p.Position, ok
}

type boundaryEdgeLab struct{ a, b uint16 }
type boundaryEdgeUseLab struct{ count, direction int }

func orderedBoundaryEdgeLab(a, b uint16) (boundaryEdgeLab, int) {
	if a < b {
		return boundaryEdgeLab{a, b}, 1
	}
	return boundaryEdgeLab{b, a}, -1
}

func boundaryOrientationLab(a, b, c Vec3) float64 {
	// A preparation-only consistency check on exact f32 source values. This is
	// not native containment arithmetic and grants no movement clearance.
	return (float64(b.X)-float64(a.X))*(float64(c.Y)-float64(a.Y)) -
		(float64(b.Y)-float64(a.Y))*(float64(c.X)-float64(a.X))
}

func boundarySegmentsMeetLab(a, b, c, d Vec3) bool {
	on := func(a, b, p Vec3) bool {
		return p.X >= min(a.X, b.X) && p.X <= max(a.X, b.X) && p.Y >= min(a.Y, b.Y) && p.Y <= max(a.Y, b.Y)
	}
	x, y, z, w := boundaryOrientationLab(a, b, c), boundaryOrientationLab(a, b, d), boundaryOrientationLab(c, d, a), boundaryOrientationLab(c, d, b)
	if x == 0 && on(a, b, c) || y == 0 && on(a, b, d) || z == 0 && on(c, d, a) || w == 0 && on(c, d, b) {
		return true
	}
	return (x < 0) != (y < 0) && (z < 0) != (w < 0)
}

// NewSelfRoamingBoundaryLab requires an explicit numeric self-reference and
// proves that the source birth triangulation has exactly the same boundary:
// unique vertices, simple planar edges, consistently oriented nondegenerate
// triangles, every boundary edge once and every interior edge twice/opposite.
// Unknown names, paths and combat-area semantics are never discarded. It does
// not manufacture a polygon from triangle vertices or infer a missing reference.
func NewSelfRoamingBoundaryLab(s *Scene, id uint32) (*SelfRoamingBoundaryLab, error) {
	if s == nil {
		return nil, ErrSelfRoamingBoundaryLab
	}
	p, ok := s.Find(id)
	if !ok || !p.Area || !p.HasRoamingArea || p.RoamingArea != strconv.FormatUint(uint64(id), 10) ||
		p.PathCount != 0 || p.PointCount < 3 || p.PointCount > MaxSelfRoamingBoundaryVerticesLab || p.TriangleCount != p.PointCount-2 {
		return nil, ErrSelfRoamingBoundaryLab
	}
	row, _ := s.FindRow(id)
	if _, exists := s.CombatArea(row); exists {
		return nil, ErrSelfRoamingBoundaryLab
	}
	boundary := &SelfRoamingBoundaryLab{s, p}
	vertices := make(map[Vec3]uint16, int(p.PointCount))
	var signedArea float64
	for i := 0; i < boundary.VertexCount(); i++ {
		v, ok := boundary.Vertex(i)
		if !ok {
			return nil, ErrSelfRoamingBoundaryLab
		}
		if _, exists := vertices[v]; exists {
			return nil, ErrSelfRoamingBoundaryLab
		}
		vertices[v] = uint16(i)
		next, _ := boundary.Vertex((i + 1) % boundary.VertexCount())
		signedArea += float64(v.X)*float64(next.Y) - float64(next.X)*float64(v.Y)
	}
	if signedArea == 0 {
		return nil, ErrSelfRoamingBoundaryLab
	}
	expected := make(map[boundaryEdgeLab]int, int(p.PointCount))
	for i := 0; i < boundary.VertexCount(); i++ {
		e, dir := orderedBoundaryEdgeLab(uint16(i), uint16((i+1)%boundary.VertexCount()))
		expected[e] = dir
	}
	edges := make(map[boundaryEdgeLab]boundaryEdgeUseLab, 3*int(p.TriangleCount))
	for i := uint32(0); i < p.TriangleCount; i++ {
		t, ok := s.Triangle(int(p.TriangleStart + i))
		if !ok || !(t.Rate > 0) {
			return nil, ErrSelfRoamingBoundaryLab
		}
		ids := [3]uint16{}
		for j, v := range [3]Vec3{t.A, t.B, t.C} {
			index, found := vertices[v]
			if !found {
				return nil, ErrSelfRoamingBoundaryLab
			}
			ids[j] = index
		}
		area := boundaryOrientationLab(t.A, t.B, t.C)
		if area == 0 {
			return nil, ErrSelfRoamingBoundaryLab
		}
		if (area < 0) != (signedArea < 0) {
			ids[1], ids[2] = ids[2], ids[1]
		}
		for j := 0; j < 3; j++ {
			e, dir := orderedBoundaryEdgeLab(ids[j], ids[(j+1)%3])
			use := edges[e]
			use.count++
			use.direction += dir
			edges[e] = use
		}
	}
	for e, dir := range expected {
		if edges[e] != (boundaryEdgeUseLab{1, dir}) {
			return nil, ErrSelfRoamingBoundaryLab
		}
	}
	all := make([]boundaryEdgeLab, 0, len(edges))
	for e, use := range edges {
		if _, outer := expected[e]; !outer && use != (boundaryEdgeUseLab{2, 0}) {
			return nil, ErrSelfRoamingBoundaryLab
		}
		all = append(all, e)
	}
	for i, a := range all {
		av, _ := boundary.Vertex(int(a.a))
		bv, _ := boundary.Vertex(int(a.b))
		for _, b := range all[i+1:] {
			if a.a == b.a || a.a == b.b || a.b == b.a || a.b == b.b {
				shared, left, right := a.a, a.b, b.b
				if a.a == b.b {
					right = b.a
				}
				if a.b == b.a {
					shared, left, right = a.b, a.a, b.b
				}
				if a.b == b.b {
					shared, left, right = a.b, a.a, b.a
				}
				center, _ := boundary.Vertex(int(shared))
				lv, _ := boundary.Vertex(int(left))
				rv, _ := boundary.Vertex(int(right))
				dot := (float64(lv.X)-float64(center.X))*(float64(rv.X)-float64(center.X)) +
					(float64(lv.Y)-float64(center.Y))*(float64(rv.Y)-float64(center.Y))
				if boundaryOrientationLab(center, lv, rv) == 0 && dot > 0 {
					return nil, ErrSelfRoamingBoundaryLab
				}
				continue
			}
			cv, _ := boundary.Vertex(int(b.a))
			dv, _ := boundary.Vertex(int(b.b))
			if boundarySegmentsMeetLab(av, bv, cv, dv) {
				return nil, ErrSelfRoamingBoundaryLab
			}
		}
	}
	return boundary, nil
}
