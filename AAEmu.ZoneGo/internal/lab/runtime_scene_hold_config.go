package lab

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

const runtimeHoldPosition3484Policy = "world-damage-hold-position3484-lab-v1"
const runtimeHoldPositionBasic4Policy = "world-damage-hold-position-basic4-lab-v1"
const runtimeHoldPosition179PlacementSHA = "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf"
const runtimeHoldBasic4StaticSHA = "380f8f59d27e4d1b927a1ed43b20d68f6f12798bce2b7b87bbd2a713f0b93d62"
const runtimeHoldPriestStaticSHA = "8b74db58865477f87ef7259ed6b2267b85e319c1af61f99de1616f82bcc46940"

type RuntimeSceneHoldPositionConfig struct {
	Definition    entity.NavigationAsset  `json:"definition"`
	Placements    entity.NavigationAsset  `json:"placements"`
	Qualification *entity.NavigationAsset `json:"qualification,omitempty"`
}

func holdPosition3484(c *RuntimeSceneConfig) bool {
	return c != nil && c.Policy == runtimeHoldPosition3484Policy
}

func holdPositionScene(c *RuntimeSceneConfig) bool {
	return holdPosition3484(c) || c != nil && (c.Policy == runtimeHoldPositionBasic4Policy || c.Policy == runtimeHoldDefinedFist3Policy) || holdNoPostureScene(c)
}

// The original sitting representative uses already qualified014014/059058.
// This does not widen to other AI15 templates, groups, parameters or cells.
func prepareRuntimeHoldPosition3484(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	if c != nil && c.Policy == runtimeHoldDefinedFist3Policy {
		return prepareRuntimeHoldDefinedFist3(c, zones, content)
	}
	if holdNoPostureScene(c) {
		return prepareRuntimeHoldNoPostureScene(c, zones, content)
	}
	if c != nil && c.Policy == runtimeHoldPositionBasic4Policy {
		return prepareRuntimeHoldBasic4(c, zones, content)
	}
	if !holdPosition3484(c) || c.HoldPosition == nil || c.Roaming != nil || c.Navigation == nil ||
		c.BasicSkillID != 2 || c.BasicMaxRange != 4 || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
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

// The shared cohort retains exact authored descriptor identities. Definition
// membership alone cannot select another group, point, scale, cell or template.
func prepareRuntimeHoldBasic4(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	if c.HoldPosition != nil && c.HoldPosition.Definition.SHA256 == entity.SharedHoldCrossarmSourceSHA256Lab {
		return prepareRuntimeHoldCrossarm(c, zones, content)
	}
	priest := c.HoldPosition != nil && c.HoldPosition.Definition.SHA256 == entity.SharedHoldPriestSourceSHA256Lab
	limit := 3
	if priest {
		limit = 7
	}
	// One larger-radius certificate retains identical geometry and can serve all
	// original actors in this cell, rather than loading a second physical scene.
	if c.HoldPosition == nil || (c.HoldPosition.Definition.SHA256 != entity.SharedHoldBasic4SourceSHA256Lab && !priest) ||
		(c.StaticSource.SHA256 != runtimeHoldBasic4StaticSHA && c.StaticSource.SHA256 != runtimeHoldPriestStaticSHA) || c.StaticSpec.SHA256 != c.StaticSource.SHA256 ||
		(priest && (c.StaticSource.SHA256 != runtimeHoldPriestStaticSHA || c.DeathRespawn)) ||
		c.Roaming != nil || c.Navigation == nil || c.BasicSkillID != 2 || c.BasicMaxRange != 4 || c.FreshStaticPart137 != nil ||
		len(c.MeshProjections) != 0 || c.StaticSpec.PartSelectionProfile != geometry.StaticMotionAuxiliaryProfileLab ||
		c.Navigation.Block != ([2]int{59, 58}) || c.Navigation.Cell != ([2]int{14, 14}) ||
		c.HoldPosition.Placements.SHA256 != runtimeHoldPosition179PlacementSHA || len(zones) != 1 ||
		zones[0].ZoneID != 179 || len(zones[0].Spawns) < 1 || len(zones[0].Spawns) > limit {
		return fmt.Errorf("qualified original shared hold cohort in014014/059058 required")
	}
	source, err := content.LoadSharedHoldPositionSourceLab(c.HoldPosition.Definition)
	if err != nil {
		return err
	}
	authored, err := placement.Load(c.HoldPosition.Placements.Path, c.HoldPosition.Placements.SHA256)
	if err != nil {
		return err
	}
	seen := make(map[uint32]bool, 3)
	for _, s := range zones[0].Spawns {
		var wantType, wantTemplate uint32
		switch s.SpawnerID {
		case 4795:
			wantType, wantTemplate = 3381, 3484
		case 15755:
			wantType, wantTemplate = 3426, 3529
		case 15821:
			wantType, wantTemplate = 8506, 7651
		case 4846, 41199, 41198, 167879:
			if !priest {
				return fmt.Errorf("original502 requires its own qualified source version")
			}
			wantType, wantTemplate = 481, 502
			if block, net, vertices, additional := runtimeHoldPriestAdditionalBlock(s.SpawnerID); additional {
				found := false
				for _, candidate := range c.Navigation.AdditionalBlocks {
					for _, id := range candidate.SpawnerIDs {
						if id == s.SpawnerID && candidate.Block == block && candidate.NetMission.SHA256 == net && candidate.Vertices.SHA256 == vertices {
							found = true
						}
					}
				}
				if !found {
					return fmt.Errorf("original502 placement requires its qualified navigation block")
				}
			}
		default:
			return fmt.Errorf("hold descriptor outside original cohort")
		}
		scale := float32(1)
		if wantTemplate == 502 {
			scale = 1.1
		}
		if seen[s.SpawnerID] || s.SpawnerType != wantType || s.TemplateID != wantTemplate || s.Member != 0 || s.Part != 0 ||
			s.Table != 0 || math.Float32bits(s.Scale) != math.Float32bits(scale) {
			return fmt.Errorf("original shared hold descriptor identity required")
		}
		seen[s.SpawnerID] = true
		p, ok := authored.Find(s.SpawnerID)
		if !ok || p.SpawnerType != s.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			return fmt.Errorf("original shared hold authored singleton required")
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok || math.Float32bits(s.X) != math.Float32bits(point.Position.X) || math.Float32bits(s.Y) != math.Float32bits(point.Position.Y) ||
			math.Float32bits(s.Z) != math.Float32bits(point.Position.Z) || math.Float32bits(s.Heading) != math.Float32bits(point.Heading) {
			return fmt.Errorf("shared hold descriptor differs from productive original placement reader")
		}
		if err = content.ValidateSharedHoldPositionSpawnLab(s, source); err != nil {
			return err
		}
	}
	return nil
}

// Exact source blocks qualified with the source-radius static certificate.
// Other placements remain unsupported even when they share a template or block.
func runtimeHoldPriestAdditionalBlock(id uint32) ([2]int, string, string, bool) {
	switch id {
	case 41199:
		return [2]int{59, 59}, "ba2687844afd039f19a43fc547bf387a01ca671754362460b7993b19e624c844", "041961f9b88d2930ddd31f51d47094c337b6c199bc33c8e3a14614c8544fe254", true
	case 41198:
		return [2]int{56, 59}, "66174812c790cee4786392b28ed31b903e311b4cb3977efb574d30aaa3d29aef", "f746eedce23292dbb5526b7886e1b8df5154a3210289102a9870d3f4750708a7", true
	case 167879:
		return [2]int{58, 58}, "5fb88c8f6d75302878ce3de4c775061e8fc986ac16769384197d389f3e54e532", "cc6a400079506a30d72bde30d69cc17f5ddcdf8a11e6b2a3f4bc27e0f0d86c5e", true
	}
	return [2]int{}, "", "", false
}

// Source7669 keeps its own142 placement, actor shape, physical certificate and
// navigation. Sharing the AI15 state machine never aliases the179 descriptors.
func prepareRuntimeHoldCrossarm(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	const placements = "7a0cd4c243fbbec0e7501da525fa0141215c1b4d180a4fbdca77ffa992becd5e"
	const staticSHA = "1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78"
	if c.HoldPosition == nil || c.HoldPosition.Definition.SHA256 != entity.SharedHoldCrossarmSourceSHA256Lab || c.HoldPosition.Placements.SHA256 != placements ||
		c.Roaming != nil || c.Navigation == nil || c.BasicSkillID != 2 || c.BasicMaxRange != 4 || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		c.StaticSource.SHA256 != staticSHA || c.StaticSpec.SHA256 != staticSHA || c.StaticSpec.Records != 3183 || c.StaticSpec.Parts != 4227 ||
		c.StaticSpec.QueryEntityMask != geometry.StaticMotionEntityMaskLab || c.StaticSpec.PartSelectionProfile != "" ||
		c.StaticSpec.WorldMin != (geometry.Vec2{X: 14336, Y: 13312}) || c.StaticSpec.WorldMax != (geometry.Vec2{X: 15360, Y: 14336}) ||
		c.Navigation.Cell != ([2]int{14, 13}) || c.Navigation.Block != ([2]int{57, 53}) || len(c.Navigation.AdditionalBlocks) > 1 ||
		c.Navigation.Models.SHA256 != "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61" ||
		c.Navigation.Terrain.SHA256 != "ce3bae96df9e10e132ccef5fcbf9b39e7ce99e0c3bbe94ccd14f5d81a19b3e4f" ||
		c.Navigation.NetMission.SHA256 != "db006633948cd117d69d75b18c8bf38dd3a45247c53e9714f6027fa83ce2d65d" ||
		c.Navigation.Vertices.SHA256 != "ad3fdfc146199d2479e2e745994ebe8830a9ffb00685188616e69881345948a7" ||
		len(zones) != 1 || zones[0].ZoneID != 142 || (len(zones[0].Spawns) < 1 || len(zones[0].Spawns) > 2) {
		return fmt.Errorf("qualified original7669 source/geometry and singleton descriptors required")
	}
	if c.DeathRespawn && (len(zones[0].Spawns) != 1 || zones[0].Spawns[0].SpawnerID != 32643 || len(c.Navigation.AdditionalBlocks) != 0) {
		return fmt.Errorf("original7669 death population is qualified only for32643 alone")
	}
	hasAdditional := len(c.Navigation.AdditionalBlocks) == 1
	if hasAdditional {
		block := c.Navigation.AdditionalBlocks[0]
		if block.Block != ([2]int{57, 52}) || block.NetMission.SHA256 != "eca4c88db66f00c318ffefbdbac453997d903b1714401758b5128fa17ea08cd7" ||
			block.Vertices.SHA256 != "4f831cf94bb041a72e3019b45cd3dce340b10b33c03dc885c53ba99dc2710411" || len(block.SpawnerIDs) != 1 || block.SpawnerIDs[0] != 32641 {
			return fmt.Errorf("original32641 requires its exact057052 source navigation binding")
		}
	}
	source, err := content.LoadSharedHoldPositionSourceLab(c.HoldPosition.Definition)
	if err != nil {
		return err
	}
	authored, err := placement.Load(c.HoldPosition.Placements.Path, placements)
	if err != nil {
		return err
	}
	seen := map[uint32]bool{}
	for _, s := range zones[0].Spawns {
		if (s.SpawnerID != 32643 && s.SpawnerID != 32641) || seen[s.SpawnerID] || s.SpawnerType != 8524 || s.TemplateID != 7669 ||
			s.Member != 0 || s.Part != 0 || s.Table != 0 || math.Float32bits(s.Scale) != math.Float32bits(1) {
			return fmt.Errorf("original7669 descriptor identity required")
		}
		if s.SpawnerID == 32641 && !hasAdditional {
			return fmt.Errorf("original32641 additional source navigation required")
		}
		seen[s.SpawnerID] = true
		p, ok := authored.Find(s.SpawnerID)
		if !ok || p.SpawnerType != 8524 || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			return fmt.Errorf("original7669 nongroup singleton required")
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok || math.Float32bits(s.X) != math.Float32bits(point.Position.X) || math.Float32bits(s.Y) != math.Float32bits(point.Position.Y) ||
			math.Float32bits(s.Z) != math.Float32bits(point.Position.Z) || math.Float32bits(s.Heading) != math.Float32bits(point.Heading) {
			return fmt.Errorf("original7669 placement differs from productive reader")
		}
		if err = content.ValidateSharedHoldPositionSpawnLab(s, source); err != nil {
			return err
		}
	}
	return nil
}
