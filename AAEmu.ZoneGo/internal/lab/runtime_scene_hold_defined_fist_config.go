package lab

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

const runtimeHoldDefinedFist3Policy = "world-hold-defined-fist3-lab-v1"
const runtimeHoldDefinedFist3QualificationSHA = "f4a045cde39d36190033e59c420abe5d8a10fc1ee0aabbf6ec1a4cac24465c27"

type holdDefinedFistQualificationGroup struct {
	StaticSpec                                 geometry.StaticSceneSpecLab
	Cell, Block                                [2]int
	NetSHA, VerticesSHA, TerrainSHA, ModelsSHA string
	Spawns                                     []entity.Spawn
}

// Per-placement qualification is separate from the much larger immutable
// source catalog. No template ID switch and no unqualified source expansion.
func prepareRuntimeHoldDefinedFist3(c *RuntimeSceneConfig, zones []RuntimeAssignment, content *entity.Content) error {
	if c == nil || c.HoldPosition == nil || c.HoldPosition.Qualification == nil ||
		c.HoldPosition.Qualification.SHA256 != runtimeHoldDefinedFist3QualificationSHA ||
		c.HoldPosition.Definition.SHA256 != entity.SharedHoldDefinedFist3SourceSHA256Lab ||
		c.HoldPosition.Placements.SHA256 != runtimeHoldPosition179PlacementSHA || c.Roaming != nil || c.Navigation == nil ||
		c.BasicSkillID != 2 || c.BasicMaxRange != 3 || c.DeathRespawn || c.FreshStaticPart137 != nil || len(c.MeshProjections) != 0 ||
		len(c.Navigation.AdditionalBlocks) != 0 || len(zones) != 1 || zones[0].ZoneID != 179 || len(zones[0].Spawns) < 1 {
		return fmt.Errorf("qualified original defined-posture fist3 source and placements required")
	}
	data, err := asset.Read(c.HoldPosition.Qualification.Path, runtimeHoldDefinedFist3QualificationSHA, 32<<10)
	if err != nil {
		return err
	}
	var certificate struct {
		Version                             int
		Scope, DefinitionSHA, PlacementsSHA string
		Groups                              []holdDefinedFistQualificationGroup
	}
	if err = strictRuntimeJSON(data, 32<<10, &certificate); err != nil || certificate.Version != 1 ||
		certificate.Scope != "aa10-original179-hold-defined-fist3-placement-qualification-v1" ||
		certificate.DefinitionSHA != c.HoldPosition.Definition.SHA256 || certificate.PlacementsSHA != c.HoldPosition.Placements.SHA256 {
		return fmt.Errorf("original placement qualification identity/scope")
	}
	var group *holdDefinedFistQualificationGroup
	n := c.Navigation
	for i := range certificate.Groups {
		g := &certificate.Groups[i]
		if c.StaticSource.SHA256 == g.StaticSpec.SHA256 && c.StaticSpec == g.StaticSpec && n.Cell == g.Cell && n.Block == g.Block &&
			n.NetMission.SHA256 == g.NetSHA && n.Vertices.SHA256 == g.VerticesSHA && n.Terrain.SHA256 == g.TerrainSHA && n.Models.SHA256 == g.ModelsSHA {
			group = g
			break
		}
	}
	if group == nil || len(zones[0].Spawns) > len(group.Spawns) || len(n.Goals) != len(zones[0].Spawns) {
		return fmt.Errorf("original qualified physical cell and navigation required")
	}
	source, err := content.LoadSharedHoldPositionSourceLab(c.HoldPosition.Definition)
	if err != nil {
		return err
	}
	authored, err := placement.Load(c.HoldPosition.Placements.Path, c.HoldPosition.Placements.SHA256)
	if err != nil {
		return err
	}
	seen := map[uint32]bool{}
	for _, s := range zones[0].Spawns {
		qualified := false
		for _, accepted := range group.Spawns {
			if s == accepted {
				qualified = true
				break
			}
		}
		if !qualified || seen[s.SpawnerID] {
			return fmt.Errorf("descriptor outside qualified original placement population")
		}
		seen[s.SpawnerID] = true
		p, ok := authored.Find(s.SpawnerID)
		if !ok || p.SpawnerType != s.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			return fmt.Errorf("original nongroup point placement required")
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok || point.Position.X != s.X || point.Position.Y != s.Y || point.Position.Z != s.Z || point.Heading != s.Heading {
			return fmt.Errorf("descriptor differs from productive original placement reader")
		}
		goalKnown := false
		for _, goal := range n.Goals {
			if goal.SpawnerID == s.SpawnerID && goal.X == 14336+s.X && goal.Y == 13312+s.Y {
				goalKnown = true
			}
		}
		if !goalKnown {
			return fmt.Errorf("original home navigation goal required")
		}
		if err = content.ValidateSharedHoldPositionSpawnLab(s, source); err != nil {
			return err
		}
	}
	return nil
}
