package lab

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

const runtimeHoldNoPosture3597Policy = "world-hold-no-default-posture3597-lab-v1"

func holdNoPosture3597(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeHoldNoPosture3597Policy
}

// Same qualified015014 static source as the guard, retaining broad enclosures
// without the guard's optional1412 triangle refinement. No part is removed and
// no native ray clearance is inferred from an absent refinement.
func prepareRuntimeHoldNoPosture3597(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	if !holdNoPosture3597(c) || c.HoldPosition == nil || c.Roaming != nil || c.Navigation == nil ||
		c.HoldPosition.Definition.SHA256 != entity.SharedHoldNoPostureSourceSHA256Lab ||
		c.HoldPosition.Placements.SHA256 != runtimeHoldPosition179PlacementSHA || c.DeathRespawn ||
		c.BasicSkillID != 2 || c.BasicMaxRange != 3 || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		c.StaticSource.SHA256 != "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b" ||
		c.StaticSpec.Records != 580 || c.StaticSpec.Parts != 1024 || c.StaticSpec.QueryEntityMask != 0 || c.StaticSpec.PartSelectionProfile != "" ||
		c.StaticSpec.WorldMin != (geometry.Vec2{X: 15360, Y: 14336}) || c.StaticSpec.WorldMax != (geometry.Vec2{X: 16384, Y: 15360}) ||
		c.Navigation.Cell != ([2]int{15, 14}) || c.Navigation.Block != ([2]int{60, 59}) ||
		len(c.Navigation.AdditionalBlocks) != 0 ||
		c.Navigation.Terrain.SHA256 != "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5" ||
		c.Navigation.Models.SHA256 != "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61" ||
		c.Navigation.NetMission.SHA256 != "f2002efb0844a4cdf495774651937ff2abb12899c20d02d79c5229d0965b68bf" ||
		c.Navigation.Vertices.SHA256 != "50af42dd0daa04148642cbca79254aff794b875c48fa386259b2a04fb19eeaa7" ||
		len(zones) != 1 || zones[0].ZoneID != 179 || len(zones[0].Spawns) != 1 {
		return fmt.Errorf("original no-posture3597 source and015014/060059 scene required")
	}
	source, err := content.LoadSharedHoldPositionSourceLab(c.HoldPosition.Definition)
	if err != nil {
		return err
	}
	if action, known := source.DefaultPostureActionLab(3597); !known || action != 0 {
		return fmt.Errorf("positively absent original posture required")
	}
	authored, err := placement.Load(c.HoldPosition.Placements.Path, c.HoldPosition.Placements.SHA256)
	if err != nil {
		return err
	}
	s := zones[0].Spawns[0]
	if s.SpawnerID != 4859 || s.SpawnerType != 3494 || s.TemplateID != 3597 || s.Member != 0 || s.Part != 0 || s.Table != 0 || math.Float32bits(s.Scale) != math.Float32bits(1) {
		return fmt.Errorf("exact original no-posture descriptor required")
	}
	p, ok := authored.Find(s.SpawnerID)
	if !ok || p.SpawnerType != s.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
		return fmt.Errorf("original3597 authored singleton required: found=%v descriptor=%+v", ok, p)
	}
	point, ok := authored.Point(int(p.PointStart))
	if !ok || math.Float32bits(s.X) != math.Float32bits(point.Position.X) || math.Float32bits(s.Y) != math.Float32bits(point.Position.Y) ||
		math.Float32bits(s.Z) != math.Float32bits(point.Position.Z) || math.Float32bits(s.Heading) != math.Float32bits(point.Heading) {
		return fmt.Errorf("3597 differs from productive original placement")
	}
	return content.ValidateSharedHoldPositionSpawnLab(s, source)
}
