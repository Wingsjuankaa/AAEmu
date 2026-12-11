package entity

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

// A separate immutable source version. The original3484 artifact remains
// readable with its own pinned historical compiler provenance.
const SharedHoldBasic4SourceSHA256Lab = "e656ff92c0f5f4b519dfdac222b2a99ddb02edbf3152721bc6378cf0065f7a07"
const SharedHoldPriestSourceSHA256Lab = "303965a574db27b4d5027c4aef943aad2e33e5dbb7ae0e1a9836b57394de9012"
const SharedHoldCrossarmSourceSHA256Lab = "eb12d1da029cac283d5b333d5d5d4e864d886d1302ebcf02df8bd9a55c858c49"

type holdBasic4ExpectedLab struct {
	level, faction, pack, hand, holdable, posture, anim uint32
	rowSHA                                              string
}

func originalHoldBasic4ExpectedLab(id uint32) (holdBasic4ExpectedLab, bool) {
	switch id {
	case 3484:
		return holdBasic4ExpectedLab{5, 115, 39, 1830, 9, 49, 75, "d89315cfdd05a4b36538f6d172d5e9154b3cb7787ad9e5c4d318a544cff7dea0"}, true
	case 3529:
		return holdBasic4ExpectedLab{7, 101, 19, 2674, 2, 63, 69, "3eb9e642955a9541115ce14f74b5175a2d7f1534755bd5fd83da406cf26427fb"}, true
	case 502:
		return holdBasic4ExpectedLab{50, 1, 350, 26033, 12, 209, 213, "b862cd47ed9f28a900ad8571a92670b31dc5d4a56b771a93707bf8ef8ef6c2d2"}, true
	case 7669:
		return holdBasic4ExpectedLab{7, 115, 252, 24176, 10, 5, 50, "c9a32d388e9071b44cfae97c9be9d26a98279c4b42da40db553f13b36aa8271b"}, true
	case 7651:
		return holdBasic4ExpectedLab{1, 101, 19, 2674, 2, 53, 70, "49b81c70298c9f7e68c61a67a2a2def18d08d79f623c3d3144b9130be1d5cea9"}, true
	}
	return holdBasic4ExpectedLab{}, false
}

func decodeSharedHoldBasic4SourceLab(data []byte) (*SharedHoldPositionSourceLab, error) {
	d, err := decodeHoldPositionDocumentLab(data)
	if err != nil {
		return nil, err
	}
	ids := []uint32{3484, 3529, 7651}
	switch d.Scope {
	case "aa10-shared-hold-position-basic4-source-v1":
	case "aa10-shared-hold-position-basic4-priest-source-v1":
		ids = append(ids, 502)
	case "aa10-shared-hold-position-basic4-crossarm-source-v1":
		ids = append(ids, 7669)
	default:
		return nil, fmt.Errorf("unsupported original shared hold source scope")
	}
	if len(d.Templates) != len(ids) {
		return nil, fmt.Errorf("exact original hold source member count")
	}
	s := &SharedHoldPositionSourceLab{templates: make(map[uint32]holdPositionTemplateLab, len(ids))}
	for i, r := range d.Templates {
		e, known := originalHoldBasic4ExpectedLab(r.ID)
		model := uint32(10)
		if r.ID == 502 {
			model = 11
		}
		if !known || r.ID != ids[i] || !qualifiedHoldTemplateCoreModelLab(r, model) || r.Level != e.level || r.Faction != e.faction ||
			r.WeaponPack != e.pack || r.Mainhand != e.hand || r.Holdable != e.holdable || *r.PostureSet != e.posture ||
			*r.DefaultAnim != e.anim || r.RowSHA != e.rowSHA {
			return nil, fmt.Errorf("unsupported original shared hold template")
		}
		s.templates[r.ID] = r
	}
	return s, nil
}

func (c *Content) loadSharedHoldBasic4SourceLab(input NavigationAsset) (*SharedHoldPositionSourceLab, error) {
	if c == nil || (input.SHA256 != SharedHoldBasic4SourceSHA256Lab && input.SHA256 != SharedHoldPriestSourceSHA256Lab && input.SHA256 != SharedHoldCrossarmSourceSHA256Lab) {
		return nil, fmt.Errorf("qualified shared hold basic4 source required")
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	if c.holdBasic4Assets[input] {
		return c.holdBasic4BySHA[input.SHA256], nil
	}
	data, err := asset.Read(input.Path, input.SHA256, 64<<10)
	if err != nil {
		return nil, err
	}
	source := c.holdBasic4BySHA[input.SHA256]
	if source == nil {
		source, err = decodeSharedHoldBasic4SourceLab(data)
		if err != nil {
			return nil, err
		}
		if c.holdBasic4BySHA == nil {
			c.holdBasic4BySHA = make(map[string]*SharedHoldPositionSourceLab)
		}
		c.holdBasic4BySHA[input.SHA256] = source
	}
	if c.holdBasic4Assets == nil {
		c.holdBasic4Assets = make(map[NavigationAsset]bool)
	}
	c.holdBasic4Assets[input] = true
	return source, nil
}

// This is catalog membership, not a placement, faction or World mutation grant.
func (c *Content) validateSharedHoldBasic4SpawnLab(s Spawn, r holdPositionTemplateLab) error {
	row, ok := c.npcs.FindID(int64(s.TemplateID))
	if !ok {
		return fmt.Errorf("shared hold template absent from catalog")
	}
	for name, want := range map[string]uint32{"model_id": r.Model, "ai_file_id": r.AI, "npc_ai_param_id": *r.Param,
		"base_skill_id": r.Base, "npc_ai_client_param_id": *r.ClientParam, "level": r.Level, "faction_id": r.Faction,
		"equip_weapons_id": r.WeaponPack, "npc_posture_set_id": *r.PostureSet} {
		got, err := integer(c.npcs, row, name)
		if err != nil || got != want {
			return fmt.Errorf("shared hold source field %s changed", name)
		}
	}
	for name, want := range map[string]bool{"aggression": *r.Aggressive, "base_skill_strafe": *r.Strafe, "activate_ai_always": *r.Always} {
		got, err := sourceBool(c.npcs, row, name)
		if err != nil || got != want {
			return fmt.Errorf("shared hold source flag %s changed", name)
		}
	}
	delay, err := c.npcs.Get(row, "base_skill_delay")
	if err != nil || !delay.Valid || (delay.Kind != catalog.Float && delay.Kind != catalog.Integer) ||
		(delay.Kind == catalog.Float && math.Float64bits(delay.Float) != 0) || (delay.Kind == catalog.Integer && delay.Integer != 0) {
		return fmt.Errorf("shared hold delay changed")
	}
	so, err := c.npcs.Get(row, "so_state")
	if err != nil || !so.Valid || so.Kind != catalog.Text || so.Text != *r.SoState {
		return fmt.Errorf("shared hold smart-object state changed")
	}
	return nil
}
