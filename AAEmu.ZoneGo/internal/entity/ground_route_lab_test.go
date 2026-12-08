package entity

import (
	"math"
	"reflect"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func groundRequest() GroundRouteRequestLab {
	return GroundRouteRequestLab{UnitID: 100, SpawnerID: 100200, TemplateID: 1, ModelID: 10,
		Scale: 1, Stance: 1, WorldStart: [3]float32{8, 2, 11}, WorldGoal: geometry.Vec2{X: 2, Y: 8}, MaxDistance: 100}
}

func TestGroundRoutePlannerReusesSourceWithoutActorStoreOrMutableAliases(t *testing.T) {
	registry, motion := navigationRegistry(t, 1)
	beforeActor := *registry.actors[100]
	beforeSummary := registry.Summary()
	planner, err := motion.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	if planner.environment != motion.Navigation.environment {
		t.Fatal("copied the shared environment")
	}
	first, err := planner.Plan(groundRequest())
	if err != nil {
		t.Fatal(err)
	}
	firstEvidence := first.Evidence()
	start, err := first.Point(0)
	if err != nil || start != [3]float32{8, 2, 11} {
		t.Fatalf("start %v %v", start, err)
	}
	goal, err := first.Point(first.PointCount() - 1)
	if err != nil || goal[0] != 2 || goal[1] != 8 || math.Abs(float64(goal[2]-11.6)) > .0001 {
		t.Fatalf("goal %v %v", goal, err)
	}
	// Reuse the same query scratch for another actor/direction; the first result
	// must remain owned and stable, with no Registry birth or state mutation.
	reverse := groundRequest()
	reverse.UnitID = 101
	reverse.WorldStart, reverse.WorldGoal = goal, geometry.Vec2{X: start[0], Y: start[1]}
	second, err := planner.Plan(reverse)
	if err != nil || second.Evidence().UnitID != 101 {
		t.Fatalf("query reuse: %v", err)
	}
	if !reflect.DeepEqual(firstEvidence, first.Evidence()) || !reflect.DeepEqual(*registry.actors[100], beforeActor) ||
		registry.Summary() != beforeSummary || len(registry.paths) != 0 {
		t.Fatal("planning mutated a prior path or the actor store")
	}
	firstEvidence.Route.Points[0].X = 999
	firstEvidence.Route.NodeIDs[0] = 999
	if got := first.Evidence(); got.Route.Points[0].X != 8 || got.Route.NodeIDs[0] == 999 {
		t.Fatal("exported mutable route storage")
	}
	for _, d := range []float64{0, first.path.evidence.Route.Distance / 2, first.path.evidence.Route.Distance} {
		point, err := first.SampleAtDistance(d)
		if err != nil || math.Abs(float64(point[2]-(10+.1*point[0]+.2*point[1]+first.path.evidence.GroundOffset))) > .0001 {
			t.Fatalf("source terrain/offset sample %v %v", point, err)
		}
	}
}

func TestGroundRoutePlannerRejectsUnsupportedInputsAndPreservesPriorPlan(t *testing.T) {
	_, motion := navigationRegistry(t, 1)
	planner, err := motion.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	good, err := planner.Plan(groundRequest())
	if err != nil {
		t.Fatal(err)
	}
	before := good.Evidence()
	changes := []func(*GroundRouteRequestLab){
		func(r *GroundRouteRequestLab) { r.UnitID = 0 },
		func(r *GroundRouteRequestLab) { r.TemplateID = 999 },
		func(r *GroundRouteRequestLab) { r.ModelID++ },
		func(r *GroundRouteRequestLab) { r.Scale = float32(math.NaN()) },
		func(r *GroundRouteRequestLab) { r.Stance = 0 },
		func(r *GroundRouteRequestLab) { r.WorldStart[2] += 3 },
		func(r *GroundRouteRequestLab) { r.WorldStart[0] = float32(math.Inf(1)) },
		func(r *GroundRouteRequestLab) { r.WorldGoal.Y = float32(math.NaN()) },
		func(r *GroundRouteRequestLab) { r.WorldGoal.X = 1000 },
		func(r *GroundRouteRequestLab) { r.MaxDistance = 1 },
		func(r *GroundRouteRequestLab) { r.MaxDistance = 0 },
		func(r *GroundRouteRequestLab) { r.MaxDistance = 101 },
		func(r *GroundRouteRequestLab) { r.MaxDistance = math.NaN() },
	}
	for i, change := range changes {
		request := groundRequest()
		change(&request)
		if plan, err := planner.Plan(request); err == nil || plan != nil {
			t.Fatalf("unsupported request %d: %+v %v", i, plan, err)
		}
	}
	if !reflect.DeepEqual(before, good.Evidence()) {
		t.Fatal("rejected query changed a prior result")
	}
	for _, d := range []float64{-1, math.NaN(), math.Inf(1), before.Route.Distance + 1} {
		if _, err := good.SampleAtDistance(d); err == nil {
			t.Fatal("sample outside route accepted")
		}
	}
	for _, index := range []int{-1, good.PointCount()} {
		if _, err := good.Point(index); err == nil {
			t.Fatal("point outside route accepted")
		}
	}
	var config *NavigationConfig
	if _, err := config.NewGroundRoutePlannerLab(); err == nil {
		t.Fatal("nil navigation accepted")
	}
	if _, err := (&NavigationConfig{}).NewGroundRoutePlannerLab(); err == nil {
		t.Fatal("unprepared navigation accepted")
	}
	var candidate *GroundRouteCandidateLab
	if candidate.PointCount() != 0 {
		t.Fatal("nil candidate has points")
	}
	if _, err := candidate.Point(0); err == nil {
		t.Fatal("nil candidate sample accepted")
	}
}

func TestGroundPlannerBindsSpawnerToBlockAndRetainsBothCandidates(t *testing.T) {
	r, m := navigationRegistry(t, 2)
	n := m.Navigation
	n.AdditionalBlocks = []NavigationBlock{{NetMission: fixtureAsset(t, "nav-net.bai"), Vertices: fixtureAsset(t, "nav-vertices.bai"), Block: [2]int{1, 0}, SpawnerIDs: []uint32{100201}}}
	n.Goals = []NavigationGoal{{SpawnerID: 100200, X: 2, Y: 8}, {SpawnerID: 100201, X: 258, Y: 8}}
	if err := m.PrepareNavigation(r.content); err != nil {
		t.Fatal(err)
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	first, err := planner.Plan(groundRequest())
	if err != nil {
		t.Fatal(err)
	}
	before := first.Evidence()
	secondReq := groundRequest()
	secondReq.UnitID = 101
	secondReq.SpawnerID = 100201
	secondReq.WorldStart = [3]float32{264, 2, 0}
	secondReq.WorldGoal = geometry.Vec2{X: 258, Y: 8}
	h, ok := n.environment.height(geometry.Vec2{X: 264, Y: 2})
	if !ok {
		t.Fatal("fixture terrain coverage")
	}
	secondReq.WorldStart[2] = h + 1
	second, err := planner.Plan(secondReq)
	if err != nil {
		t.Fatal(err)
	}
	if first.Evidence().PathBlock != [2]int{} || second.Evidence().PathBlock != [2]int{1, 0} || second.Evidence().NetCanonicalSHA256 == "" ||
		!reflect.DeepEqual(before, first.Evidence()) || first.environment != second.environment || planner.query.ScratchBytes() != 2*24 {
		t.Fatal("block/source/workspace ownership")
	}
	point, err := second.Point(0)
	if err != nil || point[0] != 264 || point[1] != 2 {
		t.Fatal("block origin was inferred/doubled", point, err)
	}
	exported := second.Evidence()
	exported.Route.Points[0].X = 999
	exported.Route.NodeIDs[0] = 999
	if second.Evidence().Route.Points[0].X != 264 || !reflect.DeepEqual(before, first.Evidence()) {
		t.Fatal("candidate result alias")
	}
	for _, req := range []GroundRouteRequestLab{
		func() GroundRouteRequestLab { x := groundRequest(); x.WorldGoal = secondReq.WorldGoal; return x }(),
		func() GroundRouteRequestLab { x := secondReq; x.WorldGoal = groundRequest().WorldGoal; return x }(),
		func() GroundRouteRequestLab { x := groundRequest(); x.SpawnerID = 999; return x }(),
	} {
		if _, err := planner.Plan(req); err == nil {
			t.Fatal("cross-mesh/unmapped route invented")
		}
	}
	if !reflect.DeepEqual(before, first.Evidence()) {
		t.Fatal("failed other-block request mutated prior route")
	}
	e := n.Evidence()
	if len(e.AdditionalBlocks) != 1 || e.NetCanonicalSHA256 == "" || e.TerrainCanonicalSHA256 == "" {
		t.Fatal("missing per-block/legacy evidence")
	}
	e.AdditionalBlocks[0].NetCanonicalSHA256 = "mutated"
	if n.Evidence().AdditionalBlocks[0].NetCanonicalSHA256 == "mutated" {
		t.Fatal("exported environment metadata alias")
	}
}

func TestGroundPlannerAdmitsBoundSourceVerticesBeyondNominalBlock(t *testing.T) {
	r, m := navigationRegistry(t, 2)
	n := m.Navigation
	n.AdditionalBlocks = []NavigationBlock{{NetMission: translateNavigationFixture(t, "nav-net.bai", 300), Vertices: translateNavigationFixture(t, "nav-vertices.bai", 300), Block: [2]int{1, 0}, SpawnerIDs: []uint32{100201}}}
	n.Goals[1] = NavigationGoal{SpawnerID: 100201, X: 558, Y: 8}
	if err := m.PrepareNavigation(r.content); err != nil {
		t.Fatal(err)
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	req := groundRequest()
	req.SpawnerID = 100201
	req.UnitID = 101
	req.WorldStart = [3]float32{564, 2, 0}
	req.WorldGoal = geometry.Vec2{X: 558, Y: 8}
	h, ok := n.environment.height(geometry.Vec2{X: 564, Y: 2})
	if !ok {
		t.Fatal("fixture terrain coverage")
	}
	req.WorldStart[2] = h + 1
	plan, err := planner.Plan(req)
	if err != nil {
		t.Fatal("raw X308 is valid for explicitly bound block1, not inferred block2", err)
	}
	point, err := plan.Point(0)
	if err != nil || point[0] != 564 || point[1] != 2 || plan.Evidence().PathBlock != [2]int{1, 0} {
		t.Fatal("source origin/clipping", point, err)
	}
	if plan.Evidence().NetCanonicalSHA256 == n.Evidence().NetCanonicalSHA256 {
		t.Fatal("missing translated source identity")
	}
	req.SpawnerID = 100200
	if _, err := planner.Plan(req); err == nil {
		t.Fatal("fallback to another registered source mesh")
	}
}
