package entity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

// Immutable full-r575/ALB-qualified AI15 representative. This is not the AI13
// roaming cohort, a placement certificate, or permission to mutate World actors.
const SharedHoldPositionSourceSHA256Lab = "351f9ccc1b5da5e13321f0c305b0f6f818a9c89cf31c905394b3fc83eb15dfdc"

type SharedHoldPositionSourceLab struct {
	templateID, defaultAnimActionID uint32
	templates                       map[uint32]holdPositionTemplateLab
}

func (s *SharedHoldPositionSourceLab) Contains(id uint32) bool {
	if s == nil {
		return false
	}
	if s.templates != nil {
		_, ok := s.templates[id]
		return ok
	}
	return s.templateID != 0 && s.templateID == id
}

func (s *SharedHoldPositionSourceLab) DefaultAnimActionIDFor(id uint32) uint32 {
	if !s.Contains(id) {
		return 0
	}
	if s.templates != nil {
		return *s.templates[id].DefaultAnim
	}
	return s.defaultAnimActionID
}

// The bool distinguishes a known source with no authored posture (action0)
// from an unknown template. Zero alone is never source membership.
func (s *SharedHoldPositionSourceLab) DefaultPostureActionLab(id uint32) (uint32, bool) {
	return s.DefaultAnimActionIDFor(id), s.Contains(id)
}

func (s *SharedHoldPositionSourceLab) DefaultAnimActionID() uint32 {
	if s == nil {
		return 0
	}
	return s.defaultAnimActionID
}

type holdPositionTemplateLab struct {
	soloRoamingTemplateLab         // Common source fields only; AI15 is checked separately.
	Level                  uint32  `json:"level"`
	Faction                uint32  `json:"faction_id"`
	WeaponPack             uint32  `json:"weapon_pack_id"`
	Mainhand               uint32  `json:"mainhand_item_id"`
	Holdable               uint32  `json:"holdable_id"`
	PostureSet             *uint32 `json:"posture_set_id"`
	DefaultAnim            *uint32 `json:"default_anim_action_id"`
	TalkAnim               *string `json:"talk_anim,omitempty"`
	SoState                *string `json:"so_state"`
}

type holdPositionSourceDocumentLab struct {
	Version    int                       `json:"schema_version"`
	Scope      string                    `json:"scope"`
	Templates  []holdPositionTemplateLab `json:"templates"`
	Parameters []json.RawMessage         `json:"parameters"`
	Idle       []json.RawMessage         `json:"idle_skills"`
	Additional []json.RawMessage         `json:"additional_skills"`
	Contract   *struct {
		ContinuousStick *bool  `json:"continuous_stick"`
		SavesDirection  *bool  `json:"saves_idle_direction"`
		ReturnSpawn     *bool  `json:"return_spawn_position_when_absent"`
		ReturnThreshold uint32 `json:"return_threshold_metres"`
		UpdateTimeout   uint32 `json:"update_timeout_seconds"`
		IdleFlags       uint32 `json:"idle_use_skill_flags"`
		IdleAllowBase   *bool  `json:"idle_allow_base"`
	} `json:"idle_contract"`
	Provenance json.RawMessage `json:"provenance"`
	Meaning    string          `json:"meaning"`
}

func decodeHoldPositionDocumentLab(data []byte) (holdPositionSourceDocumentLab, error) {
	var d holdPositionSourceDocumentLab
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || d.Version != 1 ||
		d.Parameters == nil || len(d.Parameters) != 0 || d.Idle == nil || len(d.Idle) != 0 ||
		d.Additional == nil || len(d.Additional) != 0 || d.Contract == nil {
		return d, fmt.Errorf("shared original hold-position definition shape")
	}
	c := d.Contract
	if c.ContinuousStick == nil || *c.ContinuousStick || c.SavesDirection == nil || !*c.SavesDirection ||
		c.ReturnSpawn == nil || !*c.ReturnSpawn || c.ReturnThreshold != 3 || c.UpdateTimeout != 2 ||
		c.IdleFlags != 4 || c.IdleAllowBase == nil || *c.IdleAllowBase {
		return d, fmt.Errorf("unsupported original hold idle contract")
	}
	return d, nil
}

func qualifiedHoldTemplateCoreLab(r holdPositionTemplateLab) bool {
	return qualifiedHoldTemplateCoreModelLab(r, 10)
}

func qualifiedHoldTemplateCoreModelLab(r holdPositionTemplateLab, model uint32) bool {
	return r.PostureSet != nil && r.DefaultAnim != nil && r.Model == model && r.AI == 15 && r.Param != nil && *r.Param == 0 && r.Base == 2 &&
		r.Aggressive != nil && !*r.Aggressive && r.Strafe != nil && *r.Strafe && r.DelayBits != nil && *r.DelayBits == 0 &&
		r.Always != nil && !*r.Always && r.ClientParam != nil && *r.ClientParam == 0 && r.SoState != nil && *r.SoState == ""
}

func decodeSharedHoldPositionSourceLab(data []byte) (*SharedHoldPositionSourceLab, error) {
	d, err := decodeHoldPositionDocumentLab(data)
	if err != nil || d.Scope != "aa10-shared-hold-position3484-source-v1" || len(d.Templates) != 1 {
		return nil, fmt.Errorf("shared original3484 hold-position definition shape")
	}
	r := d.Templates[0]
	if r.ID != 3484 || !qualifiedHoldTemplateCoreLab(r) ||
		r.Level != 5 || r.Faction != 115 || r.WeaponPack != 39 || r.Mainhand != 1830 || r.Holdable != 9 ||
		*r.PostureSet != 49 || *r.DefaultAnim != 75 || r.SoState == nil || *r.SoState != "" ||
		r.RowSHA != "d89315cfdd05a4b36538f6d172d5e9154b3cb7787ad9e5c4d318a544cff7dea0" {
		return nil, fmt.Errorf("incomplete or unsupported original hold-position contract")
	}
	return &SharedHoldPositionSourceLab{templateID: r.ID, defaultAnimActionID: *r.DefaultAnim}, nil
}

func (c *Content) LoadSharedHoldPositionSourceLab(input NavigationAsset) (*SharedHoldPositionSourceLab, error) {
	if input.SHA256 == SharedHoldDefinedFist3SourceSHA256Lab {
		return c.loadSharedHoldDefinedFist3SourceLab(input)
	}
	if input.SHA256 == SharedHoldNoPostureSourceSHA256Lab || input.SHA256 == SharedHoldNoPostureArmedSourceSHA256Lab {
		return c.loadSharedHoldNoPostureSourceLab(input)
	}
	if input.SHA256 == SharedHoldBasic4SourceSHA256Lab || input.SHA256 == SharedHoldPriestSourceSHA256Lab || input.SHA256 == SharedHoldCrossarmSourceSHA256Lab {
		return c.loadSharedHoldBasic4SourceLab(input)
	}
	if c == nil || input.SHA256 != SharedHoldPositionSourceSHA256Lab {
		return nil, fmt.Errorf("unqualified shared hold-position source")
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	if c.holdPositionAssets[input] {
		return c.holdPosition, nil
	}
	data, err := asset.Read(input.Path, input.SHA256, 32<<10)
	if err != nil {
		return nil, err
	}
	if c.holdPosition == nil {
		c.holdPosition, err = decodeSharedHoldPositionSourceLab(data)
		if err != nil {
			return nil, err
		}
	}
	if c.holdPositionAssets == nil {
		c.holdPositionAssets = make(map[NavigationAsset]bool)
	}
	c.holdPositionAssets[input] = true
	return c.holdPosition, nil
}

// Qualifies catalog and spawner membership, not authored placement, navigation,
// current posture, runtime support, aggro permission, or combat authorization.
func (c *Content) ValidateSharedHoldPositionSpawnLab(s Spawn, source *SharedHoldPositionSourceLab) error {
	if c == nil || !source.Contains(s.TemplateID) || s.GroupType != 0 || s.GroupID != 0 || s.GroupMember != 0 {
		return fmt.Errorf("qualified ungrouped hold-position source required")
	}
	if err := c.ValidateSpawn(s); err != nil {
		return err
	}
	if source.templates != nil {
		return c.validateSharedHoldBasic4SpawnLab(s, source.templates[s.TemplateID])
	}
	row, ok := c.npcs.FindID(int64(s.TemplateID))
	if !ok {
		return fmt.Errorf("hold-position template absent from shared catalog")
	}
	for name, want := range map[string]uint32{"model_id": 10, "ai_file_id": 15, "npc_ai_param_id": 0,
		"base_skill_id": 2, "npc_ai_client_param_id": 0, "level": 5, "faction_id": 115,
		"equip_weapons_id": 39, "npc_posture_set_id": 49} {
		got, err := integer(c.npcs, row, name)
		if err != nil || got != want {
			return fmt.Errorf("hold-position source field %s changed", name)
		}
	}
	for name, want := range map[string]bool{"aggression": false, "base_skill_strafe": true, "activate_ai_always": false} {
		got, err := sourceBool(c.npcs, row, name)
		if err != nil || got != want {
			return fmt.Errorf("hold-position source flag %s changed", name)
		}
	}
	delay, err := c.npcs.Get(row, "base_skill_delay")
	if err != nil || !delay.Valid || (delay.Kind != catalog.Float && delay.Kind != catalog.Integer) ||
		(delay.Kind == catalog.Float && math.Float64bits(delay.Float) != 0) ||
		(delay.Kind == catalog.Integer && delay.Integer != 0) {
		return fmt.Errorf("hold-position source delay changed")
	}
	so, err := c.npcs.Get(row, "so_state")
	if err != nil || !so.Valid || so.Kind != catalog.Text || so.Text != "" {
		return fmt.Errorf("hold-position source smart-object state changed")
	}
	return nil
}
