package entity

import (
	"fmt"
	"math"
)

// OriginalSpawnOccupancySpatialQueryLab prepares39347670's bank1 query input.
// It contains no actor roster/index, visibility/death filter or completeness
// claim. A point predicate or empty caller roster cannot establish admission.
type OriginalSpawnOccupancySpatialQueryLab struct {
	candidate [3]float32
	radius    float32
}

func NewOriginalSpawnOccupancySpatialQueryLab(candidate [3]float32, capsule OriginalSpawnCapsuleLab) (OriginalSpawnOccupancySpatialQueryLab, error) {
	if _, err := NewOriginalSpawnOccupancyQueryLab(candidate, capsule, 1); err != nil {
		return OriginalSpawnOccupancySpatialQueryLab{}, err
	}
	abs := func(v float32) float32 {
		return float32(math.Float64frombits(math.Float64bits(float64(v)) & 0x7fffffffffffffff))
	}
	//393476ca..39347732: retain every f32 operation and the f64 sign-bit
	// clearing conversions. Algebraic min/max changes valid finite results.
	sum := float32(capsule.HalfHeight + capsule.CenterOffsetZ)
	sum = float32(sum + capsule.Radius)
	a := float32(sum + float32(2))
	b := abs(float32(sum - float32(2)))
	m := float32(float32(a-b) * float32(.5))
	c := abs(float32(m - float32(.1)))
	d := float32(m + float32(.1))
	radius := float32(float32(c+d) * float32(.5))
	if !finiteNumber(sum) || !finiteNumber(radius) || radius <= 0 {
		return OriginalSpawnOccupancySpatialQueryLab{}, fmt.Errorf("finite source occupancy spatial arithmetic required")
	}
	// The spatial query uses the original candidate, not collider centerZ.
	return OriginalSpawnOccupancySpatialQueryLab{candidate: candidate, radius: radius}, nil
}

func (q OriginalSpawnOccupancySpatialQueryLab) Candidate() [3]float32 { return q.candidate }
func (q OriginalSpawnOccupancySpatialQueryLab) Radius() float32       { return q.radius }
func (q OriginalSpawnOccupancySpatialQueryLab) Bank() uint8           { return 1 }

func (q OriginalSpawnOccupancySpatialQueryLab) valid() bool {
	return finiteNumber(q.radius) && q.radius > 0 && finiteNumber(q.candidate[0]) && finiteNumber(q.candidate[1]) && finiteNumber(q.candidate[2])
}

type OriginalSpawnSpatialCellRangeLab struct {
	MinX, MaxX, MinY, MaxY int32
}

// CellRange preserves39325250's inclusive XY index bounds. Configuration and
// frame are explicit: no implicit64-cell default or origin subtraction. Invalid
// conversion/overflow domains are unsupported rather than fabricated indices.
func (q OriginalSpawnOccupancySpatialQueryLab) CellRange(inverseCellSize float32, nx, ny int32) (OriginalSpawnSpatialCellRangeLab, error) {
	if !q.valid() || !finiteNumber(inverseCellSize) || inverseCellSize <= 0 || nx <= 0 || ny <= 0 {
		return OriginalSpawnSpatialCellRangeLab{}, fmt.Errorf("qualified spatial query/grid required")
	}
	index := func(position, radius float32, count int32, lower bool) (int32, error) {
		edge := float32(position + radius)
		if lower {
			edge = float32(position - radius)
		}
		product := float32(edge * inverseCellSize)
		return originalSpawnSpatialCellIndexLab(product, count)
	}
	var result OriginalSpawnSpatialCellRangeLab
	var err error
	if result.MinX, err = index(q.candidate[0], q.radius, nx, true); err != nil {
		return OriginalSpawnSpatialCellRangeLab{}, err
	}
	if result.MaxX, err = index(q.candidate[0], q.radius, nx, false); err != nil {
		return OriginalSpawnSpatialCellRangeLab{}, err
	}
	if result.MinY, err = index(q.candidate[1], q.radius, ny, true); err != nil {
		return OriginalSpawnSpatialCellRangeLab{}, err
	}
	if result.MaxY, err = index(q.candidate[1], q.radius, ny, false); err != nil {
		return OriginalSpawnSpatialCellRangeLab{}, err
	}
	return result, nil
}

func originalSpawnSpatialCellIndexLab(product float32, count int32) (int32, error) {
	if count <= 0 || !finiteNumber(product) || float64(product) < -2147483648 || float64(product) >= 2147483648 {
		return 0, fmt.Errorf("spatial cell conversion outside qualified signed32 domain")
	}
	value := int32(product) // CVTTSS2SI: truncation, not floor or round.
	if value < 0 {
		return 0, nil
	}
	if value >= count {
		return count - 1, nil
	}
	return value, nil
}

// ContainsCachedPosition preserves the strict3D cached-position test inside
// 39325250. The caller must supply its index position, not a fresher pose chosen
// silently from another authority. This method neither collects nor filters
// actors: the caller's >50 check precedes8592/model/body filters.
func (q OriginalSpawnOccupancySpatialQueryLab) ContainsCachedPosition(position [3]float32) (bool, error) {
	if !q.valid() {
		return false, fmt.Errorf("prepared source spatial query required")
	}
	var squares [3]float32
	for i, v := range position {
		if !finiteNumber(v) {
			return false, fmt.Errorf("finite cached index position required")
		}
		delta := float32(v - q.candidate[i])
		squares[i] = float32(delta * delta)
	}
	distance := float32(float32(squares[0]+squares[1]) + squares[2])
	limit := float32(q.radius * q.radius)
	if !finiteNumber(distance) || !finiteNumber(limit) {
		return false, fmt.Errorf("spatial distance arithmetic outside qualified finite domain")
	}
	return limit > distance, nil
}
