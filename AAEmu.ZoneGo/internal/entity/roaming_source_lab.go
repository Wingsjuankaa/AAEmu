package entity

import (
	"fmt"
	"math"
)

// NormalizeOriginalRoamingDistancesLab implements X2AI:InitRoamingDistance
// from original r575 x2ai.lua, with its matching Bin64 arithmetic/branch order.
// nil means the Lua field is absent. Values are copied, never retained by alias.
// This arithmetic alone does not admit an AI family, an RNG stream, movement,
// water/floor queries, group formation or a native goal-pipe timeout.
func NormalizeOriginalRoamingDistancesLab(minimum, maximum *float64) ([2]float64, error) {
	r := [2]float64{1, 6}
	if minimum != nil {
		r[0] = *minimum
	}
	if maximum != nil {
		r[1] = *maximum
	}
	if !finiteRoamingNumber(r[0]) || !finiteRoamingNumber(r[1]) {
		return [2]float64{}, fmt.Errorf("finite original roaming distances required")
	}
	if r[0] < 1 {
		r[0] = 1
	}
	if r[1] < r[0]+1 {
		r[1] = r[0] + 1
	}
	if !finiteRoamingNumber(r[1]) {
		return [2]float64{}, fmt.Errorf("roaming distance overflow")
	}
	return r, nil
}

// OriginalRoamingOffsetLab implements GetRoamingDistance for one supplied unit
// random draw. X and Y use independent calls; this is not a uniform disc/radius
// sample. Do not replace the strict negative branch or remap the midpoint.
// The random generator and its endpoint reachability are not asserted here.
func OriginalRoamingOffsetLab(distances [2]float64, random float64) (float64, error) {
	if !finiteRoamingNumber(distances[0]) || !finiteRoamingNumber(distances[1]) ||
		distances[0] < 1 || distances[1] < distances[0]+1 || !finiteRoamingNumber(random) || random < 0 || random > 1 {
		return 0, fmt.Errorf("normalized roaming distances and unit random draw required")
	}
	// Explicit conversions preserve the separate Lua SUB/SUB/MUL/ADD steps;
	// Go must not contract the final multiply/add into an FMA.
	centered := float64(random - 0.5)
	span := float64(distances[1] - distances[0])
	delta := float64(centered * span)
	if delta < 0 {
		delta -= distances[0]
	} else {
		delta += distances[0]
	}
	if !finiteRoamingNumber(delta) {
		return 0, fmt.Errorf("roaming offset overflow")
	}
	return delta, nil
}

func finiteRoamingNumber(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
