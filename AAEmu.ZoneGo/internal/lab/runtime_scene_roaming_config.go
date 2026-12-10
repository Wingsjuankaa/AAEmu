package lab

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

const runtimeRoaming3497Policy = "world-idle-roaming3497-lab-v1"
const runtimeReactiveRoaming3497Policy = "world-single-damage-roaming3497-lab-v1"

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
	if r == nil || r.LuaSeed == nil || r.CrySeed == nil ||
		(r.IdleSource.SHA256 != runtimeRoaming3497IdleSourceSHA && r.IdleSource.SHA256 != entity.SharedSoloRoamingSourceSHA256Lab) ||
		(!reactiveRoaming3497(c) && (c.BasicSkillID != 0 || c.BasicMaxRange != 0) ||
			reactiveRoaming3497(c) && (c.BasicSkillID != 2 || c.BasicMaxRange != 4)) || c.DeathRespawn || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		c.StaticSpec.PartSelectionProfile != geometry.StaticMotionAuxiliaryProfileLab {
		return fmt.Errorf("explicit original3497 idle source, seeds and ground query profile required")
	}
	var shared *entity.SharedSoloRoamingSourceLab
	if r.IdleSource.SHA256 == entity.SharedSoloRoamingSourceSHA256Lab {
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
		if (shared == nil || reactiveRoaming3497(c)) && zone.ZoneID != 179 {
			return fmt.Errorf("original3497 source belongs to owner179")
		}
		for _, spawn := range zone.Spawns {
			if shared != nil {
				if err := content.ValidateSharedSoloRoamingSpawnLab(spawn, shared); err != nil {
					return err
				}
			}
			// Shared idle data does not widen World combat rights. Until the
			// World consumer is qualified, reactive scenes keep the exact
			// accepted original descriptor even when reading the shared source.
			if shared == nil || reactiveRoaming3497(c) {
				if err := content.ValidateOriginalRoaming3497Lab(spawn); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
