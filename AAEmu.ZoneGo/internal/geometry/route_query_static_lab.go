package geometry

import "math"

// Static search labels each directed entrance portal rather than one triangle
// center. Two entrances to the same triangle can have different usable exits
// around a configured enclosure; closing a triangle at its cheapest center
// loses those routes. Original triangle/portal coordinates remain unchanged.
// This is bounded Go policy, not reconstruction of native pathfinding.
func (m *NavMesh) routeViaPortalsLab(start, end Vec2, policy RoutePolicy, q *RouteQuery, admit func(Vec2, Vec2) bool) (Route2D, error) {
	if m == nil || m.graph == nil || q == nil || admit == nil || !finite(policy.Radius) || policy.Radius <= 0 || policy.MaxVisited < 1 || policy.MaxVisited > m.graph.NodeCount() {
		return Route2D{}, ErrGeometry
	}
	first, ok := m.Locate(start)
	if !ok {
		return Route2D{}, ErrNoRoute
	}
	goal, ok := m.Locate(end)
	if !ok {
		return Route2D{}, ErrNoRoute
	}
	clear := func(a, b Vec2) bool { return m.boundaryClear(a, b, policy.Radius) && admit(a, b) }
	if !clear(start, start) || !clear(end, end) {
		return Route2D{}, ErrNoRoute
	}
	if first == goal && clear(start, end) {
		n, _ := m.graph.Node(first)
		return Route2D{Points: []Vec2{start, end}, NodeIDs: []int32{n.ID}, Visited: 1, Distance: distance(start, end)}, nil
	}
	// A triangle has at most three geometric sides. Multiplication is a Go
	// search budget, not a native count. Original links stay individually keyed.
	limit := min(m.graph.LinkCount()*3+1, policy.MaxVisited*9+1)
	q.reset()
	q.touch(0)
	q.cost[0] = 0
	q.offer(0)
	visited, bestState := 0, notQueued
	bestCost := math.Inf(1)
	statePoint := func(state uint32) (int, Vec2, error) {
		if state == 0 {
			return first, start, nil
		}
		link, err := m.graph.Link((int(state) - 1) / 3)
		if err != nil {
			return 0, Vec2{}, err
		}
		src, sok := m.graph.FindNode(int32(link.Source))
		dst, dok := m.graph.FindNode(int32(link.Target))
		if !sok || !dok {
			return 0, Vec2{}, ErrGeometry
		}
		point, ok := m.portalStaticPointLab(src, link, policy.Radius, (int(state)-1)%3)
		if !ok {
			return 0, Vec2{}, ErrGeometry
		}
		return dst, point, nil
	}
	for len(q.queue) > 0 {
		state := q.pop()
		if q.cost[state] >= bestCost {
			break
		}
		if visited == limit {
			return Route2D{}, ErrSearchLimit
		}
		q.position[state] = queryClosed
		visited++
		row, from, err := statePoint(state)
		if err != nil {
			return Route2D{}, err
		}
		if row == goal && clear(from, end) {
			candidate := q.cost[state] + distance(from, end)
			if candidate < bestCost {
				bestCost, bestState = candidate, state
			}
		}
		for _, arc := range m.arcs[m.offsets[row]:m.offsets[row+1]] {
			link, _ := m.graph.Link(int(arc.link))
			if link.MaxPassRadius < policy.Radius || m.portalWidth(row, link) < 2*float64(policy.Radius) {
				continue
			}
			for sample := 0; sample < 3; sample++ {
				nextState := arc.link*3 + uint32(sample) + 1
				if q.closed(nextState) {
					continue
				}
				portal, ok := m.portalStaticPointLab(row, link, policy.Radius, sample)
				if !ok || !clear(from, portal) {
					continue
				}
				cost := q.cost[state] + distance(from, portal)
				q.touch(nextState)
				if cost < q.cost[nextState] {
					q.cost[nextState], q.via[nextState] = cost, state
					q.offer(nextState)
				}
			}
		}
	}
	if bestState == notQueued {
		return Route2D{}, ErrNoRoute
	}
	count := 1
	for state := bestState; state != 0; {
		if state >= uint32(len(q.stamp)) || q.stamp[state] != q.generation || q.via[state] == notQueued {
			return Route2D{}, ErrGeometry
		}
		state = q.via[state]
		count++
		if count > m.graph.LinkCount()*3+1 {
			return Route2D{}, ErrGeometry
		}
	}
	out := Route2D{Points: make([]Vec2, count+1), NodeIDs: make([]int32, count), LinkRows: make([]int, count-1), Visited: visited}
	out.Points[len(out.Points)-1] = end
	for i, state := count-1, bestState; ; i-- {
		row, point, err := statePoint(state)
		if err != nil {
			return Route2D{}, err
		}
		n, _ := m.graph.Node(row)
		out.NodeIDs[i] = n.ID
		out.Points[i] = point
		if state == 0 {
			break
		}
		out.LinkRows[i-1] = (int(state) - 1) / 3
		state = q.via[state]
	}
	for i := 1; i < len(out.Points); i++ {
		out.Distance += distance(out.Points[i-1], out.Points[i])
	}
	return out, nil
}

// Midpoint alone can lie inside an enclosure while a safe portion of the SAME
// original portal remains open. Retain midpoint and the two radius-inset ends
// as bounded graph choices. One centimetre is conservative Go boundary margin,
// not a native constant. Every connecting segment still passes both gates.
func (m *NavMesh) portalStaticPointLab(src int, link Link, radius float32, sample int) (Vec2, bool) {
	if sample == 1 {
		return m.portal(src, link), true
	}
	n, _ := m.graph.Node(src)
	a, _ := m.vertices.Vertex(int(n.Obstacles[link.StartIndex]))
	b, _ := m.vertices.Vertex(int(n.Obstacles[link.EndIndex]))
	width := distance(xy(a.Pos), xy(b.Pos))
	inset := (float64(radius) + .01) / width
	if inset >= .5 {
		return Vec2{}, false
	}
	t := inset
	if sample == 2 {
		t = 1 - inset
	}
	return Vec2{float32(float64(a.Pos.X) + (float64(b.Pos.X)-float64(a.Pos.X))*t), float32(float64(a.Pos.Y) + (float64(b.Pos.Y)-float64(a.Pos.Y))*t)}, true
}
