package entity

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// GroundRouteStepLab is a proposal from a confirmed WORLD position. It has no
// timer, actor store or progress commit; ACK alone cannot advance NextPoint.
type GroundRouteStepLab struct {
	WorldPosition [3]float32
	NextPoint     int
	Arrived       bool
}

// StepFromWorldLab advances toward at most ONE remaining waypoint. World
// recapture supplies every new start; elapsed time/path-distance prediction is
// deliberately absent. The caller derives maxTravel from fresh original speed
// and a bounded tick, then checks the EXACT quantized segment against geometry.
func (p *GroundRouteCandidateLab) StepFromWorldLab(world [3]float32, nextPoint int, maxTravel float32) (GroundRouteStepLab, error) {
	var step GroundRouteStepLab
	if p == nil || p.path == nil || nextPoint < 1 || nextPoint >= p.PointCount() || !finiteNumber(maxTravel) || maxTravel <= 0 || maxTravel > 4 {
		return step, fmt.Errorf("bounded World route step required")
	}
	for _, v := range world {
		if !finiteNumber(v) {
			return step, fmt.Errorf("finite confirmed World point required")
		}
	}
	// MovePosition XY resolution is 8/4096 m. This tolerance only recognizes a
	// recaptured quantized waypoint; it grants no clearance for cutting a corner.
	const tolerance = 2.0 * 8.0 / 4096.0
	for {
		goal, err := p.Point(nextPoint)
		if err != nil {
			return step, err
		}
		dx, dy := float64(goal[0]-world[0]), float64(goal[1]-world[1])
		distance := math.Hypot(dx, dy)
		if distance <= tolerance {
			if math.Abs(float64(goal[2]-world[2])) > .01 {
				return step, fmt.Errorf("waypoint height differs from source-offset route")
			}
			if nextPoint == p.PointCount()-1 {
				return GroundRouteStepLab{world, nextPoint, true}, nil
			}
			nextPoint++
			continue
		}
		// Reserve a bound for position quantization rather than granting an
		// overspeed tolerance at World. Steep terrain may require a smaller
		// step: bounded backoff checks the final XYZ displacement itself.
		travel := math.Min(float64(maxTravel)-tolerance, distance)
		for attempt := 0; attempt < 8 && travel > 0; attempt++ {
			point := geometry.Vec2{X: world[0] + float32(dx/distance*travel), Y: world[1] + float32(dy/distance*travel)}
			position, err := p.sample(point)
			if err != nil {
				return step, err
			}
			encoded, err := wire.EncodePosition(position[0], position[1], position[2])
			if err != nil {
				return step, err
			}
			q := wire.NewDecoder(encoded[:]).Position()
			position = [3]float32{q.X, q.Y, q.Z}
			if position[0] == world[0] && position[1] == world[1] {
				return step, fmt.Errorf("step below position quantization")
			}
			x, y, z := float64(position[0]-world[0]), float64(position[1]-world[1]), float64(position[2]-world[2])
			if x*x+y*y+z*z <= float64(maxTravel)*float64(maxTravel) {
				return GroundRouteStepLab{position, nextPoint, false}, nil
			}
			travel *= .5
		}
		return step, fmt.Errorf("no bounded source-ground step")
	}
}
