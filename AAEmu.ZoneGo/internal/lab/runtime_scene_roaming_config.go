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

func reactiveRoaming3497(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeReactiveRoaming3497Policy
}

// This is the exact typed source built from pinned full87531 by the existing
// AI compiler and closed against Native39265e50/39354860/31163974. Pinning the
// entire artifact also preserves explicit empty vs missing lists and source
// provenance; it cannot turn changed or unknown input into an empty-list default.
const runtimeRoaming3497IdleSourceSHA = "ec96f6a9de823b866b734c980ef410f0299b2e7ad53d3ad019956ea0b0d0b581"

type RuntimeSceneRoamingConfig struct {
	IdleSource entity.NavigationAsset `json:"idle_source"`
	LuaSeed    *uint32                `json:"lua_seed"`
	CrySeed    *uint32                `json:"cry_seed"`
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
func prepareRuntimeRoaming3497(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	r := c.Roaming
	// Source membership cannot cross the passive/aggressive policy boundary.
	if aggressiveRoaming(c) != (r != nil && r.IdleSource.SHA256 == entity.SharedAggressiveSoloRoamingSourceSHA256Lab) {
		return fmt.Errorf("aggressive roaming requires its separately qualified acquisition policy and source")
	}
	combat := reactiveRoaming3497(c) || aggressiveRoaming(c)
	sharedCombat := r != nil && (r.IdleSource.SHA256 == entity.SharedSoloRoamingArmedSourceSHA256Lab || r.IdleSource.SHA256 == entity.SharedSoloRoamingUnarmedSourceSHA256Lab || r.IdleSource.SHA256 == entity.SharedAggressiveSoloRoamingSourceSHA256Lab)
	basicRange := float32(4) // Existing exact original3497/armed compatibility.
	if r != nil && r.IdleSource.SHA256 == entity.SharedSoloRoamingUnarmedSourceSHA256Lab {
		basicRange = 3
	}
	// Strict v2 is valid without an unrelated fir binding. Shared reactive
	// admission additionally requires the original source-joined weapon or explicit-empty-hand subset.
	sharedWithoutAuxiliary := r != nil && entity.IsSharedSoloRoamingSourceSHA256Lab(r.IdleSource.SHA256) &&
		(!combat || sharedCombat) && c.StaticSpec.PartSelectionProfile == "" && c.StaticSpec.QueryEntityMask == geometry.StaticMotionEntityMaskLab
	if r == nil || c.HoldPosition != nil || r.LuaSeed == nil || r.CrySeed == nil ||
		(r.IdleSource.SHA256 != runtimeRoaming3497IdleSourceSHA && !entity.IsSharedSoloRoamingSourceSHA256Lab(r.IdleSource.SHA256)) ||
		(!combat && (c.BasicSkillID != 0 || c.BasicMaxRange != 0) ||
			combat && (c.BasicSkillID != 2 || c.BasicMaxRange != basicRange)) || (c.DeathRespawn && !reactiveRoaming3497(c)) || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		(c.StaticSpec.PartSelectionProfile != geometry.StaticMotionAuxiliaryProfileLab && !sharedWithoutAuxiliary) {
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
			if zone.ZoneID != 149 || len(zone.Spawns) != 1 || zone.Capacity != 2 {
				return fmt.Errorf("aggressive scene requires original1598 and one Player in owner149")
			}
			s := zone.Spawns[0]
			if s.TemplateID != 1598 || s.SpawnerID != 36554 || s.SpawnerType != 1574 || s.X != 1711.45 || s.Y != 2395.69 || s.Z != 131.859 || s.Heading != .837758 || s.Scale != 1 {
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
