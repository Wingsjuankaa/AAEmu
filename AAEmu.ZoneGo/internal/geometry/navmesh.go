package geometry

import (
	"container/heap"
	"errors"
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
	graph    *NetMission
	vertices *Vertices
	offsets  []uint32
	arcs     []adjacency
	boundary [][2]uint32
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
// silently accepted traversal. Unknown types still fail construction.
type TriangleProfile struct{ TriangleNodes, ExcludedType4Nodes, DirectedLinks, ExcludedLinks int }

func NewTriangleProfile(g *NetMission, v *Vertices) (*NavMesh, TriangleProfile, error) {
	return newNavMesh(g, v, true)
}
func newNavMesh(g *NetMission, v *Vertices, mixed bool) (*NavMesh, TriangleProfile, error) {
	var report TriangleProfile
	if g == nil || v == nil || g.NodeCount() == 0 || g.NodeCount() > 262144 {
		return nil, report, ErrGeometry
	}
	m := &NavMesh{graph: g, vertices: v, offsets: make([]uint32, g.NodeCount()+1)}
	edges := make([]meshEdge, 0, g.NodeCount()*3)
	for row := 0; row < g.NodeCount(); row++ {
		n, _ := g.Node(row)
		if mixed && n.Type == 4 {
			report.ExcludedType4Nodes++
			continue
		}
		report.TriangleNodes++
		if n.Type != 2 {
			return nil, report, ErrGeometry
		} // Observed triangle topology profile, not a guessed enum name.
		for _, ref := range n.Obstacles {
			if ref < 0 || int(ref) >= v.Count() {
				return nil, report, ErrGeometry
			}
		}
		p := m.triangle(row)
		if math.Abs(cross(p[0], p[1], p[2])) < 1e-8 || !inside(xy(n.Pos), p[0], p[1], p[2]) {
			return nil, report, ErrGeometry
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
			return nil, report, ErrGeometry
		}
		if end-at == 2 {
			// Adjacent triangles must lie on opposite sides of their shared edge.
			// This also rejects duplicate faces with different node IDs.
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
				return nil, report, ErrGeometry
			}
		}
		if end-at == 1 {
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
		if mixed && (s.Type == 4 || t.Type == 4) {
			report.ExcludedLinks++
			continue
		}
		if src == dst || link.StartIndex > 2 || link.EndIndex > 2 || link.StartIndex == link.EndIndex {
			return nil, report, ErrGeometry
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
			return nil, report, ErrGeometry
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
		if mixed && (s.Type == 4 || t.Type == 4) {
			continue
		}
		m.arcs[next[src]] = adjacency{uint32(dst), uint32(row)}
		next[src]++
	}
	if report.TriangleNodes == 0 {
		return nil, report, ErrGeometry
	}
	return m, report, nil
}
func (m *NavMesh) IndexBytes() int { return len(m.offsets)*4 + len(m.arcs)*8 + len(m.boundary)*8 }
func (m *NavMesh) Locate(p Vec2) (int, bool) {
	if !finite(p.X) || !finite(p.Y) {
		return 0, false
	}
	for row := 0; row < m.graph.NodeCount(); row++ {
		n, _ := m.graph.Node(row)
		if n.Type != 2 {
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
type queueItem struct {
	row  int
	cost float64
}
type routeQueue []queueItem

func (q routeQueue) Len() int { return len(q) }
func (q routeQueue) Less(i, j int) bool {
	return q[i].cost < q[j].cost || q[i].cost == q[j].cost && q[i].row < q[j].row
}
func (q routeQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *routeQueue) Push(x any)   { *q = append(*q, x.(queueItem)) }
func (q *routeQueue) Pop() any     { a := *q; x := a[len(a)-1]; *q = a[:len(a)-1]; return x }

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
	cost := make([]float64, m.graph.NodeCount())
	parent := make([]int, m.graph.NodeCount())
	parentLink := make([]int, m.graph.NodeCount())
	closed := make([]bool, m.graph.NodeCount())
	for i := range cost {
		cost[i] = math.Inf(1)
		parent[i] = -1
		parentLink[i] = -1
	}
	cost[s] = 0
	q := &routeQueue{{s, 0}}
	heap.Init(q)
	visited := 0
	for q.Len() > 0 {
		current := heap.Pop(q).(queueItem)
		row := current.row
		if closed[row] || current.cost != cost[row] {
			continue
		}
		if visited == policy.MaxVisited {
			return Route2D{}, ErrSearchLimit
		}
		closed[row] = true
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
			if closed[arc.target] {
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
			next := cost[row] + distance(from, portal) + distance(portal, to)
			if next < cost[arc.target] {
				cost[arc.target] = next
				parent[arc.target] = row
				parentLink[arc.target] = int(arc.link)
				heap.Push(q, queueItem{int(arc.target), next})
			}
		}
	}
	if !closed[goal] {
		return Route2D{}, ErrNoRoute
	}
	rows := []int{goal}
	for row := goal; row != s; {
		row = parent[row]
		if row < 0 {
			return Route2D{}, ErrNoRoute
		}
		rows = append(rows, row)
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	out := Route2D{Points: []Vec2{start}, Visited: visited}
	for i, row := range rows {
		n, _ := m.graph.Node(row)
		out.NodeIDs = append(out.NodeIDs, n.ID)
		if i > 0 {
			linkRow := parentLink[row]
			link, _ := m.graph.Link(linkRow)
			out.LinkRows = append(out.LinkRows, linkRow)
			out.Points = append(out.Points, m.portal(rows[i-1], link))
		}
		if i > 0 && i < len(rows)-1 {
			out.Points = append(out.Points, xy(n.Pos))
		}
	}
	out.Points = append(out.Points, end)
	for i := 1; i < len(out.Points); i++ {
		out.Distance += distance(out.Points[i-1], out.Points[i])
	}
	return out, nil
}
