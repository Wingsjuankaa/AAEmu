package entity

import (
	"math"
	"testing"
)

func TestGroundRouteStepUsesConfirmedStartAndQuantizedXYZBudget(t *testing.T) {
	_, motion := navigationRegistry(t, 1)
	planner, err := motion.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planner.Plan(groundRequest())
	if err != nil {
		t.Fatal(err)
	}
	world, err := plan.Point(0)
	if err != nil {
		t.Fatal(err)
	}
	next := 1
	arrived := false
	for iteration := 0; iteration < 1000; iteration++ {
		step, err := plan.StepFromWorldLab(world, next, .2)
		if err != nil {
			t.Fatal(iteration, err)
		}
		again, err := plan.StepFromWorldLab(world, next, .2)
		if err != nil || again != step {
			t.Fatal("proposal advanced without fresh World input", again, err)
		}
		x, y, z := float64(step.WorldPosition[0]-world[0]), float64(step.WorldPosition[1]-world[1]), float64(step.WorldPosition[2]-world[2])
		if x*x+y*y+z*z > float64(float32(.2))*float64(float32(.2)) {
			t.Fatal("quantized XYZ overspeed")
		}
		if step.Arrived {
			arrived = true
			break
		}
		// Geometry unit test only: feed the proposed value as the NEXT input.
		// This is not a World commit, native collision or integrated scene proof.
		world, next = step.WorldPosition, step.NextPoint
	}
	if !arrived {
		t.Fatal("bounded geometry route never reached final point")
	}
	for _, bad := range []struct {
		point  [3]float32
		next   int
		travel float32
	}{
		{world, 0, .2}, {world, plan.PointCount(), .2}, {world, 1, 0}, {world, 1, 5},
		{world, 1, float32(math.NaN())}, {[3]float32{float32(math.Inf(1)), 0, 0}, 1, .2},
	} {
		if _, err := plan.StepFromWorldLab(bad.point, bad.next, bad.travel); err == nil {
			t.Fatal("unsupported step accepted", bad)
		}
	}
}
