package entity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

func sharedRoamingFixture(t *testing.T) []byte {
	t.Helper()
	b, e := os.ReadFile("testdata/solo-roaming-model10-source.v1.json")
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestAggressiveRoamingSourceCannotAliasPassiveDefinitionLab(t *testing.T) {
	c := &Content{}
	aggressive, err := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: "testdata/aggressive-solo-roaming-basic4-source.v1.json", SHA256: SharedAggressiveSoloRoamingSourceSHA256Lab})
	if err != nil || !aggressive.Aggressive() || aggressive.TemplateCount() != 24 || !aggressive.Contains(3486) || aggressive.Contains(3497) || aggressive.BasicMaxRange() != 4 {
		t.Fatal("original aggressive armed source", aggressive, err)
	}
	passive, err := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: "testdata/solo-roaming-model10-source.v1.json", SHA256: SharedSoloRoamingSourceSHA256Lab})
	if err != nil || passive == aggressive || passive.Aggressive() || passive.Contains(3486) || !passive.Contains(3497) {
		t.Fatal("aggressive definition aliased passive idle", err)
	}
	raw, err := os.ReadFile("testdata/aggressive-solo-roaming-basic4-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeSharedSoloRoamingSourceLab(raw); err == nil {
		t.Fatal("aggressive source admitted as passive")
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	document["templates"].([]any)[0].(map[string]any)["aggressive"] = false
	changed, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeSoloRoamingSourceLab(changed, "aa10-shared-aggressive-solo-roaming-model10-basic4-v1"); err == nil {
		t.Fatal("passive flag admitted in aggressive cohort")
	}
}

func TestSharedSoloRoamingDefinitionRequiresExplicitOriginalFieldsLab(t *testing.T) {
	original := sharedRoamingFixture(t)
	source, e := decodeSharedSoloRoamingSourceLab(original)
	if e != nil || source.TemplateCount() != 158 || !source.Contains(3497) || !source.Contains(3626) || source.Contains(8172) || source.Contains(0) {
		t.Fatalf("original cohort: %v %v", source, e)
	}
	var absent *SharedSoloRoamingSourceLab
	if absent.Contains(3497) || absent.TemplateCount() != 0 {
		t.Fatal("nil source grants capability")
	}
	mutations := []func(map[string]any){
		func(d map[string]any) { delete(d, "parameters") },
		func(d map[string]any) { d["idle_skills"] = nil },
		func(d map[string]any) { d["additional_skills"] = []any{1} },
		func(d map[string]any) { d["unknown"] = true },
		func(d map[string]any) { d["scope"] = "other" },
		func(d map[string]any) { d["templates"] = []any{} },
		func(d map[string]any) { d["roaming_distances"] = []any{1, 7} },
	}
	for _, name := range []string{"ai_param_id", "aggressive", "base_skill_strafe", "base_skill_delay_bits", "activate_ai_always", "ai_client_param_id"} {
		field := name
		mutations = append(mutations, func(d map[string]any) { delete(d["templates"].([]any)[0].(map[string]any), field) })
	}
	for field, value := range map[string]any{"template_id": 0, "model_id": 11, "ai_file_id": 27, "ai_param_id": 1, "base_skill_id": 3, "aggressive": true, "base_skill_strafe": false, "base_skill_delay_bits": 2147483648, "activate_ai_always": true, "ai_client_param_id": 1, "source_row_sha256": ""} {
		key, v := field, value
		mutations = append(mutations, func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)[key] = v })
	}
	mutations = append(mutations, func(d map[string]any) { rows := d["templates"].([]any); rows[1] = rows[0] }, func(d map[string]any) { rows := d["templates"].([]any); rows[0], rows[1] = rows[1], rows[0] })
	for i, mutate := range mutations {
		var d map[string]any
		if e = json.Unmarshal(original, &d); e != nil {
			t.Fatal(e)
		}
		mutate(d)
		b, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = decodeSharedSoloRoamingSourceLab(b); e == nil {
			t.Fatalf("unsupported or missing field accepted: mutation %d", i)
		}
	}
	if _, e = decodeSharedSoloRoamingSourceLab(append(original, []byte("{}")...)); e == nil {
		t.Fatal("trailing document accepted")
	}
}

func TestSharedSoloRoamingSourceReusesDefinitionButVerifiesEveryAssetLab(t *testing.T) {
	c := &Content{}
	source, e := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: "testdata/solo-roaming-model10-source.v1.json", SHA256: SharedSoloRoamingSourceSHA256Lab})
	if e != nil {
		t.Fatal(e)
	}
	alias := filepath.Join(t.TempDir(), "same.json")
	if e = os.WriteFile(alias, sharedRoamingFixture(t), 0600); e != nil {
		t.Fatal(e)
	}
	again, e := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: alias, SHA256: SharedSoloRoamingSourceSHA256Lab})
	if e != nil || again != source || len(c.soloRoamingAssets) != 2 {
		t.Fatal("shared definition copied", e)
	}
	corrupt := sharedRoamingFixture(t)
	corrupt[len(corrupt)/2] ^= 1
	bad := filepath.Join(t.TempDir(), "changed.json")
	if e = os.WriteFile(bad, corrupt, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: bad, SHA256: SharedSoloRoamingSourceSHA256Lab}); e == nil {
		t.Fatal("cache trusted unverified alias")
	}
	if len(c.soloRoamingAssets) != 2 || c.soloRoaming != source {
		t.Fatal("rejection mutated shared definition")
	}
	if _, e = c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: alias, SHA256: ""}); e == nil {
		t.Fatal("missing source hash accepted")
	}
}

func TestSharedSoloRoamingOriginalCatalogAndMembershipLab(t *testing.T) {
	path := os.Getenv("ZONEGO_GUARD_CATALOG")
	if path == "" {
		t.Skip("explicit original catalog required")
	}
	cat, e := catalog.Load(path, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if e != nil {
		t.Fatal(e)
	}
	c, e := NewContent(cat)
	if e != nil {
		t.Fatal(e)
	}
	source, e := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: "testdata/solo-roaming-model10-source.v1.json", SHA256: SharedSoloRoamingSourceSHA256Lab})
	if e != nil {
		t.Fatal(e)
	}
	// Original authored singleton3626/4643 in owner178. This checks source and
	// spawner membership only: it does not certify its new physical/nav cell,
	// position activation, faction, attack permission or an integrated scene.
	spawn := Spawn{SpawnerID: 4643, SpawnerType: 3523, TemplateID: 3626, Scale: 1, X: 922.739, Y: 334.468, Z: 106.969, Heading: -2.44346}
	if e = c.ValidateSharedSoloRoamingSpawnLab(spawn, source); e != nil {
		t.Fatal("different original template rejected", e)
	}
	for _, mutate := range []func(*Spawn){func(s *Spawn) { s.TemplateID = 8172 }, func(s *Spawn) { s.TemplateID = 3497 }, func(s *Spawn) { s.SpawnerType = 3394 }, func(s *Spawn) { s.Scale = 2 }, func(s *Spawn) { s.Member = 1 }, func(s *Spawn) { s.GroupType = 1 }, func(s *Spawn) { s.GroupID = 1 }, func(s *Spawn) { s.GroupMember = 1 }} {
		bad := spawn
		mutate(&bad)
		if e = c.ValidateSharedSoloRoamingSpawnLab(bad, source); e == nil {
			t.Fatal("wrong member/group/source accepted", bad)
		}
	}
	if e = c.ValidateSharedSoloRoamingSpawnLab(spawn, nil); e == nil {
		t.Fatal("missing source admitted")
	}
}

func TestSharedSoloRoamingArmedSourceHasIndependentCacheAndNoFistFallbackLab(t *testing.T) {
	c := &Content{}
	idle, err := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: "testdata/solo-roaming-model10-source.v1.json", SHA256: SharedSoloRoamingSourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	input := NavigationAsset{Path: "testdata/solo-roaming-model10-basic4-source.v1.json", SHA256: SharedSoloRoamingArmedSourceSHA256Lab}
	armed, err := c.LoadSharedSoloRoamingSourceLab(input)
	if err != nil || armed == idle || armed.TemplateCount() != 21 || !armed.Contains(1599) || !armed.Contains(3497) || armed.Contains(3626) || idle.TemplateCount() != 158 || !idle.Contains(3626) {
		t.Fatal("armed source aliases or widens the full idle definition", err)
	}
	again, err := c.LoadSharedSoloRoamingSourceLab(input)
	if err != nil || again != armed {
		t.Fatal("armed immutable source copied", err)
	}
	data, err := os.ReadFile(input.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = decodeSharedSoloRoamingSourceLab(data); err == nil {
		t.Fatal("armed scope silently treated as the full idle source")
	}
	if _, err = c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: input.Path, SHA256: SharedSoloRoamingSourceSHA256Lab}); err == nil {
		t.Fatal("full cache trusted the different armed bytes")
	}
	data[len(data)/2] ^= 1
	changed := filepath.Join(t.TempDir(), "armed-changed.json")
	if err = os.WriteFile(changed, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: changed, SHA256: SharedSoloRoamingArmedSourceSHA256Lab}); err == nil {
		t.Fatal("armed cache trusted an unverified alias")
	}
}

func TestUnarmedRoamingSourceHasPinnedRangeAndSeparateImmutableMembershipLab(t *testing.T) {
	c := &Content{}
	idle, err := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: "testdata/solo-roaming-model10-source.v1.json", SHA256: SharedSoloRoamingSourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	armed, err := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: "testdata/solo-roaming-model10-basic4-source.v1.json", SHA256: SharedSoloRoamingArmedSourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	input := NavigationAsset{Path: "testdata/solo-roaming-model10-basic3-source.v1.json", SHA256: SharedSoloRoamingUnarmedSourceSHA256Lab}
	unarmed, err := c.LoadSharedSoloRoamingSourceLab(input)
	if err != nil || unarmed == idle || unarmed == armed || unarmed.TemplateCount() != 132 || !unarmed.Contains(551) || !unarmed.Contains(3626) || unarmed.Contains(1599) || unarmed.Contains(3497) || unarmed.Contains(3653) {
		t.Fatal("unarmed source widens/aliases original membership", err)
	}
	if idle.BasicMaxRange() != 0 || armed.BasicMaxRange() != 4 || unarmed.BasicMaxRange() != 3 {
		t.Fatal("idle/armed/empty hand range capability confused")
	}
	var absent *SharedSoloRoamingSourceLab
	if absent.BasicMaxRange() != 0 {
		t.Fatal("absent definition grants range")
	}
	again, err := c.LoadSharedSoloRoamingSourceLab(input)
	if err != nil || again != unarmed {
		t.Fatal("unarmed definition copied", err)
	}
	for _, sha := range []string{SharedSoloRoamingSourceSHA256Lab, SharedSoloRoamingArmedSourceSHA256Lab, "unknown"} {
		if _, err := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: input.Path, SHA256: sha}); err == nil {
			t.Fatal("other cohort/hash borrowed unarmed bytes", sha)
		}
	}
	data, err := os.ReadFile(input.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = decodeSharedSoloRoamingSourceLab(data); err == nil {
		t.Fatal("unarmed scope accepted as idle")
	}
	data[len(data)/2] ^= 1
	changed := filepath.Join(t.TempDir(), "unarmed-changed.json")
	if err = os.WriteFile(changed, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: changed, SHA256: SharedSoloRoamingUnarmedSourceSHA256Lab}); err == nil {
		t.Fatal("verified cache trusts changed source alias")
	}
}

func TestGroundRoamingSourcePreservesIndependentModelsAndBodyMembershipLab(t *testing.T) {
	c := &Content{}
	input := NavigationAsset{Path: "testdata/solo-roaming-ground-basic3-source.v1.json", SHA256: SharedGroundSoloRoamingSourceSHA256Lab}
	ground, err := c.LoadSharedSoloRoamingSourceLab(input)
	if err != nil || ground.TemplateCount() != 3 || ground.BasicMaxRange() != 3 || ground.Aggressive() {
		t.Fatal(ground, err)
	}
	for id, model := range map[uint32]uint32{3475: 312, 3492: 316, 7648: 219} {
		if !ground.Contains(id) || ground.ModelID(id) != model {
			t.Fatal("source model identity changed", id)
		}
	}
	if ground.ModelID(3497) != 0 || ground.Contains(3497) || c.soloRoamingGround != ground || c.soloRoamingUnarmed != nil {
		t.Fatal("ground source borrowed humanoid membership")
	}
	again, err := c.LoadSharedSoloRoamingSourceLab(input)
	if err != nil || again != ground {
		t.Fatal("ground definitions not shared", err)
	}
	raw, err := os.ReadFile(input.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeSharedSoloRoamingSourceLab(raw); err == nil {
		t.Fatal("ground source accepted as old humanoid profile")
	}
	for _, sha := range []string{SharedSoloRoamingSourceSHA256Lab, SharedSoloRoamingUnarmedSourceSHA256Lab, SharedAggressiveSoloRoamingSourceSHA256Lab} {
		if _, err := c.LoadSharedSoloRoamingSourceLab(NavigationAsset{Path: input.Path, SHA256: sha}); err == nil {
			t.Fatal("source crossed exact profile", sha)
		}
	}
}
