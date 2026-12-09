package entity

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

// OriginalGroundRoamingXYLab follows x2ai.lua CalcNextRoamingPosition:
// separate X/Y draws around the retained idle position, not the moving actor.
// Lua adds the f32 position values as doubles; the terrain/refpoint API receives
// the resulting Vec3 as f32. This is ground-only: it grants no underwater branch,
// group formation, native RNG stream, path clearance or World movement.
func OriginalGroundRoamingXYLab(idle [3]float32, distances [2]float64, draws [2]float64) ([3]float32, error) {
	var result [3]float32
	for _, v := range idle {
		if !finiteNumber(v) {
			return result, fmt.Errorf("finite original roaming idle position required")
		}
	}
	x, err := OriginalRoamingOffsetLab(distances, draws[0])
	if err != nil {
		return result, err
	}
	y, err := OriginalRoamingOffsetLab(distances, draws[1])
	if err != nil {
		return result, err
	}
	result = [3]float32{float32(float64(idle[0]) + x), float32(float64(idle[1]) + y), idle[2]}
	for _, v := range result {
		if !finiteNumber(v) {
			return [3]float32{}, fmt.Errorf("roaming Vec3 overflows its original f32 API")
		}
	}
	return result, nil
}

// ApplyOriginalGroundRoamingTerrainLab preserves BOTH strict Lua comparisons.
// A lower floor does not lower the reference. A floor exactly maxDist above the
// original Z is not accepted. Grounded path points remain a separate query.
func ApplyOriginalGroundRoamingTerrainLab(point [3]float32, distances [2]float64, terrain float32) ([3]float32, error) {
	if _, err := OriginalRoamingOffsetLab(distances, .5); err != nil {
		return [3]float32{}, err
	}
	for _, v := range point {
		if !finiteNumber(v) {
			return [3]float32{}, fmt.Errorf("finite roaming reference required")
		}
	}
	if !finiteNumber(terrain) {
		return [3]float32{}, fmt.Errorf("unavailable original source terrain")
	}
	if point[2] < terrain && float64(terrain)-distances[1] < float64(point[2]) {
		point[2] = terrain
	}
	return point, nil
}

type GroundRoamingCandidateLab struct {
	Reference [3]float32
	Route     *GroundRouteCandidateLab
}

// Reuses the existing shared terrain, model, mesh and static queries. No new
// actor store or straight-line fallback. WorldStart is the current confirmed
// pose; idle is the original retained anchor. Ground-route offset and exact
// quantized-step gates remain the same as chase/return.
func (p *GroundRoutePlannerLab) PlanOriginalGroundRoamingLab(request GroundRouteRequestLab,
	idle [3]float32, distances [2]float64, draws [2]float64) (GroundRoamingCandidateLab, error) {
	point, err := p.OriginalGroundRoamingReferenceLab(idle, distances, draws)
	if err != nil {
		return GroundRoamingCandidateLab{}, err
	}
	request.WorldGoal = geometry.Vec2{X: point[0], Y: point[1]}
	route, err := p.Plan(request)
	if err != nil {
		return GroundRoamingCandidateLab{}, err
	}
	return GroundRoamingCandidateLab{Reference: point, Route: route}, nil
}

// OriginalGroundRoamingReferenceLab evaluates the original refpoint at cycle
// construction. A later approach plans from the CURRENT confirmed pose, rather
// than retaining a path computed before the blocking pre-wait elapsed.
func (p *GroundRoutePlannerLab) OriginalGroundRoamingReferenceLab(idle [3]float32, distances [2]float64, draws [2]float64) ([3]float32, error) {
	if p == nil || p.environment == nil {
		return [3]float32{}, fmt.Errorf("prepared original roaming planner required")
	}
	point, err := OriginalGroundRoamingXYLab(idle, distances, draws)
	if err != nil {
		return [3]float32{}, err
	}
	height, ok := p.environment.height(geometry.Vec2{X: point[0], Y: point[1]})
	if !ok {
		return [3]float32{}, fmt.Errorf("roaming reference outside supported original terrain")
	}
	point, err = ApplyOriginalGroundRoamingTerrainLab(point, distances, height)
	if err != nil {
		return [3]float32{}, err
	}
	return point, nil
}
