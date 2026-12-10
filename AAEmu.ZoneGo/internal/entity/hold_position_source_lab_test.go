package entity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

func holdPositionFixtureLab(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/hold-position3484-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHoldPositionDefinitionDoesNotAliasRoamingOrDiscardPostureLab(t *testing.T) {
	original := holdPositionFixtureLab(t)
	s, err := decodeSharedHoldPositionSourceLab(original)
	if err != nil || !s.Contains(3484) || s.Contains(3497) || s.Contains(0) || s.DefaultAnimActionID() != 75 {
		t.Fatal("original hold-position source", s, err)
	}
	var absent *SharedHoldPositionSourceLab
	if absent.Contains(3484) || absent.DefaultAnimActionID() != 0 {
		t.Fatal("nil source grants a posture")
	}
	mutations := []func(map[string]any){
		func(d map[string]any) { d["scope"] = "aa10-shared-solo-roaming-model10-v1" },
		func(d map[string]any) { d["idle_skills"] = []any{2} },
		func(d map[string]any) { d["parameters"] = nil },
		func(d map[string]any) { d["additional_skills"] = []any{2} },
		func(d map[string]any) { d["templates"] = []any{} },
		func(d map[string]any) { d["idle_contract"] = nil },
		func(d map[string]any) { d["unknown"] = true },
	}
	for field, value := range map[string]any{"template_id": 3497, "ai_file_id": 13, "model_id": 11,
		"aggressive": true, "ai_param_id": 1, "base_skill_strafe": false, "base_skill_delay_bits": 2147483648,
		"activate_ai_always": true, "ai_client_param_id": 1, "base_skill_id": 3, "level": 1,
		"faction_id": 1, "weapon_pack_id": 0, "mainhand_item_id": 0, "holdable_id": 0,
		"posture_set_id": 0, "default_anim_action_id": 0, "so_state": "other", "source_row_sha256": ""} {
		key, v := field, value
		mutations = append(mutations, func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)[key] = v })
	}
	for _, field := range []string{"ai_param_id", "aggressive", "base_skill_strafe", "base_skill_delay_bits", "activate_ai_always", "ai_client_param_id", "so_state"} {
		key := field
		mutations = append(mutations, func(d map[string]any) { delete(d["templates"].([]any)[0].(map[string]any), key) })
	}
	for _, field := range []string{"continuous_stick", "saves_idle_direction", "return_spawn_position_when_absent", "idle_allow_base", "return_threshold_metres", "update_timeout_seconds", "idle_use_skill_flags"} {
		key := field
		mutations = append(mutations, func(d map[string]any) { delete(d["idle_contract"].(map[string]any), key) })
	}
	for field, value := range map[string]any{"continuous_stick": true, "saves_idle_direction": false,
		"return_spawn_position_when_absent": false, "idle_allow_base": true, "return_threshold_metres": 4,
		"update_timeout_seconds": 3, "idle_use_skill_flags": 7} {
		key, v := field, value
		mutations = append(mutations, func(d map[string]any) { d["idle_contract"].(map[string]any)[key] = v })
	}
	for i, mutate := range mutations {
		var d map[string]any
		if err := json.Unmarshal(original, &d); err != nil {
			t.Fatal(err)
		}
		mutate(d)
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = decodeSharedHoldPositionSourceLab(b); err == nil {
			t.Fatalf("unsupported definition accepted: %d", i)
		}
	}
	if _, err = decodeSharedHoldPositionSourceLab(append(original, []byte("{}")...)); err == nil {
		t.Fatal("trailing document")
	}
	if _, err = decodeSharedSoloRoamingSourceLab(original); err == nil {
		t.Fatal("AI15 became AI13 membership")
	}
}

func TestHoldPositionDefinitionIsSharedButEveryAliasMustMatchPinnedSourceLab(t *testing.T) {
	c := &Content{}
	input := NavigationAsset{Path: "testdata/hold-position3484-source.v1.json", SHA256: SharedHoldPositionSourceSHA256Lab}
	s, err := c.LoadSharedHoldPositionSourceLab(input)
	if err != nil {
		t.Fatal(err)
	}
	alias := NavigationAsset{Path: filepath.Join(t.TempDir(), "same.json"), SHA256: input.SHA256}
	if err = os.WriteFile(alias.Path, holdPositionFixtureLab(t), 0600); err != nil {
		t.Fatal(err)
	}
	again, err := c.LoadSharedHoldPositionSourceLab(alias)
	if err != nil || s != again || len(c.holdPositionAssets) != 2 {
		t.Fatal("definition copied or alias not verified", err)
	}
	bad := NavigationAsset{Path: filepath.Join(t.TempDir(), "changed.json"), SHA256: input.SHA256}
	if err = os.WriteFile(bad.Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LoadSharedHoldPositionSourceLab(bad); err == nil {
		t.Fatal("unverified alias trusted cache")
	}
	input.SHA256 = SharedSoloRoamingSourceSHA256Lab
	if _, err = c.LoadSharedHoldPositionSourceLab(input); err == nil {
		t.Fatal("other family granted membership")
	}
	if c.holdPosition != s || len(c.holdPositionAssets) != 2 || c.soloRoaming != nil {
		t.Fatal("rejection mutated caches")
	}
}

func TestHoldPositionOriginalCatalogAndSpawnerMembershipLab(t *testing.T) {
	path := os.Getenv("ZONEGO_GUARD_CATALOG")
	if path == "" {
		t.Skip("explicit original catalog required")
	}
	cat, err := catalog.Load(path, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	source, err := c.LoadSharedHoldPositionSourceLab(NavigationAsset{Path: "testdata/hold-position3484-source.v1.json", SHA256: SharedHoldPositionSourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	// Only catalog/spawner membership here. Actual authored placement must still
	// pass placement.Load and geometry admission before a runtime can use it.
	spawn := Spawn{SpawnerID: 4795, SpawnerType: 3381, TemplateID: 3484, X: 805.88, Y: 1544.13, Z: 151.743, Heading: -0.2618, Scale: 1}
	if err = c.ValidateSharedHoldPositionSpawnLab(spawn, source); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Spawn){func(s *Spawn) { s.TemplateID = 3497 }, func(s *Spawn) { s.SpawnerType = 3394 },
		func(s *Spawn) { s.Scale = 2 }, func(s *Spawn) { s.Member = 1 }, func(s *Spawn) { s.GroupType = 1 },
		func(s *Spawn) { s.GroupID = 1 }, func(s *Spawn) { s.GroupMember = 1 }} {
		bad := spawn
		mutate(&bad)
		if err = c.ValidateSharedHoldPositionSpawnLab(bad, source); err == nil {
			t.Fatal("wrong source/group accepted", bad)
		}
	}
	if err = c.ValidateSharedHoldPositionSpawnLab(spawn, nil); err == nil {
		t.Fatal("missing definition accepted")
	}
}
