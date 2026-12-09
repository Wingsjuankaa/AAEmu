package geometry

import (
	"errors"
	"math"
	"sync/atomic"
)

var ErrQueryBusy = errors.New("route query workspace already in use")

const MaxSharedRouteMeshes = 16

const notQueued = uint32(math.MaxUint32)
const queryClosed = notQueued - 1

// RouteQuery owns mutable search scratch for one caller. Reuse it serially for
// a batch/session, never per NPC. Different queries share only immutable mesh
// data. Returned Route2D slices belong to the caller and never alias this scratch.
type RouteQuery struct {
	mesh                        *NavMesh
	registered                  [MaxSharedRouteMeshes]*NavMesh
	meshCount                   int
	busy                        atomic.Bool
	generation                  uint32
	cost                        []float64
	storage                     []uint32
	via, stamp, position, queue []uint32
	bytes, peak                 int
	staticWorkspace             *RouteQuery // Lazy portal labels shared by this serial caller, not per actor.
}

func (m *NavMesh) NewQuery() *RouteQuery {
	q := &RouteQuery{mesh: m}
	if m == nil || m.graph == nil {
		return q
	}
	q.registered[0], q.meshCount = m, 1
	q.allocate(m.graph.NodeCount())
	return q
}

// NewSharedRouteQuery registers immutable meshes while allocating one workspace
// sized for the largest graph. Callers serialize all searches, never per actor.
func NewSharedRouteQuery(meshes ...*NavMesh) (*RouteQuery, error) {
	if len(meshes) < 1 || len(meshes) > MaxSharedRouteMeshes {
		return nil, ErrGeometry
	}
	q := &RouteQuery{mesh: meshes[0], meshCount: len(meshes)}
	n := 0
	for i, m := range meshes {
		if m == nil || m.graph == nil || m.graph.NodeCount() < 1 {
			return nil, ErrGeometry
		}
		for j := 0; j < i; j++ {
			if meshes[j] == m {
				return nil, ErrGeometry
			}
		}
		q.registered[i] = m
		n = max(n, m.graph.NodeCount())
	}
	q.allocate(n)
	return q, nil
}

func (q *RouteQuery) allocate(n int) {
	q.cost = make([]float64, n)
	q.storage = make([]uint32, 4*n)
	q.via = q.storage[:n:n]
	q.stamp = q.storage[n : 2*n : 2*n]
	q.position = q.storage[2*n : 3*n : 3*n]
	q.queue = q.storage[3*n : 3*n : 4*n]
	q.bytes = n * 24
}

// ScratchBytes reports the two backing arrays' logical size, excluding Go object
// headers/allocator rounding and the caller-owned route result. It is fixed at
// construction and does not increase with the number of searches.
func (q *RouteQuery) ScratchBytes() int {
	if q == nil {
		return 0
	}
	if q.staticWorkspace != nil {
		return q.bytes + q.staticWorkspace.bytes
	}
	return q.bytes
}
func (q *RouteQuery) Route(start, end Vec2, policy RoutePolicy) (Route2D, error) {
	if q == nil {
		return Route2D{}, ErrGeometry
	}
	return q.RouteOnMesh(q.mesh, start, end, policy)
}

// RouteOnMesh reuses this workspace only for a registered immutable mesh.
// Generations isolate row labels and stale heap entries across different graphs.
func (q *RouteQuery) RouteOnMesh(mesh *NavMesh, start, end Vec2, policy RoutePolicy) (Route2D, error) {
	return q.routeOnMesh(mesh, start, end, policy, nil)
}

// RouteOnMeshSeparatedLab searches for an alternative around the SAME configured
// static enclosures used by the caller's final movement checks. A rejected edge
// cannot become a straight fallback. Coordinates become WORLD exactly once via
// the explicit registered block origin; source Unknown/overlap both reject.
// This is conservative Go planning policy, not native physical/AI equivalence.
func (q *RouteQuery) RouteOnMeshSeparatedLab(mesh *NavMesh, start, end Vec2, policy RoutePolicy, scene *CompiledStaticSceneLab, origin Vec2) (Route2D, error) {
	if scene == nil || scene.Identity() == [32]byte{} || !finite(origin.X) || !finite(origin.Y) {
		return Route2D{}, ErrGeometry
	}
	identity := scene.Identity()
	admit := func(a, b Vec2) bool {
		a.X, a.Y = float32(a.X+origin.X), float32(a.Y+origin.Y)
		b.X, b.Y = float32(b.X+origin.X), float32(b.Y+origin.Y)
		return scene.SeparateSegmentForQueryLab(identity, a, b, policy.Radius, StaticMotionEntityMaskLab) == StaticEnclosuresSeparatedLab
	}
	return q.routeOnMesh(mesh, start, end, policy, admit)
}

func (q *RouteQuery) routeOnMesh(mesh *NavMesh, start, end Vec2, policy RoutePolicy, admit func(Vec2, Vec2) bool) (Route2D, error) {
	if q == nil || mesh == nil || mesh.graph == nil || len(q.cost) < mesh.graph.NodeCount() {
		return Route2D{}, ErrGeometry
	}
	registered := false
	for i := 0; i < q.meshCount; i++ {
		registered = registered || q.registered[i] == mesh
	}
	if !registered {
		return Route2D{}, ErrGeometry
	}
	if !q.busy.CompareAndSwap(false, true) {
		return Route2D{}, ErrQueryBusy
	}
	defer q.busy.Store(false)
	if admit != nil {
		if q.staticWorkspace == nil {
			n := 0
			for i := 0; i < q.meshCount; i++ {
				n = max(n, q.registered[i].graph.LinkCount()*3+1)
			}
			q.staticWorkspace = &RouteQuery{}
			q.staticWorkspace.allocate(n)
		}
		return mesh.routeViaPortalsLab(start, end, policy, q.staticWorkspace, admit)
	}
	return mesh.route(start, end, policy, q)
}
func (q *RouteQuery) reset() {
	q.generation++
	if q.generation == 0 {
		clear(q.stamp)
		q.generation = 1
	}
	q.queue = q.queue[:0]
	q.peak = 0
}
func (q *RouteQuery) touch(row uint32) {
	if q.stamp[row] != q.generation {
		q.stamp[row] = q.generation
		q.cost[row] = math.Inf(1)
		q.via[row] = notQueued
		q.position[row] = notQueued
	}
}
func (q *RouteQuery) closed(row uint32) bool {
	return q.stamp[row] == q.generation && q.position[row] == queryClosed
}
func (q *RouteQuery) less(i, j int) bool {
	a, b := q.queue[i], q.queue[j]
	return q.cost[a] < q.cost[b] || q.cost[a] == q.cost[b] && a < b
}
func (q *RouteQuery) swap(i, j int) {
	q.queue[i], q.queue[j] = q.queue[j], q.queue[i]
	q.position[q.queue[i]], q.position[q.queue[j]] = uint32(i), uint32(j)
}
func (q *RouteQuery) up(at int) {
	for at > 0 {
		parent := (at - 1) / 2
		if !q.less(at, parent) {
			break
		}
		q.swap(at, parent)
		at = parent
	}
}
func (q *RouteQuery) offer(row uint32) {
	if q.position[row] == notQueued {
		q.position[row] = uint32(len(q.queue))
		q.queue = append(q.queue, row)
		q.peak = max(q.peak, len(q.queue))
	}
	q.up(int(q.position[row]))
}
func (q *RouteQuery) pop() uint32 {
	row := q.queue[0]
	last := len(q.queue) - 1
	q.queue[0] = q.queue[last]
	q.queue = q.queue[:last]
	q.position[row] = notQueued
	if last == 0 {
		return row
	}
	q.position[q.queue[0]] = 0
	for at := 0; ; {
		child := at*2 + 1
		if child >= len(q.queue) {
			break
		}
		if right := child + 1; right < len(q.queue) && q.less(right, child) {
			child = right
		}
		if !q.less(child, at) {
			break
		}
		q.swap(at, child)
		at = child
	}
	return row
}
