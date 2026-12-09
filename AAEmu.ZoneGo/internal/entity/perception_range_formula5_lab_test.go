package entity

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

func TestOriginalNPCPerceptionRangeModRNEVectors(t *testing.T) {
	b, err := os.ReadFile("testdata/perception_range_formula5_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Schema string
		Cases  []struct {
			NPC, Target byte
			Base        uint32 `json:"base_bits"`
			Expected    uint32 `json:"expected_bits"`
		}
	}
	if err = json.Unmarshal(b, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Schema != "aa10-perception-formula5-rne-v1" || len(fixture.Cases) != 138 {
		t.Fatal("missing independent native RNE vectors")
	}
	for _, row := range fixture.Cases {
		got, err := OriginalNPCPerceptionRangeModLab(math.Float32frombits(row.Base), row.NPC, row.Target)
		if err != nil || math.Float32bits(got) != row.Expected {
			t.Fatalf("npc%d target%d base%08x: got%08x %v want%08x", row.NPC, row.Target, row.Base, math.Float32bits(got), err, row.Expected)
		}
	}
}

func TestOriginalNPCPerceptionRangeModRejectsNonfiniteAndPreservesSign(t *testing.T) {
	for _, value := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if _, err := OriginalNPCPerceptionRangeModLab(value, 10, 20); err == nil {
			t.Fatal("nonfinite range accepted")
		}
	}
	for _, row := range []struct{ input, expected uint32 }{{0x80000000, 0x80000000}, {0xc1c80000, 0xc1480000}, {0x00000001, 0}} {
		got, err := OriginalNPCPerceptionRangeModLab(math.Float32frombits(row.input), 0, 255)
		if err != nil || math.Float32bits(got) != row.expected {
			t.Fatal("native arithmetic silently clamped/changed", math.Float32bits(got), err)
		}
	}
}

func TestOriginalSourcePerceptionFormulaRequiresExplicitLevels(t *testing.T) {
	basePath, modelsPath := os.Getenv("ZONEGO_GUARD_CATALOG"), os.Getenv("ZONEGO_MOVEMENT_CATALOG")
	if basePath == "" || modelsPath == "" {
		t.Skip("explicit original source catalogs required")
	}
	base, err := catalog.Load(basePath, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := NewContent(base)
	if err != nil {
		t.Fatal(err)
	}
	source, err := catalog.Load(modelsPath, "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61")
	if err != nil {
		t.Fatal(err)
	}
	models, err := NewMotionModels(content, source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = models.ScenePerceptionLab(3497, 10, 0); err == nil {
		t.Fatal("formula5 silently admitted without current pair levels")
	}
	low, err := models.ScenePerceptionForLevelsLab(3497, 10, 0, ScenePerceptionLevelsLab{NPC: 8, Target: 55})
	if err != nil || low.BaseAttackStartRange != 6 || low.AttackStartRange != 3 || low.SightRange != 4 || low.FOVPrimary != 180 || low.SpeciesHostility {
		t.Fatalf("source3497 %+v %v", low, err)
	}
	high, err := models.ScenePerceptionForLevelsLab(3497, 10, 0, ScenePerceptionLevelsLab{NPC: 55, Target: 8})
	if err != nil || high.AttackStartRange != 6 || high.SightRange != 8 || high.BaseAttackStartRange != low.BaseAttackStartRange || high.FOVPrimary != low.FOVPrimary {
		t.Fatalf("wrong source level-dependent fields %+v %v", high, err)
	}
	legacy, err := models.ScenePerceptionLab(8172, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, levels := range []ScenePerceptionLevelsLab{{0, 255}, {255, 0}} {
		got, err := models.ScenePerceptionForLevelsLab(8172, 10, 0, levels)
		if err != nil || got != legacy {
			t.Fatalf("false branch changed %+v %+v %v", got, legacy, err)
		}
	}
	if _, err = models.ScenePerceptionForLevelsLab(3497, 999, 0, ScenePerceptionLevelsLab{8, 55}); err == nil {
		t.Fatal("wrong model admitted")
	}
}
