package entity

import (
	"fmt"
	"math"
)

// OriginalMoveFacingLab follows the existing C# Npc.MoveTowards primitive:
// float32 differences, double atan2/RadToDeg, float DegToRad for the pose,
// double DegToRad then float cast for the velocity, and truncating 128-step
// movement bytes. It does not use the old lab's rounded/127-step path helper.
// Call after selecting the proposed World point, toward its remaining waypoint.
// Source parity must be checked against the original SDK writer's oracle.
func OriginalMoveFacingLab(from, toward [3]float32) (rotation [3]int8, velocity [3]int16, err error) {
	for _, p := range [2][3]float32{from, toward} {
		for _, v := range p {
			if !finiteNumber(v) {
				return rotation, velocity, fmt.Errorf("finite facing positions required")
			}
		}
	}
	dx, dy := float32(toward[0]-from[0]), float32(toward[1]-from[1])
	angle := math.Mod(math.Atan2(float64(dy), float64(dx))/math.Pi*180, 360)
	radians := float32(math.Pi / 180 * angle)
	vx := float32(float32(4000) * float32(math.Cos(float64(radians))))
	vy := float32(float32(4000) * float32(math.Sin(float64(radians))))
	velocity = [3]int16{int16(vx), int16(vy), 0}
	degree := float32(float32(angle) - float32(90))
	rotation = OriginalMovementRotationLab([3]float32{0, 0, float32(float32(float32(math.Pi)/float32(180)) * degree)})
	return rotation, velocity, nil
}

// OriginalMovementRotationLab mirrors PositionAndRotation's float32 TwoPi
// subtraction and MathUtil.ConvertRadianToDirection. No nearest-step rounding.
func OriginalMovementRotationLab(radians [3]float32) (rotation [3]int8) {
	twoPi := float32(float32(math.Pi) * float32(2))
	for i, r := range radians {
		degree := float64(float32(r-twoPi)) / math.Pi * 180
		if degree < 0 {
			degree = 360 + degree
		}
		v := int8(degree / (360.0 / 128.0))
		if v > 85 {
			v = int8((degree - 360) / (360.0 / 128.0))
		}
		rotation[i] = v
	}
	return
}
