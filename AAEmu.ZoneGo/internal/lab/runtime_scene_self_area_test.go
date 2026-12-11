package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeSelfAreaDestinationGatePreservesWaitAndSourceLifeLab(t *testing.T) {
	const raw = "spawner\n spawnerId 19\n spawnAreaType area\n spawnerType 100\n roamingArea 19\n points\n  point\n   pos ( x 0, y 0, z 1 )\n   zRot 0\n  point\n   pos ( x 4, y 0, z 1 )\n   zRot 0\n  point\n   pos ( x 0, y 4, z 1 )\n   zRot 0\n triInfos\n  triInfo\n   v1 ( x 0, y 0, z 1 )\n   v2 ( x 4, y 0, z 1 )\n   v3 ( x 0, y 4, z 1 )\n   areaRate 1\n"
	p := filepath.Join(t.TempDir(), "source.g")
	if e := os.WriteFile(p, []byte(raw), 0600); e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256([]byte(raw))
	scene, e := placement.Load(p, hex.EncodeToString(h[:]))
	if e != nil {
		t.Fatal(e)
	}
	b, e := placement.NewSelfRoamingBoundaryLab(scene, 19)
	if e != nil {
		t.Fatal(e)
	}
	area, e := entity.NewSelfRoamingWorldAreaLab(b, [2]float32{14336, 13312})
	if e != nil {
		t.Fatal(e)
	}
	state := &runtimeSceneRun{env: &runtimeSceneEnvironment{roamingAreas: map[uint32]*entity.SelfRoamingWorldAreaLab{19: area}}, spawn: entity.Spawn{SpawnerID: 19}, phase: "roaming_move", roaming: &runtimeSceneRoamingRun{reference: [3]float32{14339, 13315, 1}, cycle: 7}}
	before := state.npc
	pipe := state.roaming.pipe
	if e := state.admitRoamingAreaDestination(); e != nil || state.phase != "roaming_wait_end" || !state.roaming.stopped || state.route != nil || state.roaming.areaDecision != 1 || state.roaming.areaName != "19" || state.npc != before || state.roaming.cycle != 7 {
		t.Fatal("outside destination created a route/identity", e)
	}
	if fmt.Sprintf("%+v", state.roaming.pipe) != fmt.Sprintf("%+v", pipe) {
		t.Fatal("source movement wait was replaced")
	}
	state.phase = "roaming_move"
	state.roaming.reference = [3]float32{14337, 13313, 1}
	if e := state.admitRoamingAreaDestination(); e != nil || state.phase != "roaming_move" || state.roaming.areaDecision != 2 {
		t.Fatal("known inside destination rejected", e)
	}
	state.spawn.SpawnerID = 20
	state.env.roamingAreas[20] = area
	if e := state.admitRoamingAreaDestination(); e == nil {
		t.Fatal("another spawner's boundary admitted")
	}
	state.env.roamingAreas = nil
	state.env.config = &RuntimeSceneConfig{Roaming: &RuntimeSceneRoamingConfig{SelfArea: &RuntimeSelfRoamingAreaConfig{}}}
	if e := state.admitRoamingAreaDestination(); e == nil {
		t.Fatal("configured missing area became unconstrained")
	}
}
