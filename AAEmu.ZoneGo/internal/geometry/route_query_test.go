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

func TestSharedQueryAlternatesGraphSizesWithoutStampsHeapOrOutputAliases(t *testing.T) {
	b, v := squareBytes()
	small := fixtureMesh(t, b, v)
	b, v = meshBytes([]Vec2{{0, 0}, {10, 0}, {20, 0}, {0, 10}, {10, 10}, {20, 10}}, [][3]int32{{0, 1, 4}, {0, 4, 3}, {1, 2, 5}, {1, 5, 4}})
	large := fixtureMesh(t, b, v)
	q, err := NewSharedRouteQuery(small, large)
	if err != nil {
		t.Fatal(err)
	}
	first, err := q.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2})
	if err != nil {
		t.Fatal(err)
	}
	wantSmall, err := small.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2})
	if err != nil {
		t.Fatal(err)
	}
	wantLarge, err := large.Route(Vec2{2, 8}, Vec2{18, 2}, RoutePolicy{.5, 4})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err = q.RouteOnMesh(large, Vec2{2, 8}, Vec2{18, 2}, RoutePolicy{.5, 1}); err != ErrSearchLimit {
			t.Fatal("large failure budget", err)
		}
		got, err := q.RouteOnMesh(small, Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2})
		if err != nil || !reflect.DeepEqual(got, wantSmall) {
			t.Fatal("stale large graph scratch", err)
		}
		got.Points[0].X = 999
		got.NodeIDs[0] = 999
		got.LinkRows[0] = 999
		got, err = q.RouteOnMesh(large, Vec2{2, 8}, Vec2{18, 2}, RoutePolicy{.5, 4})
		if err != nil || !reflect.DeepEqual(got, wantLarge) || !reflect.DeepEqual(first, wantSmall) {
			t.Fatal("cross-graph/output alias", err)
		}
	}
	if q.ScratchBytes() != 4*24 || len(q.cost) != 4 || cap(q.queue) != 4 || q.mesh != small {
		t.Fatal("workspace duplicated or default mesh changed")
	}
	q.generation = math.MaxUint32
	for i := range q.stamp {
		q.stamp[i] = 1
		q.position[i] = queryClosed
		q.cost[i] = -999
	}
	got, err := q.RouteOnMesh(small, Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2})
	if err != nil || q.generation != 1 || !reflect.DeepEqual(got, wantSmall) {
		t.Fatal("cross-graph generation wrap", err)
	}
}

func TestSharedQueryRegistrationBoundsAndBusyAreFailClosed(t *testing.T) {
	b, v := squareBytes()
	mesh := fixtureMesh(t, b, v)
	for _, meshes := range [][]*NavMesh{nil, {nil}, {mesh, mesh}, {&NavMesh{}}} {
		if _, err := NewSharedRouteQuery(meshes...); err != ErrGeometry {
			t.Fatal("invalid registrations", err)
		}
	}
	meshes := make([]*NavMesh, 17)
	for i := range meshes {
		meshes[i] = fixtureMesh(t, b, v)
	}
	if _, err := NewSharedRouteQuery(meshes...); err != ErrGeometry {
		t.Fatal("unbounded registration", err)
	}
	q, err := NewSharedRouteQuery(meshes[:16]...)
	if err != nil || q.ScratchBytes() != 2*24 {
		t.Fatal("bounded maximum registration", err)
	}
	if _, err = q.RouteOnMesh(mesh, Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2}); err != ErrGeometry {
		t.Fatal("unregistered mesh", err)
	}
	q.busy.Store(true)
	if _, err = q.RouteOnMesh(meshes[1], Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2}); err != ErrQueryBusy || !q.busy.Load() {
		t.Fatal("entered/released another caller workspace", err)
	}
	q.busy.Store(false)
	if _, err = q.Route(Vec2{8, 2}, Vec2{2, 8}, RoutePolicy{.5, 2}); err != nil {
		t.Fatal("default Route contract", err)
	}
}

func TestSharedQuerySearchesAroundConfiguredStaticBlockerLab(t *testing.T) {
	b, v := meshBytes([]Vec2{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {4, 4}, {6, 4}, {6, 6}, {4, 6}}, [][3]int32{{0, 1, 5}, {0, 5, 4}, {1, 2, 6}, {1, 6, 5}, {2, 3, 7}, {2, 7, 6}, {3, 0, 4}, {3, 4, 7}})
	m := fixtureMesh(t, b, v)
	q := m.NewQuery()
	policy := RoutePolicy{.2, 8}
	origin := Vec2{1000, 2000}
	scene := &CompiledStaticSceneLab{identity: [32]byte{1}, min: Vec2{999, 1999}, max: Vec2{1011, 2011}, radius: 1,
		parts: []staticPartLab{{min: Vec2{1000, 2006.5}, max: Vec2{1010, 2010}}}}
	start, end := Vec2{2, 5}, Vec2{8, 5}
	baseline, err := q.Route(start, end, policy)
	if err != nil {
		t.Fatal(err)
	}
	separated := func(a, b Vec2) bool {
		return scene.SeparateSegment(scene.Identity(), Vec2{a.X + origin.X, a.Y + origin.Y}, Vec2{b.X + origin.X, b.Y + origin.Y}, policy.Radius) == StaticEnclosuresSeparatedLab
	}
	hit := false
	for i := 1; i < len(baseline.Points); i++ {
		hit = hit || !separated(baseline.Points[i-1], baseline.Points[i])
	}
	if !hit {
		t.Fatal("fixture shortest route must meet the extra static blocker")
	}
	route, err := q.RouteOnMeshSeparatedLab(m, start, end, policy, scene, origin)
	if err != nil {
		t.Fatal("failed to search the other side of the hole", err)
	}
	for i := 1; i < len(route.Points); i++ {
		if !separated(route.Points[i-1], route.Points[i]) || !m.boundaryClear(route.Points[i-1], route.Points[i], policy.Radius) {
			t.Fatal("alternative crossed a configured obstacle")
		}
	}
	before := append([]Vec2(nil), route.Points...)
	for _, bad := range []struct {
		scene  *CompiledStaticSceneLab
		origin Vec2
	}{{nil, origin}, {scene, Vec2{}}, {scene, Vec2{float32(math.NaN()), 0}}} {
		if got, err := q.RouteOnMeshSeparatedLab(m, start, end, policy, bad.scene, bad.origin); err == nil || len(got.Points) != 0 {
			t.Fatal("unknown scope became a route", got, err)
		}
	}
	if _, err = q.RouteOnMeshSeparatedLab(m, start, end, RoutePolicy{.2, 1}, scene, origin); err != ErrSearchLimit {
		t.Fatal("lost search budget", err)
	}
	if _, err = q.RouteOnMeshSeparatedLab(m, Vec2{8, 8}, Vec2{7, 8}, policy, scene, origin); err != ErrNoRoute {
		t.Fatal("same-triangle shortcut skipped the static gate", err)
	}
	if !reflect.DeepEqual(route.Points, before) || q.ScratchBytes() != 24*(m.graph.NodeCount()+m.graph.LinkCount()*3+1) {
		t.Fatal("gate mutated a returned route or expanded workspace")
	}
	again, err := q.RouteOnMeshSeparatedLab(m, start, end, policy, scene, origin)
	if err != nil || !reflect.DeepEqual(route, again) {
		t.Fatal("rejected search contaminated the next route", err)
	}
}
