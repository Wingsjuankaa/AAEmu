package entity

import (
	"encoding/hex"
	"fmt"
	"math"
)

// Original static SkillDesc values. These are not the effective native
// modifiers16/17/2, a current pretest, an actor pose or a Skill.Use grant.
// Load once with the shared AI plan; getters return detached values.
type AISkillGeometryDefinitionLab struct {
	SkillType                                     uint32
	MinimumRange, MaximumRange, TargetAngle       int32
	WeaponRangeSlot, WeaponAngleSlot, FrontAngle  int32
	ValidHeightWord                               uint32
	HeightEdgeToEdge, CheckObstacle, CheckTerrain bool
	SourceRowSHA256                               [32]byte
}

type aiSkillGeometryJSONLab struct {
	SkillType        *uint32 `json:"skill_type"`
	MinimumRange     *int32  `json:"minimum_range"`
	MaximumRange     *int32  `json:"maximum_range"`
	TargetAngle      *int32  `json:"target_angle"`
	WeaponRangeSlot  *int32  `json:"weapon_range_slot"`
	WeaponAngleSlot  *int32  `json:"weapon_angle_slot"`
	FrontAngle       *int32  `json:"front_angle"`
	ValidHeightWord  *uint32 `json:"valid_height_word"`
	HeightEdgeToEdge *bool   `json:"height_edge_to_edge"`
	CheckObstacle    *bool   `json:"check_obstacle"`
	CheckTerrain     *bool   `json:"check_terrain"`
	SourceRowSHA256  string  `json:"source_row_sha256"`
}

func loadAISkillGeometryLab(rows []aiSkillGeometryJSONLab, lists []aiSequenceListLab) ([]AISkillGeometryDefinitionLab, error) {
	expected := make(map[uint32]bool)
	for _, list := range lists {
		for _, skill := range list.skills {
			expected[skill.skill] = true
		}
	}
	if len(rows) != len(expected) || len(rows) == 0 || len(rows) > 1024 {
		return nil, fmt.Errorf("AI skill geometry cardinality")
	}
	result := make([]AISkillGeometryDefinitionLab, len(rows))
	for i, r := range rows {
		if r.SkillType == nil || r.MinimumRange == nil || r.MaximumRange == nil || r.TargetAngle == nil ||
			r.WeaponRangeSlot == nil || r.WeaponAngleSlot == nil || r.FrontAngle == nil || r.ValidHeightWord == nil ||
			r.HeightEdgeToEdge == nil || r.CheckObstacle == nil || r.CheckTerrain == nil {
			return nil, fmt.Errorf("AI skill geometry missing/null field")
		}
		id := *r.SkillType
		if !expected[id] || id == 0 || id > 0xffffff || i > 0 && id <= result[i-1].SkillType {
			return nil, fmt.Errorf("AI skill geometry identity/order")
		}
		height := math.Float32frombits(*r.ValidHeightWord)
		if math.IsNaN(float64(height)) || math.IsInf(float64(height), 0) {
			return nil, fmt.Errorf("AI skill geometry height word")
		}
		digest, err := hex.DecodeString(r.SourceRowSHA256)
		if err != nil || len(digest) != 32 || hex.EncodeToString(digest) != r.SourceRowSHA256 {
			return nil, fmt.Errorf("AI skill geometry row provenance")
		}
		result[i] = AISkillGeometryDefinitionLab{
			SkillType: id, MinimumRange: *r.MinimumRange, MaximumRange: *r.MaximumRange,
			TargetAngle: *r.TargetAngle, WeaponRangeSlot: *r.WeaponRangeSlot,
			WeaponAngleSlot: *r.WeaponAngleSlot, FrontAngle: *r.FrontAngle, ValidHeightWord: *r.ValidHeightWord,
			HeightEdgeToEdge: *r.HeightEdgeToEdge, CheckObstacle: *r.CheckObstacle, CheckTerrain: *r.CheckTerrain,
		}
		copy(result[i].SourceRowSHA256[:], digest)
		if result[i].SourceRowSHA256 == [32]byte{} {
			return nil, fmt.Errorf("AI skill geometry empty row provenance")
		}
	}
	return result, nil
}

func (p *AISequencePlanLab) SkillGeometryDefinitionLab(skill uint32) (AISkillGeometryDefinitionLab, bool) {
	if p == nil || !p.valid {
		return AISkillGeometryDefinitionLab{}, false
	}
	for _, d := range p.geometry {
		if d.SkillType == skill {
			return d, true
		}
	}
	return AISkillGeometryDefinitionLab{}, false
}
