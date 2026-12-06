package geometry

import (
	"errors"
	"math"
	"sync/atomic"
)

var ErrQueryBusy = errors.New("route query workspace already in use")

const notQueued = uint32(math.MaxUint32)
const queryClosed = notQueued - 1

// RouteQuery owns mutable search scratch for one caller. Reuse it serially for
// a batch/session, never per NPC. Different queries share only immutable mesh
// data. Returned Route2D slices belong to the caller and never alias this scratch.
type RouteQuery struct {
	mesh                        *NavMesh
	busy                        atomic.Bool
	generation                  uint32
	cost                        []float64
	storage                     []uint32
	via, stamp, position, queue []uint32
	bytes, peak                 int
}

func (m *NavMesh) NewQuery() *RouteQuery {
	q := &RouteQuery{mesh: m}
	if m == nil || m.graph == nil {
		return q
	}
	n := m.graph.NodeCount()
	q.cost = make([]float64, n)
	q.storage = make([]uint32, 4*n)
	q.via = q.storage[:n:n]
	q.stamp = q.storage[n : 2*n : 2*n]
	q.position = q.storage[2*n : 3*n : 3*n]
	q.queue = q.storage[3*n : 3*n : 4*n]
	q.bytes = n * 24
	return q
}

// ScratchBytes reports the two backing arrays' logical size, excluding Go object
// headers/allocator rounding and the caller-owned route result. It is fixed at
// construction and does not increase with the number of searches.
func (q *RouteQuery) ScratchBytes() int {
	if q == nil {
		return 0
	}
	return q.bytes
}
func (q *RouteQuery) Route(start, end Vec2, policy RoutePolicy) (Route2D, error) {
	if q == nil || q.mesh == nil || q.mesh.graph == nil || len(q.cost) != q.mesh.graph.NodeCount() {
		return Route2D{}, ErrGeometry
	}
	if !q.busy.CompareAndSwap(false, true) {
		return Route2D{}, ErrQueryBusy
	}
	defer q.busy.Store(false)
	return q.mesh.route(start, end, policy, q)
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
