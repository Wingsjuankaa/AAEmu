package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"math"
	"testing"
)

func TestOriginalGroundRoamingReferenceUsesIdleIndependentXYAndStrictSlopeLab(t *testing.T) {
	distances := [2]float64{1, 6}
	point, err := OriginalGroundRoamingXYLab([3]float32{100, 200, 10}, distances, [2]float64{.5, .25})
	if err != nil || point != ([3]float32{101, 197.75, 10}) {
		t.Fatal(point, err)
	}
	for _, test := range []struct{ terrain, want float32 }{{9, 10}, {10, 10}, {10.5, 10.5}, {16, 10}, {math.Float32frombits(math.Float32bits(16) - 1), math.Float32frombits(math.Float32bits(16) - 1)}} {
		result, err := ApplyOriginalGroundRoamingTerrainLab(point, distances, test.terrain)
		if err != nil || result != ([3]float32{101, 197.75, test.want}) {
			t.Fatal(test, result, err)
		}
	}
	for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1))} {
		if result, err := ApplyOriginalGroundRoamingTerrainLab(point, distances, bad); err == nil || result != ([3]float32{}) {
			t.Fatal("unavailable became zero floor", result, err)
		}
	}
	if result, err := OriginalGroundRoamingXYLab([3]float32{100, 200, 10}, distances, [2]float64{.5, math.NaN()}); err == nil || result != ([3]float32{}) {
		t.Fatal("partial XY published", result, err)
	}
}

func TestOriginalGroundRoamingComposesExistingPlannerAndRejectsOutsideSourceLab(t *testing.T) {
	registry, motion := navigationRegistry(t, 1)
	planner, err := motion.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	before := registry.Summary()
	req := groundRequest()
	// Fixed source terrain10+.1X+.2Y, confirmed current start8,2,11.
	// Refpoint belongs to idle2,2,11 and is independently derived as3,3,11:
	// arrival does not change the idle anchor for the next roaming cycle.
	candidate, err := planner.PlanOriginalGroundRoamingLab(req, [3]float32{2, 2, 11}, [2]float64{1, 6}, [2]float64{.5, .5})
	if err != nil || candidate.Reference != ([3]float32{3, 3, 11}) || candidate.Route == nil {
		t.Fatal(candidate, err)
	}
	direct := req
	direct.WorldGoal = geometry.Vec2{X: 3, Y: 3}
	expected, err := planner.Plan(direct)
	if err != nil {
		t.Fatal(err)
	}
	a, err := candidate.Route.Point(candidate.Route.PointCount() - 1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := expected.Point(expected.PointCount() - 1)
	if err != nil || a != b || registry.Summary() != before {
		t.Fatal(a, b, err)
	}
	bad, err := planner.PlanOriginalGroundRoamingLab(req, [3]float32{500, 500, 11}, [2]float64{1, 6}, [2]float64{.5, .5})
	if err == nil || bad != (GroundRoamingCandidateLab{}) {
		t.Fatal("out of source became fallback route", bad, err)
	}
	req.ModelID = 999
	bad, err = planner.PlanOriginalGroundRoamingLab(req, [3]float32{2, 2, 11}, [2]float64{1, 6}, [2]float64{.5, .5})
	if err == nil || bad != (GroundRoamingCandidateLab{}) {
		t.Fatal("unqualified model admitted", bad, err)
	}
}
