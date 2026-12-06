// Package spawn owns bounded spawner scheduling, independent of transport,
// geometry, wall-clock time, actor IDs and game-hour authority.
package spawn

import (
	"errors"
	"math"
)

var ErrSchedule = errors.New("invalid or stale spawner schedule operation")

const MaxPopulation = 65535 // Explicit allocation budget, not a retail field width.

// Job uses monotonic milliseconds since a Zone's origin. Equal deadlines use
// newest-first order, matching native lower-bound insertion (RVA 0x34d9a0).
// Native signed 32-bit subtraction is replaced by checked 64-bit timestamps.
type Job struct {
	Key            int
	DueMS, RetryMS int64
	Order          uint64
}

// Queue has one indexed entry per bounded key. Rescheduling and cancellation
// remove/replace the actual entry; there are no stale heap nodes or history.
// The owning Zone event loop serializes all calls.
type Queue struct {
	jobs        []Job
	heap, index []int
	order       uint64
}

func NewQueue(capacity int) (*Queue, error) {
	if capacity < 1 || capacity > MaxPopulation {
		return nil, ErrSchedule
	}
	q := &Queue{jobs: make([]Job, capacity), heap: make([]int, 0, capacity), index: make([]int, capacity)}
	for i := range q.index {
		q.index[i] = -1
	}
	return q, nil
}
func (q *Queue) Len() int      { return len(q.heap) }
func (q *Queue) Capacity() int { return len(q.jobs) }
func (q *Queue) Peek() (Job, bool) {
	if len(q.heap) == 0 {
		return Job{}, false
	}
	return q.jobs[q.heap[0]], true
}
func (q *Queue) Set(key int, dueMS, retryMS int64) error {
	if key < 0 || key >= len(q.jobs) || dueMS < 0 || retryMS < 0 || retryMS > math.MaxInt32 || q.order == math.MaxUint64 {
		return ErrSchedule
	}
	q.order++
	q.jobs[key] = Job{key, dueMS, retryMS, q.order}
	i := q.index[key]
	if i < 0 {
		i = len(q.heap)
		q.heap = append(q.heap, key)
		q.index[key] = i
	}
	q.fix(i)
	return nil
}
func (q *Queue) Remove(key int) (Job, bool) {
	if key < 0 || key >= len(q.index) || q.index[key] < 0 {
		return Job{}, false
	}
	i := q.index[key]
	job := q.jobs[key]
	last := len(q.heap) - 1
	q.swap(i, last)
	q.heap = q.heap[:last]
	q.index[key] = -1
	q.jobs[key] = Job{}
	if i < last {
		q.fix(i)
	}
	return job, true
}
func (q *Queue) Clear() {
	for _, key := range q.heap {
		q.index[key] = -1
		q.jobs[key] = Job{}
	}
	q.heap = q.heap[:0]
	q.order = 0 // No queued entry survives; no history is needed to order new ties.
}
func (q *Queue) before(i, j int) bool {
	a, b := q.jobs[q.heap[i]], q.jobs[q.heap[j]]
	return a.DueMS < b.DueMS || a.DueMS == b.DueMS && a.Order > b.Order
}
func (q *Queue) swap(i, j int) {
	q.heap[i], q.heap[j] = q.heap[j], q.heap[i]
	q.index[q.heap[i]], q.index[q.heap[j]] = i, j
}
func (q *Queue) fix(i int) {
	if i > 0 && q.before(i, (i-1)/2) {
		for i > 0 {
			p := (i - 1) / 2
			if !q.before(i, p) {
				break
			}
			q.swap(i, p)
			i = p
		}
		return
	}
	for {
		left := i*2 + 1
		if left >= len(q.heap) {
			return
		}
		child := left
		if right := left + 1; right < len(q.heap) && q.before(right, left) {
			child = right
		}
		if !q.before(child, i) {
			return
		}
		q.swap(i, child)
		i = child
	}
}
