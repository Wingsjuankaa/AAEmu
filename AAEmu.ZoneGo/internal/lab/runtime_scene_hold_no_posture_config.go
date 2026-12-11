package lab

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

const runtimeHoldNoPosture3597Policy = "world-hold-no-default-posture3597-lab-v1"
const runtimeHoldNoPosture10584Policy = "world-hold-no-default-posture10584-lab-v1"

func holdNoPosture3597(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeHoldNoPosture3597Policy
}

func holdNoPosture10584(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeHoldNoPosture10584Policy
}

func holdNoPostureScene(c *RuntimeSceneConfig) bool {
	return holdNoPosture3597(c) || holdNoPosture10584(c)
}

// Same qualified015014 static source as the guard, retaining broad enclosures
// without the guard's optional1412 triangle refinement. No part is removed and
// no native ray clearance is inferred from an absent refinement.
func prepareRuntimeHoldNoPosture3597(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	if !holdNoPosture3597(c) {
		return fmt.Errorf("original3597 profile required")
	}
	return prepareRuntimeHoldNoPostureScene(c, zones, content)
}

// Both exact source profiles use the same no-posture state machine. Sharing
// this validation does not let one source borrow the other's cell or weapon.
func prepareRuntimeHoldNoPostureScene(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	if !holdNoPostureScene(c) {
		return fmt.Errorf("qualified original no-posture profile required")
	}
	definition, placements := entity.SharedHoldNoPostureSourceSHA256Lab, runtimeHoldPosition179PlacementSHA
	staticSHA, terrainSHA := "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b", "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5"
	netSHA, vertexSHA := "f2002efb0844a4cdf495774651937ff2abb12899c20d02d79c5229d0965b68bf", "50af42dd0daa04148642cbca79254aff794b875c48fa386259b2a04fb19eeaa7"
	cell, block := [2]int{15, 14}, [2]int{60, 59}
	minimum, maximum := (geometry.Vec2{X: 15360, Y: 14336}), (geometry.Vec2{X: 16384, Y: 15360})
	records, parts := 580, 1024
	var mask uint32
	zone, template, spawner, spawnerType := int32(179), uint32(3597), uint32(4859), uint32(3494)
	maxRange := float32(3)
	if holdNoPosture10584(c) {
		definition, placements = entity.SharedHoldNoPostureArmedSourceSHA256Lab, "7a0cd4c243fbbec0e7501da525fa0141215c1b4d180a4fbdca77ffa992becd5e"
		staticSHA, terrainSHA = "dd9d394d3ea1a8aaab7d2ac7a613bb0c0bfdc7818dba531195a0f74f59a5c9e2", "ce3bae96df9e10e132ccef5fcbf9b39e7ce99e0c3bbe94ccd14f5d81a19b3e4f"
		netSHA, vertexSHA = "db006633948cd117d69d75b18c8bf38dd3a45247c53e9714f6027fa83ce2d65d", "ad3fdfc146199d2479e2e745994ebe8830a9ffb00685188616e69881345948a7"
		cell, block = [2]int{14, 13}, [2]int{57, 53}
		minimum, maximum = geometry.Vec2{X: 14336, Y: 13312}, geometry.Vec2{X: 15360, Y: 14336}
		records, parts, mask = 3183, 4227, geometry.StaticMotionEntityMaskLab
		zone, template, spawner, spawnerType, maxRange = 142, 10584, 66016, 11752, 4
	}
	armed := holdNoPosture10584(c)
	const refinedStatic = "1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78"
	if armed && c.StaticSource.SHA256 == refinedStatic {
		staticSHA = refinedStatic
	}
	if c.HoldPosition == nil || c.Roaming != nil || c.Navigation == nil ||
		c.HoldPosition.Definition.SHA256 != definition || c.HoldPosition.Placements.SHA256 != placements || (c.DeathRespawn && !holdNoPosture10584(c)) ||
		c.BasicSkillID != 2 || c.BasicMaxRange != maxRange || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		c.StaticSource.SHA256 != staticSHA || c.StaticSpec.SHA256 != staticSHA || c.StaticSpec.Records != records || c.StaticSpec.Parts != parts ||
		c.StaticSpec.QueryEntityMask != mask || c.StaticSpec.PartSelectionProfile != "" ||
		c.StaticSpec.WorldMin != minimum || c.StaticSpec.WorldMax != maximum ||
		c.Navigation.Cell != cell || c.Navigation.Block != block ||
		len(c.Navigation.AdditionalBlocks) > 1 || (!armed && len(c.Navigation.AdditionalBlocks) != 0) ||
		c.Navigation.Terrain.SHA256 != terrainSHA ||
		c.Navigation.Models.SHA256 != "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61" ||
		c.Navigation.NetMission.SHA256 != netSHA || c.Navigation.Vertices.SHA256 != vertexSHA ||
		len(zones) != 1 || zones[0].ZoneID != zone || len(zones[0].Spawns) < 1 || len(zones[0].Spawns) > 3 || (!armed && len(zones[0].Spawns) != 1) {
		return fmt.Errorf("original no-posture%d source and own cell/weapon required", template)
	}
	if c.DeathRespawn && (len(zones[0].Spawns) != 1 || zones[0].Spawns[0].SpawnerID != 66016 || len(c.Navigation.AdditionalBlocks) != 0 || c.StaticSource.SHA256 == refinedStatic) {
		return fmt.Errorf("original10584 lifecycle remains qualified only for66016 and its original source geometry")
	}
	additional := len(c.Navigation.AdditionalBlocks) == 1
	if additional {
		b := c.Navigation.AdditionalBlocks[0]
		if !armed || b.Block != ([2]int{57, 52}) || b.NetMission.SHA256 != "eca4c88db66f00c318ffefbdbac453997d903b1714401758b5128fa17ea08cd7" || b.Vertices.SHA256 != "4f831cf94bb041a72e3019b45cd3dce340b10b33c03dc885c53ba99dc2710411" || len(b.SpawnerIDs) != 1 || b.SpawnerIDs[0] != 66018 {
			return fmt.Errorf("original66018 requires its exact057052 source binding")
		}
	}
	source, err := content.LoadSharedHoldPositionSourceLab(c.HoldPosition.Definition)
	if err != nil {
		return err
	}
	if action, known := source.DefaultPostureActionLab(template); !known || action != 0 {
		return fmt.Errorf("positively absent original posture required")
	}
	authored, err := placement.Load(c.HoldPosition.Placements.Path, c.HoldPosition.Placements.SHA256)
	if err != nil {
		return err
	}
	seen := map[uint32]bool{}
	for _, s := range zones[0].Spawns {
		if (s.SpawnerID != spawner && (!armed || (s.SpawnerID != 66020 && s.SpawnerID != 66018))) || seen[s.SpawnerID] || s.SpawnerType != spawnerType || s.TemplateID != template || s.Member != 0 || s.Part != 0 || s.Table != 0 || math.Float32bits(s.Scale) != math.Float32bits(1) {
			return fmt.Errorf("exact original no-posture descriptor required")
		}
		seen[s.SpawnerID] = true
		if armed && s.SpawnerID != 66016 && c.StaticSource.SHA256 != refinedStatic {
			return fmt.Errorf("additional original10584 placements require the qualified refined physical source")
		}
		if armed && s.SpawnerID == 66018 && !additional {
			return fmt.Errorf("original66018 source navigation required")
		}
		p, ok := authored.Find(s.SpawnerID)
		if !ok || p.SpawnerType != s.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			return fmt.Errorf("original%d authored singleton required: found=%v descriptor=%+v", template, ok, p)
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok || math.Float32bits(s.X) != math.Float32bits(point.Position.X) || math.Float32bits(s.Y) != math.Float32bits(point.Position.Y) ||
			math.Float32bits(s.Z) != math.Float32bits(point.Position.Z) || math.Float32bits(s.Heading) != math.Float32bits(point.Heading) {
			return fmt.Errorf("%d differs from productive original placement", template)
		}
		if err := content.ValidateSharedHoldPositionSpawnLab(s, source); err != nil {
			return err
		}
	}
	return nil
}
