package entity

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

const Original179SelfRoamingPlacementsSHA256Lab = "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf"

type sharedSelfRoamingAreasLab struct {
	scene *placement.Scene
	areas map[uint32]*SelfRoamingWorldAreaLab
}

// SelfRoamingWorldAreaLab shares the original immutable scene span. Only its
// fixed World frame and bbox are retained; no World life or vertex copy lives
// here. This explicit portable self-area profile does not claim retail shape
// registration or the native accelerated-bin query.
type SelfRoamingWorldAreaLab struct {
	source *placement.SelfRoamingBoundaryLab
	origin [2]float32
	bounds geometry.Bounds
}

func (b *SelfRoamingWorldAreaLab) Name() string      { return b.source.Name() }
func (b *SelfRoamingWorldAreaLab) SpawnerID() uint32 { return b.source.SpawnerID() }
func (b *SelfRoamingWorldAreaLab) worldVertex(i int) (geometry.Vec3, error) {
	v, ok := b.source.Vertex(i)
	if !ok {
		return geometry.Vec3{}, fmt.Errorf("original self-area vertex unavailable")
	}
	return geometry.Vec3{X: float32(b.origin[0] + v.X), Y: float32(b.origin[1] + v.Y), Z: v.Z}, nil
}
func (b *SelfRoamingWorldAreaLab) ContainsWorld(point [3]float32) (bool, error) {
	if b == nil || b.source == nil {
		return false, fmt.Errorf("prepared self-area required")
	}
	return geometry.ContainsArchivedRoamingPolygonViewIEEE(b.source.VertexCount(), geometry.Vec3{X: point[0], Y: point[1], Z: point[2]}, &b.bounds, b.worldVertex)
}

func NewSelfRoamingWorldAreaLab(boundary *placement.SelfRoamingBoundaryLab, origin [2]float32) (*SelfRoamingWorldAreaLab, error) {
	if boundary == nil || !finiteNumber(origin[0]) || !finiteNumber(origin[1]) {
		return nil, fmt.Errorf("finite explicit self-area frame required")
	}
	b := &SelfRoamingWorldAreaLab{source: boundary, origin: origin}
	b.bounds = geometry.Bounds{Min: geometry.Vec3{X: 9999999, Y: 9999999, Z: 9999999}, Max: geometry.Vec3{X: -9999999, Y: -9999999, Z: -9999999}}
	for i := 0; i < boundary.VertexCount(); i++ {
		v, e := b.worldVertex(i)
		if e != nil || !finiteNumber(v.X) || !finiteNumber(v.Y) || !finiteNumber(v.Z) {
			return nil, fmt.Errorf("self-area World transform is unqualified")
		}
		b.bounds.Min.X = min(b.bounds.Min.X, v.X)
		b.bounds.Min.Y = min(b.bounds.Min.Y, v.Y)
		b.bounds.Min.Z = min(b.bounds.Min.Z, v.Z)
		b.bounds.Max.X = max(b.bounds.Max.X, v.X)
		b.bounds.Max.Y = max(b.bounds.Max.Y, v.Y)
		b.bounds.Max.Z = max(b.bounds.Max.Z, v.Z)
		for j := 0; j < i; j++ {
			old, _ := b.worldVertex(j)
			if old.X == v.X && old.Y == v.Y {
				return nil, fmt.Errorf("self-area World frame collapses source vertices")
			}
		}
	}
	if b.bounds.Min.X >= b.bounds.Max.X || b.bounds.Min.Y >= b.bounds.Max.Y {
		return nil, fmt.Errorf("self-area World bbox degenerate")
	}
	return b, nil
}

// PrepareSelfRoamingAreaLab authenticates every mounted path even on a cache hit,
// and verifies the descriptor against the EXISTING original initial-birth
// sampler, seed1. It does not resample positions to force a clearance success.
// The current portable laboratory frame is only original owner179. Membership
// in this immutable source grants no NPC/weapon/faction or movement authority.
func (c *Content) PrepareSelfRoamingAreaLab(input NavigationAsset, s Spawn, origin [2]float32) (*SelfRoamingWorldAreaLab, error) {
	areas, e := c.PrepareSelfRoamingAreaCohortLab(input, []Spawn{s}, origin)
	if e != nil {
		return nil, e
	}
	return areas[s.SpawnerID], nil
}

// PrepareSelfRoamingAreaCohortLab admits a bounded multiset of original births,
// not a set of unique spawner names. Multiple lives share one boundary. Each
// requested descriptor consumes one occurrence from the existing seed1 sampler;
// no sampled position or actor identity is manufactured to evade multiplicity.
// Candidate counts are preparation scratch and are never retained per life.
func (c *Content) PrepareSelfRoamingAreaCohortLab(input NavigationAsset, spawns []Spawn, origin [2]float32) (map[uint32]*SelfRoamingWorldAreaLab, error) {
	if c == nil || input.SHA256 != Original179SelfRoamingPlacementsSHA256Lab || origin != ([2]float32{14336, 13312}) || len(spawns) == 0 || len(spawns) > 127 {
		return nil, fmt.Errorf("explicit original179 ungrouped self-area source/frame required")
	}
	for _, s := range spawns {
		if s.GroupType != 0 || s.GroupID != 0 || s.GroupMember != 0 {
			return nil, fmt.Errorf("original self-area cohort cannot introduce groups")
		}
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	if c.selfRoamingAreas == nil {
		scene, e := placement.Load(input.Path, input.SHA256)
		if e != nil {
			return nil, e
		}
		c.selfRoamingAreas = &sharedSelfRoamingAreasLab{scene: scene, areas: make(map[uint32]*SelfRoamingWorldAreaLab)}
	} else if e := asset.Verify(input.Path, input.SHA256, placement.MaxBytes); e != nil {
		return nil, e
	}
	shared := c.selfRoamingAreas
	remaining := make(map[uint32]map[Spawn]int)
	areas := make(map[uint32]*SelfRoamingWorldAreaLab)
	for _, s := range spawns {
		counts := remaining[s.SpawnerID]
		if counts == nil {
			p, ok := shared.scene.Find(s.SpawnerID)
			if !ok || p.SpawnerType != s.SpawnerType {
				return nil, fmt.Errorf("original self-area spawner missing or changed")
			}
			candidates, _, reason, e := c.initialPlacement(shared.scene, p, 1, 1)
			if e != nil || reason != "eligible" {
				return nil, fmt.Errorf("original initial self-area birth is not eligible: %s (%v)", reason, e)
			}
			counts = make(map[Spawn]int, len(candidates))
			for _, candidate := range candidates {
				counts[candidate]++
			}
			remaining[s.SpawnerID] = counts
		}
		if counts[s] <= 0 {
			return nil, fmt.Errorf("self-area cohort descriptor or multiplicity differs from original seed1 sampler")
		}
		counts[s]--
		if areas[s.SpawnerID] != nil {
			continue
		}
		if existing := shared.areas[s.SpawnerID]; existing != nil {
			areas[s.SpawnerID] = existing
			continue
		}
		boundary, e := placement.NewSelfRoamingBoundaryLab(shared.scene, s.SpawnerID)
		if e != nil {
			return nil, e
		}
		world, e := NewSelfRoamingWorldAreaLab(boundary, origin)
		if e != nil {
			return nil, e
		}
		areas[s.SpawnerID] = world
	}
	// Publish only when the entire requested multiset was authenticated.
	for id, world := range areas {
		shared.areas[id] = world
	}
	return areas, nil
}
