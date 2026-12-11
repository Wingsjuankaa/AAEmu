package entity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

func TestHoldDefinedFist3SourceRetainsOriginalsAndRejectsChangedEvidenceLab(t *testing.T) {
	b, err := os.ReadFile("testdata/hold-position-defined-fist3-source.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := decodeSharedHoldDefinedFist3SourceLab(b)
	if err != nil || len(s.templates) != 332 {
		t.Fatal("original shared332 source", err)
	}
	for id, action := range map[uint32]uint32{5329: 133, 7657: 157, 5338: 100, 3509: 98, 3524: 54, 5340: 106, 5339: 73, 7654: 82} {
		if a, known := s.DefaultPostureActionLab(id); !known || a != action || s.templates[id].TalkAnim == nil {
			t.Fatal("original posture lost", id)
		}
	}
	for _, id := range []uint32{0, 3597, 3484, 10584, 1598, 999999} {
		if s.Contains(id) {
			t.Fatal("unqualified source membership", id)
		}
	}
	for _, change := range []func(map[string]any){
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["talk_anim"] = "" },
		func(d map[string]any) { delete(d["templates"].([]any)[0].(map[string]any), "mainhand_item_id") },
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["posture_set_id"] = 0 },
		func(d map[string]any) { d["templates"].([]any)[0].(map[string]any)["aggressive"] = true },
		func(d map[string]any) { d["parameters"] = nil },
		func(d map[string]any) { d["scope"] = "aa10-shared-hold-position-basic4-source-v1" },
	} {
		var d map[string]any
		if err = json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		change(d)
		bad, _ := json.Marshal(d)
		if _, err = decodeSharedHoldDefinedFist3SourceLab(bad); err == nil {
			t.Fatal("changed original evidence admitted")
		}
	}
	if _, err = decodeSharedHoldBasic4SourceLab(b); err == nil {
		t.Fatal("fist became armed membership")
	}
	if _, err = decodeSharedHoldNoPostureSourceLab(b); err == nil {
		t.Fatal("defined posture became None")
	}
}

func TestHoldDefinedFist3AliasesVerifyBeforeSharingLab(t *testing.T) {
	c := &Content{}
	input := NavigationAsset{Path: "testdata/hold-position-defined-fist3-source.v1.json", SHA256: SharedHoldDefinedFist3SourceSHA256Lab}
	s, err := c.LoadSharedHoldPositionSourceLab(input)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(input.Path)
	alias := NavigationAsset{Path: filepath.Join(t.TempDir(), "alias.json"), SHA256: input.SHA256}
	if err = os.WriteFile(alias.Path, b, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := c.LoadSharedHoldPositionSourceLab(alias)
	if err != nil || got != s || len(c.holdDefinedFist3Assets) != 2 {
		t.Fatal("definition copied", err)
	}
	bad := NavigationAsset{Path: filepath.Join(t.TempDir(), "bad.json"), SHA256: input.SHA256}
	if err = os.WriteFile(bad.Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LoadSharedHoldPositionSourceLab(bad); err == nil || len(c.holdDefinedFist3Assets) != 2 {
		t.Fatal("bad alias trusted cached source")
	}
}

func TestHoldDefinedFist3OriginalCatalogMembershipLab(t *testing.T) {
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
	source, err := c.LoadSharedHoldPositionSourceLab(NavigationAsset{Path: "testdata/hold-position-defined-fist3-source.v1.json", SHA256: SharedHoldDefinedFist3SourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]uint32{{5329, 6058}, {7657, 8512}, {5338, 6067}, {3509, 3406}, {3524, 3421}, {5340, 6069}, {5339, 6068}, {7654, 8509}} {
		s := Spawn{TemplateID: pair[0], SpawnerType: pair[1], SpawnerID: 1, Scale: 1}
		if err = c.ValidateSharedHoldPositionSpawnLab(s, source); err != nil {
			t.Fatal("original source membership", s, err)
		}
		for _, change := range []func(*Spawn){func(p *Spawn) { p.TemplateID = 3597 }, func(p *Spawn) { p.GroupID = 1 }, func(p *Spawn) { p.Member = 1 }, func(p *Spawn) { p.Scale = 2 }, func(p *Spawn) { p.SpawnerType = 3394 }} {
			bad := s
			change(&bad)
			if c.ValidateSharedHoldPositionSpawnLab(bad, source) == nil {
				t.Fatal("altered source admitted", bad)
			}
		}
	}
}
