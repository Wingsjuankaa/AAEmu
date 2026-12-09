package entity

import "fmt"

// ValidateOriginalRoaming3497Lab qualifies the first immutable original solo
// idle cohort against the existing shared source catalog. It grants no target,
// skill, World action or dynamic AI/list/parameter mutation capability.
func (c *Content) ValidateOriginalRoaming3497Lab(s Spawn) error {
	if c == nil || s.SpawnerID != 27103 || s.SpawnerType != 3394 || s.TemplateID != 3497 ||
		s.Member != 0 || s.Part != 0 || s.Table != 0 || s.GroupType != 0 || s.GroupID != 0 || s.GroupMember != 0 {
		return fmt.Errorf("original solo3497/27103/3394 descriptor required")
	}
	if err := c.ValidateSpawn(s); err != nil {
		return err
	}
	row, ok := c.npcs.FindID(3497)
	if !ok {
		return fmt.Errorf("original3497 absent")
	}
	for name, want := range map[string]uint32{"model_id": 10, "ai_file_id": 13, "npc_ai_param_id": 0, "base_skill_id": 2} {
		got, err := integer(c.npcs, row, name)
		if err != nil || got != want {
			return fmt.Errorf("original3497 source field %s changed", name)
		}
	}
	aggression, err := sourceBool(c.npcs, row, "aggression")
	if err != nil || aggression {
		return fmt.Errorf("original3497 must remain nonaggressive")
	}
	return nil
}
