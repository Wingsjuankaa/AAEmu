package entity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

func holdNoPostureFixtureLab(t testing.TB) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/hold-position-no-posture3597-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHoldNoPostureConfirmedZeroDiffersFromUnknownLab(t *testing.T) {
	b := holdNoPostureFixtureLab(t)
	s, err := decodeSharedHoldNoPostureSourceLab(b)
	if err != nil {
		t.Fatal(err)
	}
	if action, known := s.DefaultPostureActionLab(3597); !known || action != 0 {
		t.Fatal("source absence lost")
	}
	for _, id := range []uint32{0, 3484, 3529, 7651} {
		if _, known := s.DefaultPostureActionLab(id); known {
			t.Fatal("unknown became absent posture", id)
		}
	}
	if _, known := new(SharedHoldPositionSourceLab).DefaultPostureActionLab(0); known {
		t.Fatal("zero handle became source")
	}
	for _, mutate := range []func(map[string]any){
		func(d map[string]any) { delete(d["templates"].([]any)[0].(map[string]any), "posture_set_id") },
		func(d map[string]any) { delete(d["templates"].([]any)[0].(map[string]any), "default_anim_action_id") },
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["default_anim_action_id"] = nil },
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["default_anim_action_id"] = 75 },
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["posture_set_id"] = 49 },
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["source_row_sha256"] = "" },
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["mainhand_item_id"] = 8143 },
		func(d map[string]any) { d["idle_skills"] = nil },
		func(d map[string]any) { d["idle_contract"].(map[string]any)["update_timeout_seconds"] = 3 },
	} {
		var d map[string]any
		if err = json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		mutate(d)
		bad, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = decodeSharedHoldNoPostureSourceLab(bad); e == nil {
			t.Fatal("unknown/changed source acquired no-action")
		}
	}
	if _, err = decodeSharedHoldPositionSourceLab(b); err == nil {
		t.Fatal("no-posture became positive3484 source")
	}
	if _, err = decodeSharedHoldBasic4SourceLab(b); err == nil {
		t.Fatal("no-posture became positive three-template source")
	}
}

func TestHoldNoPostureAliasesVerifyBeforeCachingLab(t *testing.T) {
	c := &Content{}
	input := NavigationAsset{Path: "testdata/hold-position-no-posture3597-source.v1.json", SHA256: SharedHoldNoPostureSourceSHA256Lab}
	s, err := c.LoadSharedHoldPositionSourceLab(input)
	if err != nil {
		t.Fatal(err)
	}
	alias := NavigationAsset{Path: filepath.Join(t.TempDir(), "alias.json"), SHA256: input.SHA256}
	if err = os.WriteFile(alias.Path, holdNoPostureFixtureLab(t), 0600); err != nil {
		t.Fatal(err)
	}
	again, err := c.LoadSharedHoldPositionSourceLab(alias)
	if err != nil || again != s || len(c.holdNoPostureAssets) != 2 {
		t.Fatal("definition copied", err)
	}
	bad := NavigationAsset{Path: filepath.Join(t.TempDir(), "bad.json"), SHA256: input.SHA256}
	if err = os.WriteFile(bad.Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LoadSharedHoldPositionSourceLab(bad); err == nil || len(c.holdNoPostureAssets) != 2 {
		t.Fatal("bad alias trusted shared handle")
	}
}

func TestHoldNoPostureOriginalCatalogMembershipLab(t *testing.T) {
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
	s, err := c.LoadSharedHoldPositionSourceLab(NavigationAsset{Path: "testdata/hold-position-no-posture3597-source.v1.json", SHA256: SharedHoldNoPostureSourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	p := Spawn{SpawnerID: 4859, SpawnerType: 3494, TemplateID: 3597, X: 1226.45, Y: 2042.32, Z: 127.965, Scale: 1}
	if err = c.ValidateSharedHoldPositionSpawnLab(p, s); err != nil {
		t.Fatal("original no-posture membership", err)
	}
	for _, mutate := range []func(*Spawn){func(p *Spawn) { p.TemplateID = 3484 }, func(p *Spawn) { p.GroupID = 1 }, func(p *Spawn) { p.GroupMember = 1 }, func(p *Spawn) { p.SpawnerType = 3381 }} {
		bad := p
		mutate(&bad)
		if err = c.ValidateSharedHoldPositionSpawnLab(bad, s); err == nil {
			t.Fatal("unqualified no-posture spawn admitted")
		}
	}
}
