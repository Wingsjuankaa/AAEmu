package entity

import (
	"math/rand/v2"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

// PopulationSummary is coverage of a declared profile, never native population
// equivalence. World still decides whether a request receives an NPC snapshot.
type PopulationSummary struct {
	Placements, PointPlacements, AreaPlacements, SourcePoints, SourceTriangles, SourcePaths int
	Eligible, Excluded                                                                      int
	Seed                                                                                    uint64
	Reasons                                                                                 map[string]int
	Actors, PopulationUnits, GroupInstances                                                 int
}
type PlacementDecision struct {
	SpawnerID, SpawnerType uint32
	Reason                 string
}
type PopulationPlan struct {
	Spawns    []Spawn
	Summary   PopulationSummary
	Decisions []PlacementDecision
	Units     []BirthUnit `json:",omitempty"`
}

// PlanOrdinaryPopulation closes one-actor placement identity only. Unsupported
// lifecycle, weighted members, groups and area population are reported for every
// placement, not expanded as guessed NPCs or discarded from the coverage count.
func (c *Content) PlanOrdinaryPopulation(scene *placement.Scene, seed uint64) PopulationPlan {
	result := PopulationPlan{Summary: PopulationSummary{Placements: scene.Count(), SourcePoints: scene.PointCount(), SourceTriangles: scene.TriangleCount(), SourcePaths: scene.PathCount(), Seed: seed, Reasons: map[string]int{}}, Decisions: make([]PlacementDecision, 0, scene.Count())}
	for row := 0; row < scene.Count(); row++ {
		p, _ := scene.Placement(row)
		if p.Area {
			result.Summary.AreaPlacements++
		} else {
			result.Summary.PointPlacements++
		}
		spawn, reason := c.ordinaryPlacement(scene, p, seed)
		result.Decisions = append(result.Decisions, PlacementDecision{p.ID, p.SpawnerType, reason})
		result.Summary.Reasons[reason]++
		if reason == "eligible" {
			result.Spawns = append(result.Spawns, spawn)
			result.Summary.Eligible++
		} else {
			result.Summary.Excluded++
		}
	}
	result.Summary.Actors = len(result.Spawns)
	result.Summary.PopulationUnits = len(result.Spawns)
	return result
}
func (c *Content) ordinaryPlacement(scene *placement.Scene, p placement.Placement, seed uint64) (Spawn, string) {
	fail := func(reason string) (Spawn, string) { return Spawn{}, reason }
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
	start := sort.Search(len(c.index), func(i int) bool { return c.index[i].spawner >= p.SpawnerType })
	end := sort.Search(len(c.index), func(i int) bool { return c.index[i].spawner > p.SpawnerType })
	if end == start {
		return fail("missing_member")
	}
	if end-start != 1 {
		return fail("weighted_members_pending")
	}
	memberRow := int(c.index[start].row)
	kind, err := c.members.Get(memberRow, "member_type")
	if err != nil || !kind.Valid || kind.Kind != catalog.Text {
		return fail("invalid_member_type")
	}
	if kind.Text == "NpcGroup" {
		return fail("group_bindings_pending")
	}
	if kind.Text != "Npc" {
		return fail("unknown_member_type")
	}
	weight, err := number(c.members, memberRow, "weight")
	if err != nil || weight <= 0 {
		return fail("nonpositive_or_missing_weight")
	}
	count, err := integer(c.spawners, row, "maxPopulation")
	if err != nil {
		return fail("invalid_population_field")
	}
	if count != 1 {
		return fail("population_indices_pending")
	}
	if p.Area {
		return fail("area_placement_pending")
	}
	template, err := integer(c.members, memberRow, "member_id")
	if err != nil || template == 0 {
		return fail("invalid_npc_identity")
	}
	npcRow, ok := c.npcs.FindID(int64(template))
	if !ok {
		return fail("missing_npc_template")
	}
	scale, err := number(c.npcs, npcRow, "scale")
	if err != nil || scale <= 0 {
		return fail("invalid_npc_scale")
	}
	// A stable per-placement stream is a Go replay policy. C# also draws one
	// candidate per actor; matching its RNG sequence or native timing is not claimed.
	random := rand.New(rand.NewPCG(seed, uint64(p.ID)))
	candidate := random.Uint64N(uint64(p.PointCount))
	point, ok := scene.Point(int(p.PointStart + uint32(candidate)))
	if !ok {
		return fail("invalid_point_range")
	}
	s := Spawn{SpawnerID: p.ID, SpawnerType: p.SpawnerType, TemplateID: template, Scale: scale, X: point.Position.X, Y: point.Position.Y, Z: point.Position.Z, Heading: point.Heading}
	if err := c.ValidateSpawn(s); err != nil {
		return fail("invalid_ambient_contract")
	}
	return s, "eligible"
}
