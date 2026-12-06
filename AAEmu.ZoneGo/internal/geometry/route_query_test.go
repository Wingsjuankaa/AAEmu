package geometry

import (
	"math"
	"reflect"
	"sort"
	"sync"
	"testing"
)

func TestQueryReusesBoundedScratchAndOwnsNoReturnedSlices(t *testing.T) {
	b, v := squareBytes()
	mesh := fixtureMesh(t, b, v)
	q := mesh.NewQuery()
	policy := RoutePolicy{.5, 2}
	start, end := Vec2{8, 2}, Vec2{2, 8}
	expected, e := q.Route(start, end, policy)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100; i++ {
		if _, e = q.Route(start, end, RoutePolicy{.5, 1}); e != ErrSearchLimit {
			t.Fatal("budget error lost", e)
		}
		if _, e = q.Route(Vec2{-1, 0}, end, policy); e != ErrNoRoute {
			t.Fatal("coverage error lost", e)
		}
		actual, e := q.Route(start, end, policy)
		if e != nil || !reflect.DeepEqual(actual, expected) {
			t.Fatal("previous failure contaminated next query", e)
		}
		actual.Points[0].X = 999
		actual.NodeIDs[0] = 999
		actual.LinkRows[0] = 999
	}
	if q.ScratchBytes() != 2*24 || cap(q.queue) != 2 || q.peak > 2 {
		t.Fatal("unbounded workspace")
	}
	q.generation = math.MaxUint32
	for i := range q.stamp {
		q.stamp[i] = 1
		q.position[i] = queryClosed
		q.cost[i] = -999
	}
	actual, e := q.Route(start, end, policy)
	if e != nil || !reflect.DeepEqual(actual, expected) || q.generation != 1 {
		t.Fatal("generation wrap reused stale state", e)
	}
}
func TestIndexedQueueDecreasesKeysWithoutDuplicateEntries(t *testing.T) {
	const nodes = 128
	mesh := &NavMesh{graph: &NetMission{nodes: nodes}}
	q := mesh.NewQuery()
	q.reset()
	for i := 0; i < nodes; i++ {
		q.touch(uint32(i))
		q.cost[i] = float64(1000 + i)
		q.offer(uint32(i))
	}
	for pass := 0; pass < 20; pass++ {
		for i := 0; i < nodes; i++ {
			q.cost[i] = float64((i%7)*2 + 20 - pass)
			q.offer(uint32(i))
		}
	}
	if len(q.queue) != nodes || q.peak != nodes || cap(q.queue) != nodes {
		t.Fatal("queue duplicated decrease-key records")
	}
	want := make([]int, nodes)
	for i := range want {
		want[i] = i
	}
	sort.Slice(want, func(i, j int) bool {
		a, b := want[i], want[j]
		return q.cost[a] < q.cost[b] || q.cost[a] == q.cost[b] && a < b
	})
	for _, id := range want {
		if actual := q.pop(); actual != uint32(id) {
			t.Fatalf("wrong priority/tie break: %d != %d", actual, id)
		}
	}
}
func TestWorkspaceAllocationBudgets(t *testing.T) {
	b, v := squareBytes()
	q := fixtureMesh(t, b, v).NewQuery()
	errorAllocs := testing.AllocsPerRun(100, func() {
		if _, e := q.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 1}); e != ErrSearchLimit {
			t.Fatal(e)
		}
	})
	resultAllocs := testing.AllocsPerRun(100, func() {
		r, e := q.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2})
		if e != nil {
			t.Fatal(e)
		}
		benchmarkRouteSink = r
	})
	if errorAllocs != 0 || resultAllocs > 3 {
		t.Fatalf("scratch/queue allocated during search: errors=%v successful=%v", errorAllocs, resultAllocs)
	}
}
func TestIndependentQueriesShareMeshAndRejectConcurrentWorkspaceUse(t *testing.T) {
	b, v := squareBytes()
	mesh := fixtureMesh(t, b, v)
	q := mesh.NewQuery()
	q.busy.Store(true)
	if _, e := q.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2}); e != ErrQueryBusy || !q.busy.Load() {
		t.Fatal("second caller entered/released another query's scratch", e)
	}
	q.busy.Store(false)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := mesh.NewQuery()
			for j := 0; j < 100; j++ {
				r, e := local.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2})
				if e != nil || r.NodeIDs[0] != 1 {
					t.Error("cross-query contamination", e)
					return
				}
			}
		}()
	}
	wg.Wait()
	var absent *NavMesh
	for _, bad := range []*RouteQuery{nil, {}, absent.NewQuery()} {
		if _, e := bad.Route(Vec2{}, Vec2{}, RoutePolicy{1, 1}); e != ErrGeometry {
			t.Fatal("invalid workspace accepted")
		}
	}
}
