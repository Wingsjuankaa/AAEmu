package lab

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

const runtimeHoldPosition3484Policy = "world-damage-hold-position3484-lab-v1"
const runtimeHoldPosition179PlacementSHA = "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf"

type RuntimeSceneHoldPositionConfig struct {
	Definition entity.NavigationAsset `json:"definition"`
	Placements entity.NavigationAsset `json:"placements"`
}

func holdPosition3484(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeHoldPosition3484Policy
}

// The original sitting representative uses already qualified014014/059058.
// This does not widen to other AI15 templates, groups, parameters or cells.
func prepareRuntimeHoldPosition3484(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	if !holdPosition3484(c) || c.HoldPosition == nil || c.Roaming != nil || c.Navigation == nil ||
		c.BasicSkillID != 2 || c.BasicMaxRange != 4 || c.DeathRespawn || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		c.StaticSpec.PartSelectionProfile != geometry.StaticMotionAuxiliaryProfileLab ||
		c.Navigation.Block != ([2]int{59, 58}) || c.Navigation.Cell != ([2]int{14, 14}) ||
		c.HoldPosition.Placements.SHA256 != runtimeHoldPosition179PlacementSHA || len(zones) == 0 {
		return fmt.Errorf("qualified original3484 definition, placement and nongroup ground scene required")
	}
	source, err := content.LoadSharedHoldPositionSourceLab(c.HoldPosition.Definition)
	if err != nil {
		return err
	}
	authored, err := placement.Load(c.HoldPosition.Placements.Path, c.HoldPosition.Placements.SHA256)
	if err != nil {
		return err
	}
	p, exists := authored.Find(4795)
	if !exists || p.SpawnerType != 3381 || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
		return fmt.Errorf("original3484/4795 authored singleton required")
	}
	point, exists := authored.Point(int(p.PointStart))
	if !exists {
		return fmt.Errorf("original3484 authored point missing")
	}
	for _, z := range zones {
		if z.ZoneID != 179 || len(z.Spawns) != 1 {
			return fmt.Errorf("original3484 owner179 singleton required")
		}
		s := z.Spawns[0]
		if s.SpawnerID != 4795 || s.SpawnerType != 3381 || s.Member != 0 || s.Part != 0 || s.Table != 0 ||
			math.Float32bits(s.X) != math.Float32bits(point.Position.X) || math.Float32bits(s.Y) != math.Float32bits(point.Position.Y) ||
			math.Float32bits(s.Z) != math.Float32bits(point.Position.Z) || math.Float32bits(s.Heading) != math.Float32bits(point.Heading) {
			return fmt.Errorf("configured3484 descriptor differs from productive original placement reader")
		}
		if err = content.ValidateSharedHoldPositionSpawnLab(s, source); err != nil {
			return err
		}
	}
	return nil
}
