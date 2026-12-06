package entity

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

// BirthUnit is source provenance for one population unit. A group is one unit
// and several actors. Anchor Z remains the source surface: native floor/occupancy
// correction is deliberately not claimed by this initial-lifecycle laboratory.
type BirthUnit struct {
	SpawnerID              uint32
	Member, Point          uint8
	Triangle               uint16
	Area                   bool
	Anchor                 [3]float32
	Heading                float32
	Barycentric            [3]float32
	GroupID, GroupType     uint32
	MoveLeader             uint8
	FirstRequest, Requests int
}
type birthChoice struct {
	index  uint8
	id     uint32
	group  bool
	weight float32
	roster GroupView
}

// PlanInitialPopulation expands the complete statically active birth set, not
// AI, collision, timed activation or respawn. Native member/geometry bucket
// indices are retained; actor identities are never synthesized into those fields.
func (c *Content) PlanInitialPopulation(scene *placement.Scene, seed uint64) (PopulationPlan, error) {
	plan := PopulationPlan{Summary: PopulationSummary{Placements: scene.Count(), SourcePoints: scene.PointCount(), SourceTriangles: scene.TriangleCount(), SourcePaths: scene.PathCount(), Seed: seed, Reasons: map[string]int{}}, Decisions: make([]PlacementDecision, 0, scene.Count())}
	for row := 0; row < scene.Count(); row++ {
		p, _ := scene.Placement(row)
		if p.Area {
			plan.Summary.AreaPlacements++
		} else {
			plan.Summary.PointPlacements++
		}
		spawns, units, reason, err := c.initialPlacement(scene, p, seed, uint32(plan.Summary.GroupInstances+1))
		if err != nil {
			return PopulationPlan{}, err
		}
		plan.Decisions = append(plan.Decisions, PlacementDecision{p.ID, p.SpawnerType, reason})
		plan.Summary.Reasons[reason]++
		if reason != "eligible" {
			plan.Summary.Excluded++
			continue
		}
		plan.Summary.Eligible++
		if len(plan.Spawns)+len(spawns) > MaxLabActors {
			return PopulationPlan{}, fmt.Errorf("initial birth requires more than %d actors; no partial population published", MaxLabActors)
		}
		for i := range units {
			units[i].FirstRequest += len(plan.Spawns)
			if units[i].GroupType != 0 {
				plan.Summary.GroupInstances++
			}
		}
		plan.Spawns = append(plan.Spawns, spawns...)
		plan.Units = append(plan.Units, units...)
		plan.Summary.PopulationUnits += len(units)
	}
	plan.Summary.Actors = len(plan.Spawns)
	return plan, nil
}
func (c *Content) initialPlacement(scene *placement.Scene, p placement.Placement, seed uint64, nextGroup uint32) ([]Spawn, []BirthUnit, string, error) {
	fail := func(reason string) ([]Spawn, []BirthUnit, string, error) { return nil, nil, reason, nil }
	row, ok := c.spawners.FindID(int64(p.SpawnerType))
	if !ok {
		return fail("missing_spawner_template")
	}
	active, err := sourceBool(c.spawners, row, "activation_state")
	if err != nil {
		return fail("invalid_activation_field")
	}
	if !active {
		return fail("activation_signal_pending")
	}
	for _, name := range []string{"startTime", "endTime", "destroyTime"} {
		v, err := number(c.spawners, row, name)
		if err != nil {
			return fail("invalid_time_field")
		}
		if v != 0 {
			return fail("timed_lifecycle_pending")
		}
	}
	count, err := integer(c.spawners, row, "maxPopulation")
	if err != nil || count == 0 {
		return fail("invalid_population_field")
	}
	if count > MaxLabActors {
		return nil, nil, "", fmt.Errorf("placement %d exceeds birth actor budget", p.ID)
	}
	if p.PointCount > 256 || p.TriangleCount > 65536 {
		return fail("geometry_index_width_pending")
	}
	start := sort.Search(len(c.index), func(i int) bool { return c.index[i].spawner >= p.SpawnerType })
	end := sort.Search(len(c.index), func(i int) bool { return c.index[i].spawner > p.SpawnerType })
	if start == end || end-start > 256 {
		return fail("member_index_width_or_missing")
	}
	choices := make([]birthChoice, end-start)
	var weightSum float32
	for i := range choices {
		memberRow := int(c.index[start+i].row)
		kind, e := c.members.Get(memberRow, "member_type")
		if e != nil || !kind.Valid || kind.Kind != catalog.Text || (kind.Text != "Npc" && kind.Text != "NpcGroup") {
			return fail("invalid_member_type")
		}
		id, e := integer(c.members, memberRow, "member_id")
		if e != nil || id == 0 {
			return fail("invalid_member_identity")
		}
		weight, e := number(c.members, memberRow, "weight")
		if e != nil || weight < 0 {
			return fail("invalid_member_weight")
		}
		choice := birthChoice{index: uint8(i), id: id, weight: weight, group: kind.Text == "NpcGroup"}
		if choice.group {
			choice.roster, e = c.Group(id)
			if e != nil {
				return fail("group_descriptor_pending")
			}
			leaders, moving := 0, 0
			for j := 0; j < choice.roster.Count(); j++ {
				m, e := choice.roster.Member(j)
				if e != nil {
					return fail("group_member_descriptor_pending")
				}
				if m.Leader {
					leaders++
				}
				if m.MoveLeader {
					moving++
				}
				if _, e = c.birthScale(m.NPCID); e != nil {
					return fail("group_npc_dependency_pending")
				}
			}
			if leaders != 1 || moving != 1 {
				return fail("group_leader_contract_pending")
			}
		} else if _, e := c.birthScale(id); e != nil {
			return fail("npc_dependency_pending")
		}
		choices[i] = choice
		weightSum += weight
	}
	if weightSum <= 0 || math.IsInf(float64(weightSum), 0) {
		return fail("invalid_member_weight_sum")
	}
	weights := make([]float32, len(choices))
	memberCounts := make([]int, len(choices))
	for i := range choices {
		weights[i] = choices[i].weight / weightSum
	}
	triangleRates := make([]float32, int(p.TriangleCount))
	triangleCounts := make([]int, len(triangleRates))
	for i := range triangleRates {
		tri, _ := scene.Triangle(int(p.TriangleStart) + i)
		if tri.Rate < 0 {
			return fail("invalid_triangle_rate")
		}
		triangleRates[i] = tri.Rate
	}
	if p.Area {
		var sum float32
		for _, v := range triangleRates {
			sum += v
		}
		if sum <= 0 || math.IsInf(float64(sum), 0) {
			return fail("invalid_triangle_rate_sum")
		}
	}
	random := rand.New(rand.NewPCG(seed, uint64(p.ID)))
	var spawns []Spawn
	var units []BirthUnit
	for n := 0; n < int(count); n++ {
		at := selectBirthMember(weights, memberCounts, n, random)
		choice := choices[at]
		u := BirthUnit{SpawnerID: p.ID, Member: choice.index, Area: p.Area, FirstRequest: len(spawns)}
		if p.Area {
			triIndex := selectBirthTriangle(triangleRates, triangleCounts, n, random)
			tri, _ := scene.Triangle(int(p.TriangleStart) + triIndex)
			u.Triangle = uint16(triIndex)
			u.Anchor, u.Barycentric = sampleBirthTriangle(tri, random)
			u.Heading = float32(random.Uint64N(360)) * float32(math.Pi/180)
			triangleCounts[triIndex]++
		} else {
			candidate := int(random.Uint64N(uint64(p.PointCount)))
			point, _ := scene.Point(int(p.PointStart) + candidate)
			u.Point = uint8(candidate)
			u.Anchor = [3]float32{point.Position.X, point.Position.Y, point.Position.Z}
			u.Heading = point.Heading
		}
		if choice.group {
			u.GroupType = choice.id
			u.GroupID = nextGroup
			nextGroup++
			for j := 0; j < choice.roster.Count(); j++ {
				m, _ := choice.roster.Member(j)
				if m.MoveLeader {
					u.MoveLeader = uint8(j)
				}
			}
			reference, _ := choice.roster.Member(int(u.MoveLeader))
			for j := 0; j < choice.roster.Count(); j++ {
				member, _ := choice.roster.Member(j)
				position := rotateBirthFormation(u.Anchor, u.Heading, reference.Offset, member.Offset)
				s := c.birthSpawn(p, u, member.NPCID, position)
				s.GroupMember = uint8(j)
				if err := c.ValidateSpawn(s); err != nil {
					return fail("invalid_group_birth_contract")
				}
				spawns = append(spawns, s)
			}
		} else {
			s := c.birthSpawn(p, u, choice.id, u.Anchor)
			if err := c.ValidateSpawn(s); err != nil {
				return fail("invalid_birth_contract")
			}
			spawns = append(spawns, s)
		}
		if len(spawns) > MaxLabActors {
			return nil, nil, "", fmt.Errorf("placement %d exceeds birth actor budget", p.ID)
		}
		u.Requests = len(spawns) - u.FirstRequest
		units = append(units, u)
		memberCounts[at]++
	}
	return spawns, units, "eligible", nil
}
func (c *Content) birthScale(id uint32) (float32, error) {
	row, ok := c.npcs.FindID(int64(id))
	if !ok {
		return 0, fmt.Errorf("NPC missing")
	}
	scale, err := number(c.npcs, row, "scale")
	if err != nil || scale <= 0 {
		return 0, fmt.Errorf("NPC scale missing")
	}
	return scale, nil
}
func (c *Content) birthSpawn(p placement.Placement, u BirthUnit, id uint32, position [3]float32) Spawn {
	scale, _ := c.birthScale(id)
	return Spawn{SpawnerID: p.ID, SpawnerType: p.SpawnerType, Member: u.Member, Part: u.Point, Table: u.Triangle, TemplateID: id, GroupType: u.GroupType, GroupID: u.GroupID, X: position[0], Y: position[1], Z: position[2], Heading: u.Heading, Scale: scale}
}
func selectBirthMember(weights []float32, counts []int, total int, random *rand.Rand) int {
	if total == 0 {
		roll, sum := random.Float32(), float32(0)
		for i, w := range weights {
			sum += w
			if w > 0 && roll <= sum {
				return i
			}
		}
		for i := len(weights) - 1; i >= 0; i-- {
			if weights[i] > 0 {
				return i
			}
		}
	}
	best, score := 0, float32(math.Float32frombits(0x00800000))
	for i, w := range weights {
		d := w - float32(counts[i])/float32(total)
		if score < d {
			best, score = i, d
		}
	}
	return best
}
func selectBirthTriangle(rates []float32, counts []int, total int, random *rand.Rand) int {
	best, score := 0, float32(math.Float32frombits(0x00800000))
	for i, rate := range rates {
		d := rate
		if total > 0 {
			d -= float32(counts[i]) / float32(total)
		}
		// Preserve the observed native comparison and stored deficit separately.
		if score < d+random.Float32()*0.001 {
			best, score = i, d
		}
	}
	return best
}
func sampleBirthTriangle(t placement.Triangle, random *rand.Rand) ([3]float32, [3]float32) {
	a, b := random.Float32(), random.Float32()
	if a > b {
		a, b = b, a
	}
	w := [3]float32{a, b - a, 1 - b}
	return [3]float32{t.C.X*w[2] + t.A.X*w[0] + t.B.X*w[1], t.C.Y*w[2] + t.A.Y*w[0] + t.B.Y*w[1], t.C.Z*w[2] + t.A.Z*w[0] + t.B.Z*w[1]}, w
}
func rotateBirthFormation(anchor [3]float32, heading float32, reference, member [3]float32) [3]float32 {
	dx, dy := member[0]-reference[0], member[1]-reference[1]
	dz := member[2] - reference[2]
	sin, cos := math.Sincos(float64(heading))
	x, y := dx*float32(cos)-dy*float32(sin), dx*float32(sin)+dy*float32(cos)
	return [3]float32{anchor[0] + x, anchor[1] + y, anchor[2] + dz}
}
