package geometry

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

var ErrNoRoute = errors.New("no supported route inside navigation coverage")
var ErrSearchLimit = errors.New("navigation query search budget exhausted")

type Vec2 struct{ X, Y float32 }
type meshEdge struct{ low, high, row uint32 }
type adjacency struct{ target, link uint32 }

// NavMesh validates the observed node/vertex triangle topology. It shares both
// immutable inputs and builds compact adjacency; it does not interpret unknown
// node/link flags or claim static-model/dynamic collision parity.
type NavMesh struct {
	graph             *NetMission
	vertices          *Vertices
	offsets           []uint32
	arcs              []adjacency
	boundary          [][2]uint32
	excludedTriangles []uint64 // Lazy immutable bitset, shared; raw graph stays unchanged.
}

func xy(v Vec3) Vec2 { return Vec2{v.X, v.Y} }
func cross(a, b, c Vec2) float64 {
	return (float64(b.X)-float64(a.X))*(float64(c.Y)-float64(a.Y)) - (float64(b.Y)-float64(a.Y))*(float64(c.X)-float64(a.X))
}
func inside(p, a, b, c Vec2) bool {
	x, y, z := cross(a, b, p), cross(b, c, p), cross(c, a, p)
	return !(min(x, y, z) < -1e-6 && max(x, y, z) > 1e-6)
}
func distance(a, b Vec2) float64 {
	return math.Hypot(float64(a.X)-float64(b.X), float64(a.Y)-float64(b.Y))
}
func (m *NavMesh) triangle(row int) [3]Vec2 {
	n, _ := m.graph.Node(row)
	var p [3]Vec2
	for i, id := range n.Obstacles {
		v, _ := m.vertices.Vertex(int(id))
		p[i] = xy(v.Pos)
	}
	return p
}
func NewNavMesh(g *NetMission, v *Vertices) (*NavMesh, error) {
	m, _, err := newNavMesh(g, v, false)
	return m, err
}

// TriangleProfile reports the exact coverage retained from a mixed graph.
// Type-4 nodes and every link touching them are unsupported barriers, not
// silently accepted traversal. Type2 nodes whose representative XY lies outside
// its valid triangle are also excluded, never repaired or used for traversal.
// Exactly collapsed XY faces with three distinct valid references and their
// links are excluded. Unknown types, invalid references, nearly degenerate or
// ambiguous topology still fail.
type TriangleProfile struct {
	TriangleNodes, ExcludedType4Nodes, DirectedLinks, ExcludedLinks, ExcludedInvalidCenters, ExcludedCollapsedXYTriangles int
	Rejection                                                                                                             string `json:",omitempty"` // Bounded source context on failure only; no topology is repaired.
}

func NewTriangleProfile(g *NetMission, v *Vertices) (*NavMesh, TriangleProfile, error) {
	return newNavMesh(g, v, true)
}
func newNavMesh(g *NetMission, v *Vertices, mixed bool) (*NavMesh, TriangleProfile, error) {
	var report TriangleProfile
	reject := func(reason string) (*NavMesh, TriangleProfile, error) {
		report.Rejection = reason
		return nil, report, ErrGeometry
	}
	if g == nil || v == nil || g.NodeCount() == 0 || g.NodeCount() > 262144 {
		return reject("missing or out-of-budget graph/vertices")
	}
	m := &NavMesh{graph: g, vertices: v, offsets: make([]uint32, g.NodeCount()+1)}
	edges := make([]meshEdge, 0, g.NodeCount()*3)
	for row := 0; row < g.NodeCount(); row++ {
		n, _ := g.Node(row)
		if mixed && n.Type == 4 {
			report.ExcludedType4Nodes++
			continue
		}
		if n.Type != 2 {
			return reject(fmt.Sprintf("unsupported node type%d at row%d id%d", n.Type, row, n.ID))
		} // Observed triangle topology profile, not a guessed enum name.
		for _, ref := range n.Obstacles {
			if ref < 0 || int(ref) >= v.Count() {
				return reject(fmt.Sprintf("invalid vertex reference%d at node row%d id%d", ref, row, n.ID))
			}
		}
		p := m.triangle(row)
		area := math.Abs(cross(p[0], p[1], p[2]))
		if area < 1e-8 {
			if !mixed || area != 0 || n.Obstacles[0] == n.Obstacles[1] || n.Obstacles[0] == n.Obstacles[2] || n.Obstacles[1] == n.Obstacles[2] {
				return reject(fmt.Sprintf("degenerate XY face at node row%d id%d refs%v area%g", row, n.ID, n.Obstacles, area))
			}
			// No source point is moved or filled. Adjacent retained triangles
			// keep their unpaired edge as a boundary; links to this row cannot
			// enter the traversable adjacency, nor can Locate select it.
			m.excludeTriangle(row)
			report.ExcludedCollapsedXYTriangles++
			continue
		}
		if !inside(xy(n.Pos), p[0], p[1], p[2]) {
			if !mixed {
				return reject(fmt.Sprintf("representative outside face at node row%d id%d", row, n.ID))
			}
			m.excludeTriangle(row)
			report.ExcludedInvalidCenters++
		} else {
			report.TriangleNodes++
		}
		for i := 0; i < 3; i++ {
			a, b := uint32(n.Obstacles[i]), uint32(n.Obstacles[(i+1)%3])
			edges = append(edges, meshEdge{min(a, b), max(a, b), uint32(row)})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		return a.low < b.low || a.low == b.low && (a.high < b.high || a.high == b.high && a.row < b.row)
	})
	for at := 0; at < len(edges); {
		end := at + 1
		for end < len(edges) && edges[end].low == edges[at].low && edges[end].high == edges[at].high {
			end++
		}
		if end-at > 2 {
			return reject(fmt.Sprintf("nonmanifold edge%d/%d with%d source faces", edges[at].low, edges[at].high, end-at))
		}
		if end-at == 2 && !m.triangleExcluded(int(edges[at].row)) && !m.triangleExcluded(int(edges[at+1].row)) {
			// Adjacent triangles must lie on opposite sides of their shared edge.
			// This also rejects duplicate traversable faces with different IDs.
			// A face already excluded for an invalid center cannot create an
			// adjacency: its original edges remain barriers below and every link
			// touching it stays excluded. Do not reject another retained face
			// merely because the excluded source footprint lies on the same side.
			a, _ := v.Vertex(int(edges[at].low))
			b, _ := v.Vertex(int(edges[at].high))
			var side [2]float64
			for i := 0; i < 2; i++ {
				n, _ := g.Node(int(edges[at+i].row))
				for _, ref := range n.Obstacles {
					if uint32(ref) != edges[at].low && uint32(ref) != edges[at].high {
						p, _ := v.Vertex(int(ref))
						side[i] = cross(xy(a.Pos), xy(b.Pos), xy(p.Pos))
					}
				}
			}
			if side[0]*side[1] >= 0 {
				return reject(fmt.Sprintf("shared edge%d/%d has same-side XY faces at rows%d/%d excluded%v/%v", edges[at].low, edges[at].high, edges[at].row, edges[at+1].row, m.triangleExcluded(int(edges[at].row)), m.triangleExcluded(int(edges[at+1].row))))
			}
		}
		// Excluded centers retain their original edges as barriers; topology
		// checks above still cover every valid source triangle.
		if end-at == 1 || end-at == 2 && (m.triangleExcluded(int(edges[at].row)) || m.triangleExcluded(int(edges[at+1].row))) {
			m.boundary = append(m.boundary, [2]uint32{edges[at].low, edges[at].high})
		}
		at = end
	}
	for row := 0; row < g.LinkCount(); row++ {
		link, _ := g.Link(row)
		src, _ := g.FindNode(int32(link.Source))
		dst, _ := g.FindNode(int32(link.Target))
		s, _ := g.Node(src)
		t, _ := g.Node(dst)
		if mixed && (s.Type == 4 || t.Type == 4 || m.triangleExcluded(src) || m.triangleExcluded(dst)) {
			report.ExcludedLinks++
			continue
		}
		if src == dst || link.StartIndex > 2 || link.EndIndex > 2 || link.StartIndex == link.EndIndex {
			return reject(fmt.Sprintf("unsupported portal indices at link row%d source%d target%d indices%d/%d", row, link.Source, link.Target, link.StartIndex, link.EndIndex))
		}
		a, b := s.Obstacles[link.StartIndex], s.Obstacles[link.EndIndex]
		shared := 0
		for _, sid := range s.Obstacles {
			for _, tid := range t.Obstacles {
				if sid == tid {
					shared++
				}
			}
		}
		foundA, foundB := false, false
		for _, tid := range t.Obstacles {
			foundA = foundA || tid == a
			foundB = foundB || tid == b
		}
		if shared != 2 || !foundA || !foundB {
			return reject(fmt.Sprintf("portal vertex mismatch at link row%d source%d target%d shared%d", row, link.Source, link.Target, shared))
		}
		m.offsets[src+1]++
		report.DirectedLinks++
	}
	for i := 1; i < len(m.offsets); i++ {
		m.offsets[i] += m.offsets[i-1]
	}
	next := append([]uint32(nil), m.offsets...)
	m.arcs = make([]adjacency, report.DirectedLinks)
	for row := 0; row < g.LinkCount(); row++ {
		link, _ := g.Link(row)
		src, _ := g.FindNode(int32(link.Source))
		dst, _ := g.FindNode(int32(link.Target))
		s, _ := g.Node(src)
		t, _ := g.Node(dst)
		if mixed && (s.Type == 4 || t.Type == 4 || m.triangleExcluded(src) || m.triangleExcluded(dst)) {
			continue
		}
		m.arcs[next[src]] = adjacency{uint32(dst), uint32(row)}
		next[src]++
	}
	if report.TriangleNodes == 0 {
		return reject("no supported triangle nodes")
	}
	return m, report, nil
}
func (m *NavMesh) IndexBytes() int {
	return len(m.offsets)*4 + len(m.arcs)*8 + len(m.boundary)*8 + len(m.excludedTriangles)*8
}
func (m *NavMesh) excludeTriangle(row int) {
	if m.excludedTriangles == nil {
		m.excludedTriangles = make([]uint64, (m.graph.NodeCount()+63)/64)
	}
	m.excludedTriangles[row/64] |= uint64(1) << uint(row%64)
}
func (m *NavMesh) triangleExcluded(row int) bool {
	return len(m.excludedTriangles) > 0 && m.excludedTriangles[row/64]&(uint64(1)<<uint(row%64)) != 0
}

func (m *NavMesh) Locate(p Vec2) (int, bool) {
	if !finite(p.X) || !finite(p.Y) {
		return 0, false
	}
	for row := 0; row < m.graph.NodeCount(); row++ {
		n, _ := m.graph.Node(row)
		if n.Type != 2 || m.triangleExcluded(row) {
			continue
		}
		t := m.triangle(row)
		if inside(p, t[0], t[1], t[2]) {
			return row, true
		}
	}
	return 0, false
}
func pointSegmentDistance(p, a, b Vec2) float64 {
	dx, dy := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y)
	if dx == 0 && dy == 0 {
		return distance(p, a)
	}
	t := max(0.0, min(1.0, ((float64(p.X)-float64(a.X))*dx+(float64(p.Y)-float64(a.Y))*dy)/(dx*dx+dy*dy)))
	return math.Hypot(float64(p.X)-float64(a.X)-t*dx, float64(p.Y)-float64(a.Y)-t*dy)
}
func segmentsIntersect(a, b, c, d Vec2) bool {
	x, y, z, w := cross(a, b, c), cross(a, b, d), cross(c, d, a), cross(c, d, b)
	if x*y < 0 && z*w < 0 {
		return true
	}
	return pointSegmentDistance(c, a, b) < 1e-7 || pointSegmentDistance(d, a, b) < 1e-7 || pointSegmentDistance(a, c, d) < 1e-7 || pointSegmentDistance(b, c, d) < 1e-7
}
func (m *NavMesh) boundaryClear(a, b Vec2, radius float32) bool {
	for _, edge := range m.boundary {
		va, _ := m.vertices.Vertex(int(edge[0]))
		vb, _ := m.vertices.Vertex(int(edge[1]))
		c, d := xy(va.Pos), xy(vb.Pos)
		if segmentsIntersect(a, b, c, d) || min(pointSegmentDistance(a, c, d), pointSegmentDistance(b, c, d), pointSegmentDistance(c, a, b), pointSegmentDistance(d, a, b)) < float64(radius)-1e-6 {
			return false
		}
	}
	return true
}

// RoutePolicy is a Go policy: positive archived clearance, geometric portal
// width and boundary margin. Unknown native flags, water, model collision and
// vertical clearance remain unverified; callers must not advertise full physics.
type RoutePolicy struct {
	Radius     float32
	MaxVisited int
}
type Route2D struct {
	Points   []Vec2
	NodeIDs  []int32
	LinkRows []int
	Visited  int
	Distance float64
}

func (m *NavMesh) portal(src int, link Link) Vec2 {
	n, _ := m.graph.Node(src)
	a, _ := m.vertices.Vertex(int(n.Obstacles[link.StartIndex]))
	b, _ := m.vertices.Vertex(int(n.Obstacles[link.EndIndex]))
	return Vec2{float32((float64(a.Pos.X) + float64(b.Pos.X)) / 2), float32((float64(a.Pos.Y) + float64(b.Pos.Y)) / 2)}
}
func (m *NavMesh) portalWidth(src int, link Link) float64 {
	n, _ := m.graph.Node(src)
	a, _ := m.vertices.Vertex(int(n.Obstacles[link.StartIndex]))
	b, _ := m.vertices.Vertex(int(n.Obstacles[link.EndIndex]))
	return distance(xy(a.Pos), xy(b.Pos))
}
func (m *NavMesh) Route(start, end Vec2, policy RoutePolicy) (Route2D, error) {
	return m.route(start, end, policy, nil)
}
func (m *NavMesh) route(start, end Vec2, policy RoutePolicy, q *RouteQuery) (Route2D, error) {
	if m == nil || m.graph == nil {
		return Route2D{}, ErrGeometry
	}
	if !finite(policy.Radius) || policy.Radius <= 0 || policy.MaxVisited < 1 || policy.MaxVisited > m.graph.NodeCount() {
		return Route2D{}, ErrGeometry
	}
	s, ok := m.Locate(start)
	if !ok {
		return Route2D{}, ErrNoRoute
	}
	goal, ok := m.Locate(end)
	if !ok {
		return Route2D{}, ErrNoRoute
	}
	if !m.boundaryClear(start, start, policy.Radius) || !m.boundaryClear(end, end, policy.Radius) {
		return Route2D{}, ErrNoRoute
	}
	if s == goal {
		if !m.boundaryClear(start, end, policy.Radius) {
			return Route2D{}, ErrNoRoute
		}
		node, _ := m.graph.Node(s)
		return Route2D{Points: []Vec2{start, end}, NodeIDs: []int32{node.ID}, Visited: 1, Distance: distance(start, end)}, nil
	}
	if q == nil {
		q = m.NewQuery()
	}
	q.reset()
	q.touch(uint32(s))
	q.cost[s] = 0
	q.offer(uint32(s))
	visited := 0
	for len(q.queue) > 0 {
		row := int(q.pop())
		if visited == policy.MaxVisited {
			return Route2D{}, ErrSearchLimit
		}
		q.position[row] = queryClosed
		visited++
		if row == goal {
			break
		}
		n, _ := m.graph.Node(row)
		from := xy(n.Pos)
		if row == s {
			from = start
		}
		for _, arc := range m.arcs[m.offsets[row]:m.offsets[row+1]] {
			if q.closed(arc.target) {
				continue
			}
			link, _ := m.graph.Link(int(arc.link))
			if link.MaxPassRadius < policy.Radius || m.portalWidth(row, link) < 2*float64(policy.Radius) {
				continue
			}
			portal := m.portal(row, link)
			target, _ := m.graph.Node(int(arc.target))
			to := xy(target.Pos)
			if int(arc.target) == goal {
				to = end
			}
			if !m.boundaryClear(from, portal, policy.Radius) || !m.boundaryClear(portal, to, policy.Radius) {
				continue
			}
			next := q.cost[row] + distance(from, portal) + distance(portal, to)
			q.touch(arc.target)
			if next < q.cost[arc.target] {
				q.cost[arc.target] = next
				q.via[arc.target] = arc.link
				q.offer(arc.target)
			}
		}
	}
	if !q.closed(uint32(goal)) {
		return Route2D{}, ErrNoRoute
	}
	parentRow := func(row int) (int, error) {
		if q.via[row] == notQueued {
			return 0, ErrGeometry
		}
		link, e := m.graph.Link(int(q.via[row]))
		if e != nil {
			return 0, e
		}
		parent, ok := m.graph.FindNode(int32(link.Source))
		if !ok {
			return 0, ErrGeometry
		}
		return parent, nil
	}
	count := 1
	for row := goal; row != s; {
		var err error
		row, err = parentRow(row)
		if err != nil {
			return Route2D{}, err
		}
		count++
		if count > m.graph.NodeCount() {
			return Route2D{}, ErrGeometry
		}
	}
	out := Route2D{Points: make([]Vec2, 2*count-1), NodeIDs: make([]int32, count), LinkRows: make([]int, count-1), Visited: visited}
	out.Points[0] = start
	out.Points[len(out.Points)-1] = end
	for i, row := count-1, goal; ; i-- {
		n, _ := m.graph.Node(row)
		out.NodeIDs[i] = n.ID
		if i == 0 {
			break
		}
		parent, err := parentRow(row)
		if err != nil {
			return Route2D{}, err
		}
		linkRow := int(q.via[row])
		link, _ := m.graph.Link(linkRow)
		out.LinkRows[i-1] = linkRow
		out.Points[2*i-1] = m.portal(parent, link)
		if i < count-1 {
			out.Points[2*i] = xy(n.Pos)
		}
		row = parent
	}
	for i := 1; i < len(out.Points); i++ {
		out.Distance += distance(out.Points[i-1], out.Points[i])
	}
	return out, nil
}
