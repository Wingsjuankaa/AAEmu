package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestExcludedCenterKeepsOverlappingSourceEdgesAsBarriers(t *testing.T) {
	// Both source faces lie on the same side of0/2. Only the first has an
	// invalid representative. This is not permission to repair or route it.
	b, v := meshBytes([]Vec2{{0, 0}, {10, 0}, {10, 10}, {5, 1}}, [][3]int32{{0, 1, 2}, {0, 2, 3}})
	g, err := parseNetMission(b)
	if err != nil {
		t.Fatal(err)
	}
	verts, err := parseVertices(v)
	if err != nil {
		t.Fatal(err)
	}
	if m, report, e := NewTriangleProfile(g, verts); m != nil || e != ErrGeometry || !strings.Contains(report.Rejection, "same-side") {
		t.Fatal("overlapping usable faces admitted", report, e)
	}
	binary.LittleEndian.PutUint32(b[32+28:], math.Float32bits(-5))
	binary.LittleEndian.PutUint32(b[32+32:], math.Float32bits(-5))
	g, err = parseNetMission(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := NewNavMesh(g, verts); e != ErrGeometry {
		t.Fatal("strict profile changed", e)
	}
	m, report, err := NewTriangleProfile(g, verts)
	if err != nil || report.TriangleNodes != 1 || report.ExcludedInvalidCenters != 1 || report.DirectedLinks != 0 || report.ExcludedLinks != 2 || !m.triangleExcluded(0) || m.triangleExcluded(1) {
		t.Fatal("excluded face became traversable", report, err)
	}
	for _, edge := range [][2]uint32{{0, 1}, {1, 2}, {0, 2}} {
		found := false
		for _, boundary := range m.boundary {
			if boundary == edge {
				found = true
			}
		}
		if !found {
			t.Fatal("original excluded face edge removed", edge)
		}
	}
	if _, e := m.Route(Vec2{3, 2}, Vec2{4, 3}, RoutePolicy{.1, 2}); e != nil {
		t.Fatal("independently valid remaining face blocked", e)
	}
	if _, e := m.Route(Vec2{8, 2}, Vec2{4, 3}, RoutePolicy{.1, 2}); e != ErrNoRoute {
		t.Fatal("entered excluded-only source area", e)
	}
	if _, e := m.Route(Vec2{3, 2}, Vec2{3, 4}, RoutePolicy{.1, 2}); e != ErrNoRoute {
		t.Fatal("crossed retained shared-edge barrier", e)
	}
}

// Fixtures describe geometry independently of the query implementation.
func meshBytes(points []Vec2, faces [][3]int32) ([]byte, []byte) {
	v := make([]byte, 8+32*len(points))
	binary.LittleEndian.PutUint32(v, 2)
	binary.LittleEndian.PutUint32(v[4:], uint32(len(points)))
	for i, p := range points {
		binary.LittleEndian.PutUint32(v[8+32*i:], math.Float32bits(p.X))
		binary.LittleEndian.PutUint32(v[12+32*i:], math.Float32bits(p.Y))
	}
	var links [][4]uint32
	for i, a := range faces {
		for j, b := range faces {
			if i == j {
				continue
			}
			var shared []uint32
			for k, x := range a {
				for _, y := range b {
					if x == y {
						shared = append(shared, uint32(k))
					}
				}
			}
			if len(shared) == 2 {
				links = append(links, [4]uint32{uint32(i + 1), uint32(j + 1), shared[0], shared[1]})
			}
		}
	}
	b := make([]byte, 36+60*len(faces)+44*len(links))
	put := func(o int, x uint32) { binary.LittleEndian.PutUint32(b[o:], x) }
	put(0, 55)
	put(28, uint32(len(faces)))
	for i, face := range faces {
		o := 32 + 60*i
		put(o, uint32(i+1))
		var p Vec2
		for k, id := range face {
			put(o+44+4*k, uint32(id))
			p.X += points[id].X / 3
			p.Y += points[id].Y / 3
		}
		put(o+28, math.Float32bits(p.X))
		put(o+32, math.Float32bits(p.Y))
		b[o+56] = 2
	}
	o := 32 + 60*len(faces)
	put(o, uint32(len(links)))
	for i, l := range links {
		at := o + 4 + 44*i
		put(at, l[0])
		put(at+4, l[1])
		put(at+20, math.Float32bits(10))
		b[at+40] = byte(l[2])
		b[at+41] = byte(l[3])
	}
	return b, v
}
func squareBytes() ([]byte, []byte) {
	return meshBytes([]Vec2{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, [][3]int32{{0, 1, 2}, {0, 2, 3}})
}
func fixtureMesh(t *testing.T, b, v []byte) *NavMesh {
	t.Helper()
	g, e := parseNetMission(b)
	if e != nil {
		t.Fatal(e)
	}
	verts, e := parseVertices(v)
	if e != nil {
		t.Fatal(e)
	}
	m, e := NewNavMesh(g, verts)
	if e != nil {
		t.Fatal(e)
	}
	return m
}

func TestRouteDirectedClearanceAndQueryBounds(t *testing.T) {
	b, v := squareBytes()
	m := fixtureMesh(t, b, v)
	start, end := Vec2{8, 2}, Vec2{2, 8}
	policy := RoutePolicy{.5, 2}
	r, e := m.Route(start, end, policy)
	if e != nil || len(r.NodeIDs) != 2 || len(r.LinkRows) != 1 || r.Points[0] != start || r.Points[len(r.Points)-1] != end {
		t.Fatalf("route %+v %v", r, e)
	}
	if math.Abs(r.Distance-math.Sqrt(72)) > 1e-5 {
		t.Fatalf("distance %v", r.Distance)
	}
	if _, e = m.Route(start, end, RoutePolicy{.5, 1}); !errors.Is(e, ErrSearchLimit) {
		t.Fatal("ignored search budget", e)
	}
	// Only the forward direction is blocked; reverse geometry remains identical.
	binary.LittleEndian.PutUint32(b[32+120+4+20:], math.Float32bits(-1))
	m = fixtureMesh(t, b, v)
	if _, e = m.Route(start, end, policy); !errors.Is(e, ErrNoRoute) {
		t.Fatal("crossed blocked directed link", e)
	}
	if _, e = m.Route(end, start, policy); e != nil {
		t.Fatal("invented symmetric blocking", e)
	}
	for _, p := range []Vec2{{-.1, 2}, {.1, 2}, {5, 0}, {float32(math.NaN()), 2}} {
		if _, e = m.Route(p, end, policy); !errors.Is(e, ErrNoRoute) {
			t.Fatalf("invalid start %+v: %v", p, e)
		}
	}
	for _, p := range []RoutePolicy{{0, 2}, {-1, 2}, {float32(math.Inf(1)), 2}, {.5, 0}, {.5, 3}} {
		if _, e = m.Route(end, start, p); !errors.Is(e, ErrGeometry) {
			t.Fatalf("invalid policy %+v: %v", p, e)
		}
	}
	if _, e = m.Route(Vec2{7, 2}, start, policy); e != nil {
		t.Fatal("same triangle", e)
	}
	// A point can fit locally while the shared portal is too narrow for its disk.
	b, v = meshBytes([]Vec2{{-10, 0}, {0, -1}, {0, 1}, {10, 0}}, [][3]int32{{0, 1, 2}, {1, 3, 2}})
	m = fixtureMesh(t, b, v)
	if _, e = m.Route(Vec2{-4, 0}, Vec2{4, 0}, RoutePolicy{1.1, 2}); !errors.Is(e, ErrNoRoute) {
		t.Fatal("crossed narrow portal", e)
	}
}

func TestRouteGoesAroundHoleWithoutCrossingItsBoundary(t *testing.T) {
	b, v := meshBytes([]Vec2{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {4, 4}, {6, 4}, {6, 6}, {4, 6}}, [][3]int32{{0, 1, 5}, {0, 5, 4}, {1, 2, 6}, {1, 6, 5}, {2, 3, 7}, {2, 7, 6}, {3, 0, 4}, {3, 4, 7}})
	m := fixtureMesh(t, b, v)
	r, e := m.Route(Vec2{2, 5}, Vec2{8, 5}, RoutePolicy{.2, 8})
	if e != nil {
		t.Fatal(e)
	}
	if r.Distance <= 6 || len(r.Points) < 4 {
		t.Fatalf("did not detour: %+v", r)
	}
	for i := 1; i < len(r.Points); i++ {
		a, b := r.Points[i-1], r.Points[i]
		if !m.boundaryClear(a, b, .2) {
			t.Fatal("route crossed hole")
		}
		for k := 0; k <= 20; k++ {
			p := Vec2{a.X + (b.X-a.X)*float32(k)/20, a.Y + (b.Y-a.Y)*float32(k)/20}
			if _, ok := m.Locate(p); !ok {
				t.Fatalf("segment left triangles %+v", p)
			}
		}
	}
	if _, ok := m.Locate(Vec2{5, 5}); ok {
		t.Fatal("hole included in surface")
	}
}

func TestRejectUnsupportedTopology(t *testing.T) {
	for _, change := range []func([]byte){func(b []byte) { b[32+56] = 1 }, func(b []byte) { binary.LittleEndian.PutUint32(b[32+44:], 999) }, func(b []byte) { binary.LittleEndian.PutUint32(b[32+28:], math.Float32bits(20)) }, func(b []byte) { b[32+120+4+40] = 1 }, func(b []byte) { binary.LittleEndian.PutUint32(b[32+120+4+4:], 1) }} {
		b, v := squareBytes()
		change(b)
		g, e := parseNetMission(b)
		if e != nil {
			t.Fatal(e)
		}
		verts, _ := parseVertices(v)
		if _, e = NewNavMesh(g, verts); !errors.Is(e, ErrGeometry) {
			t.Fatal("accepted invalid topology", e)
		}
	}
	for _, faces := range [][][3]int32{{{0, 1, 2}, {0, 1, 2}}, {{0, 1, 2}, {0, 2, 3}, {0, 2, 1}}} {
		b, v := meshBytes([]Vec2{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, faces)
		g, _ := parseNetMission(b)
		verts, _ := parseVertices(v)
		if _, e := NewNavMesh(g, verts); e == nil {
			t.Fatal("accepted overlapping/nonmanifold faces")
		}
	}
	if _, e := NewNavMesh(nil, nil); e == nil {
		t.Fatal("nil inputs")
	}
}

func TestVerticesPreserveAllFieldsAndRejectMalformedInput(t *testing.T) {
	_, b := squareBytes()
	for i := 0; i < 7; i++ {
		binary.LittleEndian.PutUint32(b[8+4*i:], math.Float32bits(float32(i+1)))
	}
	copy(b[36:], []byte{255, 254, 253, 252})
	v, e := parseVertices(b)
	if e != nil {
		t.Fatal(e)
	}
	expected := sha256.Sum256(b)
	canonical, e := v.CanonicalSHA256()
	if e != nil || canonical != hex.EncodeToString(expected[:]) {
		t.Fatal("canonical vertex projection omitted or changed fields", e)
	}
	p, e := v.Vertex(0)
	if e != nil || p != (Vertex{Vec3{1, 2, 3}, Vec3{4, 5, 6}, 7, 255, 254, 253, 252}) {
		t.Fatalf("vertex %+v %v", p, e)
	}
	p.Pos.X = 999
	original, _ := v.Vertex(0)
	if original.Pos.X != 1 {
		t.Fatal("mutated source through value")
	}
	for i := 0; i < len(b); i++ {
		if _, e := parseVertices(b[:i]); e == nil {
			t.Fatalf("truncated %d", i)
		}
	}
	for _, row := range []int{-1, 4} {
		if _, e := v.Vertex(row); e == nil {
			t.Fatal("invalid row")
		}
	}
	for _, offset := range []int{0, 4, 8, 20, 32} {
		bad := append([]byte(nil), b...)
		binary.LittleEndian.PutUint32(bad[offset:], 0x7fc00000)
		if _, e := parseVertices(bad); e == nil {
			t.Fatalf("malformed offset %d", offset)
		}
	}
}

func FuzzNavigation(f *testing.F) {
	b, v := squareBytes()
	f.Add(b, v)
	b, v = mixedGraphBytes()
	f.Add(b, v)
	f.Add([]byte{}, []byte{})
	f.Fuzz(func(t *testing.T, b, v []byte) {
		if len(b) > 65536 || len(v) > 65536 {
			return
		}
		g, e := parseNetMission(b)
		if e != nil {
			return
		}
		verts, e := parseVertices(v)
		if e != nil {
			return
		}
		m, _, e := NewTriangleProfile(g, verts)
		if e != nil {
			return
		}
		if g.NodeCount() > 128 {
			return
		}
		query := m.NewQuery()
		for _, pair := range [][2]Vec2{{{8, 2}, {2, 8}}, {{2, 8}, {8, 2}}, {{8, 2}, {2, 8}}} {
			policy := RoutePolicy{.5, g.NodeCount()}
			want, e := m.Route(pair[0], pair[1], policy)
			actual, err := query.Route(pair[0], pair[1], policy)
			if e != err || !reflect.DeepEqual(want, actual) {
				t.Fatal("workspace reused stale state", e, err)
			}
		}
	})
}

func mixedGraphBytes() ([]byte, []byte) {
	b, v := squareBytes()
	out := make([]byte, len(b)+60+44)
	copy(out, b[:152])
	binary.LittleEndian.PutUint32(out[28:], 3)
	binary.LittleEndian.PutUint32(out[152:], 99)
	binary.LittleEndian.PutUint32(out[152+28:], math.Float32bits(20))
	binary.LittleEndian.PutUint32(out[152+32:], math.Float32bits(20))
	out[152+56] = 4
	copy(out[212:], b[152:])
	binary.LittleEndian.PutUint32(out[212:], 3)
	at := len(b) + 60
	binary.LittleEndian.PutUint32(out[at:], 1)
	binary.LittleEndian.PutUint32(out[at+4:], 99)
	out[at+40], out[at+41] = 255, 255
	return out, v
}
func TestMixedProfileReportsUnsupportedNodesAndLinks(t *testing.T) {
	b, v := mixedGraphBytes()
	g, e := parseNetMission(b)
	if e != nil {
		t.Fatal(e)
	}
	verts, _ := parseVertices(v)
	if _, e = NewNavMesh(g, verts); e == nil {
		t.Fatal("strict profile silently accepted mixed graph")
	}
	m, report, e := NewTriangleProfile(g, verts)
	if e != nil || report != (TriangleProfile{TriangleNodes: 2, ExcludedType4Nodes: 1, DirectedLinks: 2, ExcludedLinks: 1}) {
		t.Fatalf("coverage %+v %v", report, e)
	}
	if _, ok := m.Locate(Vec2{20, 20}); ok {
		t.Fatal("unsupported node invented a triangle")
	}
	if _, e = m.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2}); e != nil {
		t.Fatal(e)
	}
	b[152+56] = 5
	g, _ = parseNetMission(b)
	if _, _, e = NewTriangleProfile(g, verts); e == nil {
		t.Fatal("unknown type accepted")
	}
}

func TestIndependentRoutesShareImmutableMesh(t *testing.T) {
	b, v := squareBytes()
	m := fixtureMesh(t, b, v)
	var wg sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				r, err := m.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2})
				if err != nil || r.NodeIDs[0] != 1 || r.Points[0] != (Vec2{8, 2}) {
					t.Error("shared mesh changed", err)
					return
				}
				r.Points[0].X = 999
				r.NodeIDs[0] = 999
				r.LinkRows[0] = 999
			}
		}()
	}
	wg.Wait()
}

func TestPortalMidpointDoesNotOverflowFiniteCoordinates(t *testing.T) {
	b, v := meshBytes([]Vec2{{2e38, 0}, {3e38, 0}, {3e38, 10}, {2e38, 10}}, [][3]int32{{0, 1, 2}, {0, 2, 3}})
	m := fixtureMesh(t, b, v)
	link, _ := m.graph.Link(0)
	p := m.portal(0, link)
	if !finite(p.X) || !finite(p.Y) || p.X < 2e38 || p.X > 3e38 || p.Y != 5 {
		t.Fatalf("invalid midpoint %+v", p)
	}
}

func TestMixedProfileInvalidCenterIsBarrierAndSourceUnchanged(t *testing.T) {
	b, v := squareBytes()
	// Keep both original triangles valid; only the first representative lies
	// outside its own triangle. Do not move that point or invent new geometry.
	binary.LittleEndian.PutUint32(b[32+28:], math.Float32bits(20))
	g, err := parseNetMission(b)
	if err != nil {
		t.Fatal(err)
	}
	verts, err := parseVertices(v)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = NewNavMesh(g, verts); err != ErrGeometry {
		t.Fatal("strict profile changed", err)
	}
	m, report, err := NewTriangleProfile(g, verts)
	if err != nil || report.TriangleNodes != 1 || report.ExcludedInvalidCenters != 1 || report.DirectedLinks != 0 || report.ExcludedLinks != 2 {
		t.Fatal(report, err)
	}
	n, _ := g.Node(0)
	if n.Pos.X != 20 || !m.triangleExcluded(0) || m.triangleExcluded(1) {
		t.Fatal("raw representative changed or another face excluded")
	}
	if _, ok := m.Locate(Vec2{8, 2}); ok {
		t.Fatal("excluded face is traversable")
	}
	if _, ok := m.Locate(Vec2{2, 8}); !ok {
		t.Fatal("valid remaining face disappeared")
	}
	if _, err = m.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.2, 1}); err != ErrNoRoute {
		t.Fatal("crossed an excluded face", err)
	}
	if _, err = m.Route(Vec2{2, 8}, Vec2{3, 8}, RoutePolicy{.2, 1}); err != nil {
		t.Fatal("valid face cannot be traversed", err)
	}
	// An invalid edge/ref is not a center exclusion. Whole source must reject.
	binary.LittleEndian.PutUint32(b[32+44:], 999)
	g, _ = parseNetMission(b)
	if _, _, err = NewTriangleProfile(g, verts); err != ErrGeometry {
		t.Fatal("invalid vertices became a barrier profile", err)
	}
}

// A finite original block can contain exactly collapsed boundary faces. They
// have no XY coverage; accepting the remaining mesh must not invent a bridge.
func TestMixedProfileCollapsedXYIsBarrierAndSourceUnchanged(t *testing.T) {
	b, v := meshBytes([]Vec2{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {20, 0}}, [][3]int32{{0, 1, 2}, {0, 2, 3}, {0, 1, 4}})
	g, err := parseNetMission(b)
	if err != nil {
		t.Fatal(err)
	}
	verts, err := parseVertices(v)
	if err != nil {
		t.Fatal(err)
	}
	before, err := g.CanonicalSHA256()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = NewNavMesh(g, verts); err != ErrGeometry {
		t.Fatal("strict profile changed", err)
	}
	m, report, err := NewTriangleProfile(g, verts)
	if err != nil || report.TriangleNodes != 2 || report.ExcludedCollapsedXYTriangles != 1 || report.DirectedLinks != 2 || report.ExcludedLinks != 2 {
		t.Fatal(report, err)
	}
	if !m.triangleExcluded(2) || m.triangleExcluded(0) || m.triangleExcluded(1) {
		t.Fatal("wrong source face excluded")
	}
	if _, ok := m.Locate(Vec2{15, 0}); ok {
		t.Fatal("collapsed face invented coverage")
	}
	if _, err = m.Route(Vec2{5, 5}, Vec2{15, 0}, RoutePolicy{.2, 2}); err != ErrNoRoute {
		t.Fatal("collapsed face used as a bridge", err)
	}
	if _, err = m.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.2, 2}); err != nil {
		t.Fatal("remaining valid route lost", err)
	}
	boundary := false
	for _, edge := range m.boundary {
		boundary = boundary || edge == [2]uint32{0, 1}
	}
	if !boundary {
		t.Fatal("excluded neighbor erased the retained triangle boundary")
	}
	for _, arc := range m.arcs {
		if arc.target == 2 {
			t.Fatal("excluded row retained an incoming arc")
		}
	}
	after, err := g.CanonicalSHA256()
	if err != nil || after != before {
		t.Fatal("original source was repaired or mutated", err)
	}
}

func TestMixedProfileCollapsedSourceCannotInventCoverage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		points []Vec2
		face   [3]int32
	}{
		{"all_collapsed", []Vec2{{0, 0}, {1, 0}, {2, 0}}, [3]int32{0, 1, 2}},
		{"duplicate_reference", []Vec2{{0, 0}, {1, 0}}, [3]int32{0, 1, 1}},
		{"nearly_degenerate", []Vec2{{0, 0}, {1, 0}, {2, 1e-10}}, [3]int32{0, 1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, v := meshBytes(tc.points, [][3]int32{tc.face})
			g, err := parseNetMission(b)
			if err != nil {
				t.Fatal(err)
			}
			verts, err := parseVertices(v)
			if err != nil {
				t.Fatal(err)
			}
			if m, _, err := NewTriangleProfile(g, verts); m != nil || err != ErrGeometry {
				t.Fatal("unsupported coverage became traversable", m, err)
			}
		})
	}
}
