package entity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

func holdBasic4FixtureLab(t testing.TB) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/hold-position-basic4-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSharedHoldBasic4KeepsDistinctOriginalDefaultsAndClosedMembershipLab(t *testing.T) {
	b := holdBasic4FixtureLab(t)
	s, err := decodeSharedHoldBasic4SourceLab(b)
	if err != nil || s.DefaultAnimActionID() != 0 {
		t.Fatal("shared definition has no single default", err)
	}
	for id, anim := range map[uint32]uint32{3484: 75, 3529: 69, 7651: 70} {
		if !s.Contains(id) || s.DefaultAnimActionIDFor(id) != anim {
			t.Fatal("per-template default lost", id)
		}
	}
	if s.Contains(3497) || s.Contains(0) || s.DefaultAnimActionIDFor(7113) != 0 {
		t.Fatal("unknown template gained membership")
	}
	mutations := []func(map[string]any){
		func(d map[string]any) { d["templates"].([]any)[1].(map[string]any)["default_anim_action_id"] = 75 },
		func(d map[string]any) { d["templates"].([]any)[2].(map[string]any)["mainhand_item_id"] = 0 },
		func(d map[string]any) { d["templates"].([]any)[1].(map[string]any)["source_row_sha256"] = "" },
		func(d map[string]any) { d["templates"].([]any)[1].(map[string]any)["so_state"] = nil },
		func(d map[string]any) { d["idle_contract"].(map[string]any)["return_threshold_metres"] = 2 },
		func(d map[string]any) { d["parameters"] = nil },
		func(d map[string]any) { rows := d["templates"].([]any); rows[1] = rows[0] },
		func(d map[string]any) { d["templates"] = d["templates"].([]any)[:2] },
		func(d map[string]any) { d["scope"] = "aa10-shared-hold-position3484-source-v1" },
	}
	for i, change := range mutations {
		var d map[string]any
		if err = json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		change(d)
		bad, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = decodeSharedHoldBasic4SourceLab(bad); e == nil {
			t.Fatal("unqualified shared source accepted", i)
		}
	}
	if _, err = decodeSharedHoldPositionSourceLab(b); err == nil {
		t.Fatal("new source impersonated legacy definition")
	}
	if _, err = decodeSharedSoloRoamingSourceLab(b); err == nil {
		t.Fatal("hold source became roaming membership")
	}
}

func TestSharedHoldBasic4AliasesVerifyBeforeSharingAndDoNotReplaceLegacyLab(t *testing.T) {
	c := &Content{}
	legacy, err := c.LoadSharedHoldPositionSourceLab(NavigationAsset{Path: "testdata/hold-position3484-source.v1.json", SHA256: SharedHoldPositionSourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	input := NavigationAsset{Path: "testdata/hold-position-basic4-source.v1.json", SHA256: SharedHoldBasic4SourceSHA256Lab}
	s, err := c.LoadSharedHoldPositionSourceLab(input)
	if err != nil {
		t.Fatal(err)
	}
	alias := NavigationAsset{Path: filepath.Join(t.TempDir(), "alias.json"), SHA256: input.SHA256}
	if err = os.WriteFile(alias.Path, holdBasic4FixtureLab(t), 0600); err != nil {
		t.Fatal(err)
	}
	again, err := c.LoadSharedHoldPositionSourceLab(alias)
	if err != nil || again != s || s == legacy || c.holdPosition != legacy || len(c.holdBasic4Assets) != 2 || len(c.holdPositionAssets) != 1 {
		t.Fatal("definitions copied or aliased across versions", err)
	}
	bad := NavigationAsset{Path: filepath.Join(t.TempDir(), "bad.json"), SHA256: input.SHA256}
	if err = os.WriteFile(bad.Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LoadSharedHoldPositionSourceLab(bad); err == nil || len(c.holdBasic4Assets) != 2 || c.holdBasic4BySHA[SharedHoldBasic4SourceSHA256Lab] != s {
		t.Fatal("bad alias trusted shared cache")
	}
}

func TestSharedHoldBasic4OriginalCatalogMembershipStillRejectsWrongGroupsAndWeaponsLab(t *testing.T) {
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
	s, err := c.LoadSharedHoldPositionSourceLab(NavigationAsset{Path: "testdata/hold-position-basic4-source.v1.json", SHA256: SharedHoldBasic4SourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	// Catalog-only admission. Authored location and geometry remain separate.
	for _, spawn := range []Spawn{{SpawnerID: 4795, SpawnerType: 3381, TemplateID: 3484, Scale: 1},
		{SpawnerID: 15755, SpawnerType: 3426, TemplateID: 3529, Scale: 1}, {SpawnerID: 15821, SpawnerType: 8506, TemplateID: 7651, Scale: 1}} {
		if err = c.ValidateSharedHoldPositionSpawnLab(spawn, s); err != nil {
			t.Fatal("original membership", spawn, err)
		}
		for _, change := range []func(*Spawn){func(v *Spawn) { v.TemplateID = 7113 }, func(v *Spawn) { v.SpawnerType = 3394 },
			func(v *Spawn) { v.GroupID = 1 }, func(v *Spawn) { v.Member = 1 }, func(v *Spawn) { v.Scale = 2 }} {
			bad := spawn
			change(&bad)
			if c.ValidateSharedHoldPositionSpawnLab(bad, s) == nil {
				t.Fatal("bad descriptor admitted", bad)
			}
		}
	}
}

func TestHoldPriestOriginalSourceAndUnchangedLegacyBoundaryLab(t *testing.T) {
	b, err := os.ReadFile("testdata/hold-position-basic4-priest-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	source, err := decodeSharedHoldBasic4SourceLab(b)
	if err != nil || !source.Contains(502) || len(source.templates) != 4 {
		t.Fatal("original four-template source", err)
	}
	if row := source.templates[502]; row.Model != 11 || row.Level != 50 || row.Mainhand != 26033 || *row.DefaultAnim != 213 {
		t.Fatal("original502 fields changed", row)
	}
	for _, mutate := range []func(*holdPositionSourceDocumentLab){
		func(d *holdPositionSourceDocumentLab) { d.Templates[3].Model = 10 },
		func(d *holdPositionSourceDocumentLab) { d.Templates[3].Mainhand = 0 },
		func(d *holdPositionSourceDocumentLab) { v := uint32(75); d.Templates[3].DefaultAnim = &v },
		func(d *holdPositionSourceDocumentLab) { d.Templates[3].RowSHA = d.Templates[0].RowSHA },
		func(d *holdPositionSourceDocumentLab) { d.Scope = "aa10-shared-hold-position-basic4-source-v1" },
		func(d *holdPositionSourceDocumentLab) { d.Templates = d.Templates[:3] },
	} {
		d, e := decodeHoldPositionDocumentLab(b)
		if e != nil {
			t.Fatal(e)
		}
		mutate(&d)
		bad, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = decodeSharedHoldBasic4SourceLab(bad); e == nil {
			t.Fatal("unqualified model/source cross-profile accepted")
		}
	}
}

func TestHoldPriestSourceHandlesAreSharedByExactDefinitionLab(t *testing.T) {
	c := &Content{}
	old := NavigationAsset{Path: "testdata/hold-position-basic4-source.v1.json", SHA256: SharedHoldBasic4SourceSHA256Lab}
	current := NavigationAsset{Path: "testdata/hold-position-basic4-priest-source.v1.json", SHA256: SharedHoldPriestSourceSHA256Lab}
	legacy, err := c.LoadSharedHoldPositionSourceLab(old)
	if err != nil {
		t.Fatal(err)
	}
	priest, err := c.LoadSharedHoldPositionSourceLab(current)
	if err != nil || priest == legacy || !priest.Contains(502) || legacy.Contains(502) {
		t.Fatal("definition versions aliased or widened legacy", err)
	}
	b, err := os.ReadFile(current.Path)
	if err != nil {
		t.Fatal(err)
	}
	alias := NavigationAsset{Path: filepath.Join(t.TempDir(), "same-priest.json"), SHA256: current.SHA256}
	if err = os.WriteFile(alias.Path, b, 0600); err != nil {
		t.Fatal(err)
	}
	again, err := c.LoadSharedHoldPositionSourceLab(alias)
	if err != nil || again != priest || len(c.holdBasic4BySHA) != 2 {
		t.Fatal("copied or mixed shared source", err)
	}
	bad := NavigationAsset{Path: filepath.Join(t.TempDir(), "bad-priest.json"), SHA256: current.SHA256}
	if err = os.WriteFile(bad.Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LoadSharedHoldPositionSourceLab(bad); err == nil {
		t.Fatal("source cache trusted unverified alias")
	}
}

func TestHoldCrossarmOriginalSourceAndUnchangedLegacyBoundaryLab(t *testing.T) {
	b, err := os.ReadFile("testdata/hold-position-basic4-crossarm-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	source, err := decodeSharedHoldBasic4SourceLab(b)
	if err != nil || !source.Contains(7669) || len(source.templates) != 4 {
		t.Fatal("original four-template source", err)
	}
	if row := source.templates[7669]; row.Model != 10 || row.Level != 7 || row.Mainhand != 24176 || *row.DefaultAnim != 50 {
		t.Fatal("original7669 fields changed", row)
	}
	for _, mutate := range []func(*holdPositionSourceDocumentLab){
		func(d *holdPositionSourceDocumentLab) { d.Templates[3].Model = 11 },
		func(d *holdPositionSourceDocumentLab) { d.Templates[3].Mainhand = 0 },
		func(d *holdPositionSourceDocumentLab) { v := uint32(97); d.Templates[3].DefaultAnim = &v },
		func(d *holdPositionSourceDocumentLab) { d.Templates[3].RowSHA = d.Templates[0].RowSHA },
		func(d *holdPositionSourceDocumentLab) { d.Scope = "aa10-shared-hold-position-basic4-source-v1" },
		func(d *holdPositionSourceDocumentLab) { d.Templates = d.Templates[:3] },
	} {
		d, e := decodeHoldPositionDocumentLab(b)
		if e != nil {
			t.Fatal(e)
		}
		mutate(&d)
		bad, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = decodeSharedHoldBasic4SourceLab(bad); e == nil {
			t.Fatal("unqualified model/source cross-profile accepted")
		}
	}
}
