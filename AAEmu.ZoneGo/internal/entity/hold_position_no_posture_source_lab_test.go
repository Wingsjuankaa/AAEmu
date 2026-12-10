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

func TestHoldArmedNoPostureDefinitionsDoNotAliasEitherLoadOrderLab(t *testing.T) {
	inputs := []NavigationAsset{
		{Path: "testdata/hold-position-no-posture3597-source.v1.json", SHA256: SharedHoldNoPostureSourceSHA256Lab},
		{Path: "testdata/hold-position-no-posture10584-source.v1.json", SHA256: SharedHoldNoPostureArmedSourceSHA256Lab},
	}
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		c := &Content{}
		first, err := c.LoadSharedHoldPositionSourceLab(inputs[order[0]])
		if err != nil {
			t.Fatal(err)
		}
		second, err := c.LoadSharedHoldPositionSourceLab(inputs[order[1]])
		if err != nil || first == second {
			t.Fatal("different source definitions alias", err)
		}
		for i, id := range []uint32{3597, 10584} {
			source, e := c.LoadSharedHoldPositionSourceLab(inputs[i])
			if e != nil || !source.Contains(id) || source.Contains([]uint32{10584, 3597}[i]) {
				t.Fatal("cached definition lost exact membership", e)
			}
			alias := NavigationAsset{Path: filepath.Join(t.TempDir(), "alias.json"), SHA256: inputs[i].SHA256}
			data, e := os.ReadFile(inputs[i].Path)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(alias.Path, data, 0600); e != nil {
				t.Fatal(e)
			}
			again, e := c.LoadSharedHoldPositionSourceLab(alias)
			if e != nil || again != source {
				t.Fatal("same source was copied", e)
			}
			bad := NavigationAsset{Path: filepath.Join(t.TempDir(), "cross-source.json"), SHA256: inputs[i].SHA256}
			data, e = os.ReadFile(inputs[1-i].Path)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(bad.Path, data, 0600); e != nil {
				t.Fatal(e)
			}
			if _, e = c.LoadSharedHoldPositionSourceLab(bad); e == nil {
				t.Fatal("known SHA trusted an unverified cross-source path")
			}
		}
		if len(c.holdNoPostureBySHA) != 2 || len(c.holdNoPostureAssets) != 4 {
			t.Fatal("invalid alias entered the cache")
		}
	}
}

func TestHoldArmedNoPostureRequiresExactOriginalSourceLab(t *testing.T) {
	b, err := os.ReadFile("testdata/hold-position-no-posture10584-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := decodeSharedHoldNoPostureSourceLab(b)
	if err != nil {
		t.Fatal(err)
	}
	if action, known := s.DefaultPostureActionLab(10584); !known || action != 0 || s.Contains(3597) {
		t.Fatal("armed None source identity changed")
	}
	for _, mutation := range []struct {
		field string
		value any
	}{
		{"template_id", 3597}, {"template_id", 10585}, {"level", 50}, {"faction_id", 101},
		{"weapon_pack_id", 130}, {"mainhand_item_id", 0}, {"holdable_id", 0},
		{"posture_set_id", nil}, {"default_anim_action_id", nil}, {"default_anim_action_id", 75},
		{"source_row_sha256", ""}, {"so_state", nil}, {"base_skill_delay_bits", 0x80000000},
	} {
		var d map[string]any
		if err = json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		d["templates"].([]any)[0].(map[string]any)[mutation.field] = mutation.value
		bad, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = decodeSharedHoldNoPostureSourceLab(bad); e == nil {
			t.Fatal("changed source accepted", mutation.field)
		}
	}
}

func TestHoldArmedNoPostureOriginalCatalogMembershipLab(t *testing.T) {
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
	s, err := c.LoadSharedHoldPositionSourceLab(NavigationAsset{Path: "testdata/hold-position-no-posture10584-source.v1.json", SHA256: SharedHoldNoPostureArmedSourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	p := Spawn{SpawnerID: 66020, SpawnerType: 11752, TemplateID: 10584, X: 2535.67, Y: 297.135, Z: 101.223, Heading: 4.69387e-7, Scale: 1}
	if err = c.ValidateSharedHoldPositionSpawnLab(p, s); err != nil {
		t.Fatal("original armed None membership", err)
	}
	for _, mutate := range []func(*Spawn){func(p *Spawn) { p.TemplateID = 3597 }, func(p *Spawn) { p.GroupID = 1 }, func(p *Spawn) { p.SpawnerType = 3494 }} {
		bad := p
		mutate(&bad)
		if err = c.ValidateSharedHoldPositionSpawnLab(bad, s); err == nil {
			t.Fatal("unqualified armed None source admitted")
		}
	}
}
