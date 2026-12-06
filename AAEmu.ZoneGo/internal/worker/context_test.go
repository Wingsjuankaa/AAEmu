package worker

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
)

func TestSpawnContextRequiresExactBoundedTransportProfile(t *testing.T) {
	path := "../entity/testdata/content.zgpack"
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	pack, err := catalog.Load(path, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(pack)
	if err != nil {
		t.Fatal(err)
	}
	o := options()
	o.WorldBootstrap = true
	o.Profile = "world-npc-context-lab-v1"
	o.EntityContent = content
	o.LabRetireAfter = time.Second
	o.AmbientSpawns = []entity.Spawn{{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 0xf0e1d2c3, Scale: 1.25}}
	o.LabSpawnContext = &entity.SpawnContext{Creator: entity.Creator{Type: 1, NPCID: 14}, Reason: entity.SpawnReason{Type: 2, Scalar32: 3}, LifeTime: 10}
	if err := o.validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Options){
		func(v *Options) { v.Profile = "world-npc-lab-v1" }, func(v *Options) { v.LabSpawnContext = nil },
		func(v *Options) { v.LabRetireAfter = 0 }, func(v *Options) { v.WorldBootstrap = false }, func(v *Options) { v.EntityContent = nil },
		func(v *Options) { v.AmbientSpawns = nil }, func(v *Options) { v.LabMotion = &entity.LabMotion{} },
		func(v *Options) { v.Population = &entity.PopulationSummary{} }, func(v *Options) { v.LabRearm = &entity.LabRearm{} },
		func(v *Options) { v.LabUnitRetirement = &entity.LabUnitRetirement{} },
		func(v *Options) { v.LabSpawnContext = &entity.SpawnContext{Creator: entity.Creator{Type: 7}} },
	} {
		bad := o
		mutate(&bad)
		if bad.validate() == nil {
			t.Fatal("invalid context profile accepted", bad)
		}
	}
}
