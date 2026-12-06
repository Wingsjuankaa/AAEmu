package spawn

import (
	"math"
	"reflect"
	"testing"
)

func checkQueue(t testing.TB, q *Queue, model map[int]Job) {
	t.Helper()
	if q.Len() != len(model) || len(q.heap) > q.Capacity() || cap(q.heap) != q.Capacity() {
		t.Fatal("queue storage grew")
	}
	var first Job
	found := false
	for key, j := range model {
		i := q.index[key]
		if i < 0 || i >= len(q.heap) || q.heap[i] != key || q.jobs[key] != j {
			t.Fatal("lost indexed entry", key)
		}
		if !found || j.DueMS < first.DueMS || j.DueMS == first.DueMS && j.Order > first.Order {
			first = j
			found = true
		}
	}
	got, exists := q.Peek()
	if exists != found || got != first {
		t.Fatal("heap differs from independent exhaustive minimum", got, first)
	}
	for i := 1; i < len(q.heap); i++ {
		if q.before(i, (i-1)/2) {
			t.Fatal("heap ordering broken")
		}
	}
	for key, at := range q.index {
		if _, exists := model[key]; exists != (at >= 0) {
			t.Fatal("stale queue index", key)
		}
	}
}

func TestQueueOrderingRescheduleCancellationAndNoHistory(t *testing.T) {
	q, _ := NewQueue(8)
	model := map[int]Job{}
	order := uint64(0)
	for n := 0; n < 10000; n++ {
		key := n % 8
		if n%5 == 0 {
			q.Remove(key)
			delete(model, key)
		} else {
			order++
			due := int64((n * 17) % 31)
			if err := q.Set(key, due, int64(n%2)*1000); err != nil {
				t.Fatal(err)
			}
			model[key] = Job{key, due, int64(n%2) * 1000, order}
		}
		checkQueue(t, q, model)
	}
	q.Clear()
	model = map[int]Job{}
	checkQueue(t, q, model)
	for key := 0; key < 8; key++ {
		q.Set(key, 10, 1000)
	}
	for key := 7; key >= 0; key-- {
		j, _ := q.Peek()
		if j.Key != key {
			t.Fatal("equal deadlines lost native newest-first order", j)
		}
		q.Remove(key)
	}
}

func TestQueueInvalidUpdatesAreAtomicAndOverflowIsExplicit(t *testing.T) {
	q, _ := NewQueue(2)
	q.Set(0, 1, 1000)
	for _, bad := range []Job{{Key: -1}, {Key: 2}, {Key: 1, DueMS: -1}, {Key: 1, RetryMS: -1}, {Key: 1, RetryMS: math.MaxInt32 + 1}} {
		before := *q
		jobs := append([]Job(nil), q.jobs...)
		heap := append([]int(nil), q.heap...)
		index := append([]int(nil), q.index...)
		if q.Set(bad.Key, bad.DueMS, bad.RetryMS) == nil || q.order != before.order || !reflect.DeepEqual(jobs, q.jobs) || !reflect.DeepEqual(heap, q.heap) || !reflect.DeepEqual(index, q.index) {
			t.Fatal("invalid update mutated queue")
		}
	}
	q.order = math.MaxUint64
	before, _ := q.Peek()
	if q.Set(0, 0, 0) == nil {
		t.Fatal("sequence wrapped")
	}
	if after, _ := q.Peek(); after != before {
		t.Fatal("overflow mutated queue")
	}
	q.Clear()
	if err := q.Set(1, math.MaxInt64, 0); err != nil {
		t.Fatal(err)
	}
}

func FuzzIndexedQueue(f *testing.F) {
	f.Add([]byte{1, 3, 7, 9, 4, 0, 6, 255, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 512 {
			data = data[:512]
		}
		q, _ := NewQueue(16)
		model := map[int]Job{}
		order := uint64(0)
		for i, b := range data {
			key := int(b & 15)
			switch b >> 6 {
			case 0:
				q.Remove(key)
				delete(model, key)
			case 1, 2:
				order++
				due := int64(i ^ int(b))
				if err := q.Set(key, due, int64(b)); err != nil {
					t.Fatal(err)
				}
				model[key] = Job{key, due, int64(b), order}
			case 3:
				q.Clear()
				clear(model)
				order = 0
			}
			checkQueue(t, q, model)
		}
	})
}
