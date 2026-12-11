package entity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

// Exact output of the source compiler over full87531. NpSkill/parameter absence
// is positively qualified there, not guessed from the five-table spawn catalog.
const SharedSoloRoamingSourceSHA256Lab = "61ba0f390122eea5e0c004aae2ccf9daaa845b7571f232619cd6e08c51ada4b4"

// Source-joined explicit mainhand min0/max4 subset, compiled from the same full
// SQLite. This does not include the original empty-hand/fist fallback.
const SharedSoloRoamingArmedSourceSHA256Lab = "44516415214cdf31078c62fa7ab2563e49c58712699dbce1742dd92882b7cbef"

// Original positive-pack/explicit-empty-mainhand subset. It never aliases idle
// or armed membership and cannot grant current World combat permission.
const SharedSoloRoamingUnarmedSourceSHA256Lab = "967342a7c2d6b335409be4ef0d6126376f558d7ee0c2d58be06fe912a95d42d9"

// Separately compiled original aggression=true/mainhand min0 max4 cohort.
// Membership alone grants no live acquisition or World action permission.
const SharedAggressiveSoloRoamingSourceSHA256Lab = "d915b86be94b0d34044e4e584e6ed23b1ac5df3c26756e3e9ab39f70137b5d0e"

// Positive original empty-mainhand ground subset, separate from model10 and idle.
const SharedGroundSoloRoamingSourceSHA256Lab = "eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904"

func IsSharedSoloRoamingFistSourceSHA256Lab(sha string) bool {
	return sha == SharedSoloRoamingUnarmedSourceSHA256Lab || sha == SharedGroundSoloRoamingSourceSHA256Lab
}

func IsSharedSoloRoamingSourceSHA256Lab(sha string) bool {
	return sha == SharedSoloRoamingSourceSHA256Lab || sha == SharedSoloRoamingArmedSourceSHA256Lab || IsSharedSoloRoamingFistSourceSHA256Lab(sha) || sha == SharedAggressiveSoloRoamingSourceSHA256Lab
}

type SharedSoloRoamingSourceLab struct {
	ids           []uint32
	models        []uint32
	basicMaxRange float32
	aggressive    bool
}

func (s *SharedSoloRoamingSourceLab) Aggressive() bool { return s != nil && s.aggressive }

// BasicMaxRange is zero for idle-only membership; only a pinned, separately
// joined original combat subset carries a band. It is shared per definition.
func (s *SharedSoloRoamingSourceLab) BasicMaxRange() float32 {
	if s == nil {
		return 0
	}
	return s.basicMaxRange
}

func (s *SharedSoloRoamingSourceLab) TemplateCount() int {
	if s == nil {
		return 0
	}
	return len(s.ids)
}

// Model identity comes from the pinned source row, never a humanoid fallback.
func (s *SharedSoloRoamingSourceLab) ModelID(id uint32) uint32 {
	if s == nil {
		return 0
	}
	i := sort.Search(len(s.ids), func(i int) bool { return s.ids[i] >= id })
	if i >= len(s.ids) || s.ids[i] != id {
		return 0
	}
	return s.models[i]
}

func (s *SharedSoloRoamingSourceLab) Contains(id uint32) bool {
	if s == nil {
		return false
	}
	i := sort.Search(len(s.ids), func(i int) bool { return s.ids[i] >= id })
	return i < len(s.ids) && s.ids[i] == id
}

type soloRoamingTemplateLab struct {
	ID          uint32  `json:"template_id"`
	Model       uint32  `json:"model_id"`
	AI          uint32  `json:"ai_file_id"`
	Param       *uint32 `json:"ai_param_id"`
	Base        uint32  `json:"base_skill_id"`
	Aggressive  *bool   `json:"aggressive"`
	Strafe      *bool   `json:"base_skill_strafe"`
	DelayBits   *uint32 `json:"base_skill_delay_bits"`
	Always      *bool   `json:"activate_ai_always"`
	ClientParam *uint32 `json:"ai_client_param_id"`
	RowSHA      string  `json:"source_row_sha256"`
}

func decodeSharedSoloRoamingSourceLab(data []byte) (*SharedSoloRoamingSourceLab, error) {
	return decodeSoloRoamingSourceLab(data, "aa10-shared-solo-roaming-model10-v1")
}
func decodeSoloRoamingSourceLab(data []byte, scope string) (*SharedSoloRoamingSourceLab, error) {
	var d struct {
		Version    int                      `json:"schema_version"`
		Scope      string                   `json:"scope"`
		Templates  []soloRoamingTemplateLab `json:"templates"`
		Parameters []json.RawMessage        `json:"parameters"`
		Idle       []json.RawMessage        `json:"idle_skills"`
		Additional []json.RawMessage        `json:"additional_skills"`
		Distances  []float64                `json:"roaming_distances"`
		Caller     json.RawMessage          `json:"caller_profile"`
		Provenance json.RawMessage          `json:"provenance"`
		Meaning    string                   `json:"meaning"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || d.Version != 1 || d.Scope != scope ||
		len(d.Templates) < 1 || len(d.Templates) > 256 || d.Parameters == nil || len(d.Parameters) != 0 || d.Idle == nil || len(d.Idle) != 0 ||
		d.Additional == nil || len(d.Additional) != 0 || len(d.Distances) != 2 || d.Distances[0] != 1 || d.Distances[1] != 6 {
		return nil, fmt.Errorf("shared original roaming definition shape")
	}
	// Caller/provenance are covered by the exact admitted artifact hash at load.
	// No decoder can grant a spawn, geometry, target or World skill by itself.
	s := &SharedSoloRoamingSourceLab{ids: make([]uint32, len(d.Templates)), models: make([]uint32, len(d.Templates))}
	if scope == "aa10-shared-aggressive-solo-roaming-model10-basic4-v1" {
		s.basicMaxRange, s.aggressive = 4, true
	}
	if scope == "aa10-shared-solo-roaming-model10-basic4-v1" {
		s.basicMaxRange = 4
	}
	if scope == "aa10-shared-solo-roaming-model10-basic3-v1" || scope == "aa10-shared-solo-roaming-ground-basic3-v1" {
		s.basicMaxRange = 3
	}
	for i, row := range d.Templates {
		modelKnown := row.Model == 10
		if scope == "aa10-shared-solo-roaming-ground-basic3-v1" {
			modelKnown = row.Model == 219 || row.Model == 312 || row.Model == 316
		}
		if row.ID == 0 || i > 0 && row.ID <= s.ids[i-1] || !modelKnown || row.AI != 13 || row.Base != 2 ||
			row.Param == nil || *row.Param != 0 || row.Aggressive == nil || *row.Aggressive != s.aggressive || row.Strafe == nil || !*row.Strafe ||
			row.DelayBits == nil || *row.DelayBits != 0 || row.Always == nil || *row.Always || row.ClientParam == nil || *row.ClientParam != 0 || len(row.RowSHA) != 64 {
			return nil, fmt.Errorf("incomplete or unsupported original roaming template")
		}
		s.ids[i], s.models[i] = row.ID, row.Model
	}
	return s, nil
}

func (c *Content) LoadSharedSoloRoamingSourceLab(input NavigationAsset) (*SharedSoloRoamingSourceLab, error) {
	if c == nil || !IsSharedSoloRoamingSourceSHA256Lab(input.SHA256) {
		return nil, fmt.Errorf("unqualified shared roaming source")
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	target := &c.soloRoaming
	scope := "aa10-shared-solo-roaming-model10-v1"
	if input.SHA256 == SharedSoloRoamingArmedSourceSHA256Lab {
		target = &c.soloRoamingArmed
		scope = "aa10-shared-solo-roaming-model10-basic4-v1"
	}
	if input.SHA256 == SharedSoloRoamingUnarmedSourceSHA256Lab {
		target = &c.soloRoamingUnarmed
		scope = "aa10-shared-solo-roaming-model10-basic3-v1"
	}
	if input.SHA256 == SharedGroundSoloRoamingSourceSHA256Lab {
		target = &c.soloRoamingGround
		scope = "aa10-shared-solo-roaming-ground-basic3-v1"
	}
	if input.SHA256 == SharedAggressiveSoloRoamingSourceSHA256Lab {
		target = &c.soloRoamingAggressive
		scope = "aa10-shared-aggressive-solo-roaming-model10-basic4-v1"
	}
	if c.soloRoamingAssets[input] {
		return *target, nil
	}
	data, err := asset.Read(input.Path, input.SHA256, 128<<10)
	if err != nil {
		return nil, err
	}
	if *target == nil {
		*target, err = decodeSoloRoamingSourceLab(data, scope)
		if err != nil {
			return nil, err
		}
	}
	if c.soloRoamingAssets == nil {
		c.soloRoamingAssets = make(map[NavigationAsset]bool)
	}
	c.soloRoamingAssets[input] = true
	return *target, nil
}

func (c *Content) ValidateSharedSoloRoamingSpawnLab(s Spawn, source *SharedSoloRoamingSourceLab) error {
	if c == nil || !source.Contains(s.TemplateID) || s.GroupType != 0 || s.GroupID != 0 || s.GroupMember != 0 {
		return fmt.Errorf("qualified solo roaming source and ungrouped descriptor required")
	}
	if err := c.ValidateSpawn(s); err != nil {
		return err
	}
	row, ok := c.npcs.FindID(int64(s.TemplateID))
	if !ok {
		return fmt.Errorf("roaming template absent from shared catalog")
	}
	for name, want := range map[string]uint32{"model_id": source.ModelID(s.TemplateID), "ai_file_id": 13, "npc_ai_param_id": 0, "base_skill_id": 2, "npc_ai_client_param_id": 0} {
		got, err := integer(c.npcs, row, name)
		if err != nil || got != want {
			return fmt.Errorf("roaming source field %s changed", name)
		}
	}
	for name, want := range map[string]bool{"aggression": source.aggressive, "base_skill_strafe": true, "activate_ai_always": false} {
		got, err := sourceBool(c.npcs, row, name)
		if err != nil || got != want {
			return fmt.Errorf("roaming source flag %s changed", name)
		}
	}
	delay, err := c.npcs.Get(row, "base_skill_delay")
	if err != nil || !delay.Valid {
		return fmt.Errorf("roaming source delay missing")
	}
	if delay.Kind == catalog.Float {
		if math.Float64bits(delay.Float) != 0 {
			return fmt.Errorf("unsupported original roaming delay")
		}
	} else if delay.Kind != catalog.Integer || delay.Integer != 0 {
		return fmt.Errorf("unsupported original roaming delay")
	}
	return nil
}
