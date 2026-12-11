package lab

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

const runtimeRoaming3497Policy = "world-idle-roaming3497-lab-v1"
const runtimeReactiveRoaming3497Policy = "world-single-damage-roaming3497-lab-v1"
const runtimeAggressiveRoamingPolicy = "world-near-aggressive-roaming1598-lab-v1"

func aggressiveRoaming(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeAggressiveRoamingPolicy
}

func originalAggressive1598Spawn(s entity.Spawn) bool {
	return s == (entity.Spawn{SpawnerID: 36554, SpawnerType: 1574, TemplateID: 1598, X: 1711.45, Y: 2395.69, Z: 131.859, Heading: .837758, Scale: 1})
}

// Only the two previously qualified original neighbors may increase the owner
// bound. Derive this from all descriptors AND their policies before partitioning;
// a larger capacity alone never admits another Player or an unknown NPC.
func qualifiedAggressiveNeighborOwner(z RuntimeAssignment, base *RuntimeSceneConfig, selected map[uint32]*RuntimeSceneConfig) bool {
	if z.ZoneID != 149 || z.Capacity != 3 || len(z.Spawns) != 2 {
		return false
	}
	var aggressive, passive *RuntimeSceneConfig
	for _, s := range z.Spawns {
		c := base
		if override := selected[s.SpawnerID]; override != nil {
			c = override
		}
		if c == nil || c.Roaming == nil || c.Navigation == nil || c.DeathRespawn {
			return false
		}
		if originalAggressive1598Spawn(s) && aggressiveRoaming(c) && c.Roaming.IdleSource.SHA256 == entity.SharedAggressiveSoloRoamingSourceSHA256Lab {
			aggressive = c
		} else if s == (entity.Spawn{SpawnerID: 36555, SpawnerType: 1575, TemplateID: 1599, X: 1700.55, Y: 2384.93, Z: 132.64, Heading: .837758, Scale: 1}) && reactiveRoaming3497(c) && c.Roaming.IdleSource.SHA256 == entity.SharedSoloRoamingArmedSourceSHA256Lab {
			passive = c
		} else {
			return false
		}
	}
	return aggressive != nil && passive != nil && aggressive.StaticSource == passive.StaticSource && aggressive.StaticSpec == passive.StaticSpec &&
		aggressive.Navigation.NetMission == passive.Navigation.NetMission && aggressive.Navigation.Vertices == passive.Navigation.Vertices &&
		aggressive.Navigation.Terrain == passive.Navigation.Terrain && aggressive.Navigation.Block == passive.Navigation.Block && aggressive.Navigation.Cell == passive.Navigation.Cell
}

func reactiveRoaming3497(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeReactiveRoaming3497Policy
}

// This is the exact typed source built from pinned full87531 by the existing
// AI compiler and closed against Native39265e50/39354860/31163974. Pinning the
// entire artifact also preserves explicit empty vs missing lists and source
// provenance; it cannot turn changed or unknown input into an empty-list default.
const runtimeRoaming3497IdleSourceSHA = "ec96f6a9de823b866b734c980ef410f0299b2e7ad53d3ad019956ea0b0d0b581"

type RuntimeSceneRoamingConfig struct {
	SelfArea   *RuntimeSelfRoamingAreaConfig `json:"self_area,omitempty"`
	IdleSource entity.NavigationAsset        `json:"idle_source"`
	LuaSeed    *uint32                       `json:"lua_seed"`
	CrySeed    *uint32                       `json:"cry_seed"`
}

// Explicit seeds preserve producer arithmetic and order. They are not an
// assertion about an old native process's wallclock, TLS or other consumers.
type runtimeRoamingStreams struct {
	lua entity.OriginalLuaRoamingRandomLab
	cry entity.OriginalCryRandomLab
}

func newRuntimeRoamingStreams(c *RuntimeSceneConfig) *runtimeRoamingStreams {
	if c == nil || c.Roaming == nil {
		return nil
	}
	return &runtimeRoamingStreams{entity.NewOriginalLuaRoamingRandomLab(*c.Roaming.LuaSeed), entity.NewOriginalCryRandomLab(*c.Roaming.CrySeed)}
}

// Existing015014 archived geometry, retaining every listed part without class
// exclusions. This exact budget artifact grants no other archive/fresh profile.
func qualifiedGroundArchivedPhysics(c *RuntimeSceneConfig) bool {
	const sourceSHA = "e7b9583ae2bc384950eaf7c3c8e886bb4ec2b3bd49f7651b2b00ba26cb567435"
	return c != nil && c.Roaming != nil && c.Roaming.IdleSource.SHA256 == entity.SharedGroundSoloRoamingSourceSHA256Lab &&
		c.StaticSource.SHA256 == sourceSHA && c.StaticSpec.SHA256 == sourceSHA &&
		c.StaticSpec.Records == 580 && c.StaticSpec.Parts == 1024 && c.StaticSpec.QueryEntityMask == 0 && c.StaticSpec.PartSelectionProfile == "" &&
		c.StaticSpec.WorldMin == (geometry.Vec2{X: 15360, Y: 14336}) && c.StaticSpec.WorldMax == (geometry.Vec2{X: 16384, Y: 15360})
}

func prepareRuntimeRoaming3497(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	r := c.Roaming
	// Source membership cannot cross the passive/aggressive policy boundary.
	if aggressiveRoaming(c) != (r != nil && r.IdleSource.SHA256 == entity.SharedAggressiveSoloRoamingSourceSHA256Lab) {
		return fmt.Errorf("aggressive roaming requires its separately qualified acquisition policy and source")
	}
	combat := reactiveRoaming3497(c) || aggressiveRoaming(c)
	sharedCombat := r != nil && (r.IdleSource.SHA256 == entity.SharedSoloRoamingArmedSourceSHA256Lab || entity.IsSharedSoloRoamingFistSourceSHA256Lab(r.IdleSource.SHA256) || r.IdleSource.SHA256 == entity.SharedAggressiveSoloRoamingSourceSHA256Lab)
	basicRange := float32(4) // Existing exact original3497/armed compatibility.
	if r != nil && entity.IsSharedSoloRoamingFistSourceSHA256Lab(r.IdleSource.SHA256) {
		basicRange = 3
	}
	// Strict v2 is valid without an unrelated fir binding. Shared reactive
	// admission additionally requires the original source-joined weapon or explicit-empty-hand subset.
	sharedWithoutAuxiliary := r != nil && entity.IsSharedSoloRoamingSourceSHA256Lab(r.IdleSource.SHA256) &&
		(!combat || sharedCombat) && c.StaticSpec.PartSelectionProfile == "" && (c.StaticSpec.QueryEntityMask == geometry.StaticMotionEntityMaskLab || qualifiedGroundArchivedPhysics(c))
	if r == nil || c.HoldPosition != nil || r.LuaSeed == nil || r.CrySeed == nil ||
		(r.IdleSource.SHA256 != runtimeRoaming3497IdleSourceSHA && !entity.IsSharedSoloRoamingSourceSHA256Lab(r.IdleSource.SHA256)) ||
		(!combat && (c.BasicSkillID != 0 || c.BasicMaxRange != 0) ||
			combat && (c.BasicSkillID != 2 || c.BasicMaxRange != basicRange)) || (c.DeathRespawn && !reactiveRoaming3497(c)) || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		(!geometry.IsStaticMotionAuxiliaryProfileLab(c.StaticSpec.PartSelectionProfile) && !sharedWithoutAuxiliary) {
		return fmt.Errorf("explicit original roaming source, seeds and qualified ground query profile required")
	}
	var shared *entity.SharedSoloRoamingSourceLab
	if entity.IsSharedSoloRoamingSourceSHA256Lab(r.IdleSource.SHA256) {
		var err error
		shared, err = content.LoadSharedSoloRoamingSourceLab(r.IdleSource)
		if err != nil {
			return err
		}
	} else {
		if _, err := asset.Read(r.IdleSource.Path, r.IdleSource.SHA256, 16384); err != nil {
			return err
		}
	}
	for _, zone := range zones {
		if aggressiveRoaming(c) {
			// First integrated representative only. The other23 definitions are
			// source coverage, not a grant to simulate additional placements.
			if zone.ZoneID != 149 || len(zone.Spawns) != 1 || (zone.Capacity != 2 && !(zone.Capacity == 3 && zone.qualifiedAggressiveNeighbor)) {
				return fmt.Errorf("aggressive scene requires original1598 and one Player in owner149")
			}
			s := zone.Spawns[0]
			if !originalAggressive1598Spawn(s) {
				return fmt.Errorf("aggressive scene requires exact original1598/36554 point")
			}
		}
		if (shared == nil || reactiveRoaming3497(c) && !sharedCombat) && zone.ZoneID != 179 {
			return fmt.Errorf("original3497 source belongs to owner179")
		}
		for _, spawn := range zone.Spawns {
			if shared != nil {
				if err := content.ValidateSharedSoloRoamingSpawnLab(spawn, shared); err != nil {
					return err
				}
			}
			// Full idle membership cannot grant reactive combat. Only the
			// separately source-joined combat subset can leave the legacy exact
			// descriptor, with all current World credit/weapon/faction gates.
			if shared == nil || reactiveRoaming3497(c) && !sharedCombat {
				if err := content.ValidateOriginalRoaming3497Lab(spawn); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Explicit portable self-area source. Absence preserves the accepted point-only
// profiles; it does not resolve an authored reference to an empty/default shape.
type RuntimeSelfRoamingAreaConfig struct {
	Placements entity.NavigationAsset `json:"placements"`
	ZoneOrigin [2]float32             `json:"zone_origin"`
}

func prepareRuntimeSelfRoamingAreas(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) (map[uint32]*entity.SelfRoamingWorldAreaLab, error) {
	if c.Roaming == nil || c.Roaming.SelfArea == nil {
		return nil, nil
	}
	r := c.Roaming
	if r.IdleSource.SHA256 != entity.SharedGroundSoloRoamingSourceSHA256Lab || !reactiveRoaming3497(c) || c.DeathRespawn {
		return nil, fmt.Errorf("explicit original ground self-area profile required")
	}
	areas := make(map[uint32]*entity.SelfRoamingWorldAreaLab)
	for _, z := range zones {
		if z.ZoneID != 179 {
			return nil, fmt.Errorf("self-area source belongs to original owner179")
		}
		cohort, e := content.PrepareSelfRoamingAreaCohortLab(r.SelfArea.Placements, z.Spawns, r.SelfArea.ZoneOrigin)
		if e != nil {
			return nil, e
		}
		for id, b := range cohort {
			areas[id] = b
		}
	}
	return areas, nil
}
