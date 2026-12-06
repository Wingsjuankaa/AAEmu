package control

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

func fixture(t *testing.T, name string) *catalog.Catalog {
	t.Helper()
	p := "testdata/" + name + ".zgpack"
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	c, err := catalog.Load(p, hex.EncodeToString(h[:]))
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func scene(t *testing.T, templates ...uint32) *placement.Scene {
	t.Helper()
	var text strings.Builder
	for i, tpl := range templates {
		fmt.Fprintf(&text, "spawner\n    spawnerId %d\n    spawnAreaType point\n    spawnerType %d\n    points\n        point\n            pos ( x 1, y 2, z 3 )\n            zRot 0\n", 10+i, tpl)
	}
	p := filepath.Join(t.TempDir(), "scene.g")
	raw := []byte(text.String())
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	s, err := placement.Load(p, hex.EncodeToString(h[:]))
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func bindings(t *testing.T) *Bindings {
	t.Helper()
	b, err := New(fixture(t, "control"), fixture(t, "ambient"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNativeSeedProgramAndScheduleRulesAreScopedPerScene(t *testing.T) {
	b := bindings(t)
	a, err := b.Classify(scene(t, 1, 1, 2, 3, 4, 5, 6))
	if err != nil {
		t.Fatal(err)
	}
	if a.Summary() != (Summary{Placements: 7, SourceInactive: 1, TowerPlacements: 4, SchedulePlacements: 2, OverlapPlacements: 1, ActivePlacements: 1, SelectedTowerDefinitions: 1, FlagBytes: 7}) {
		t.Fatal(a.Summary())
	}
	for row := 0; row < 7; row++ {
		p, ok := a.At(row)
		if !ok || !p.Enabled || p.SpawnerID != uint32(10+row) {
			t.Fatal(p)
		}
		wantTower := row == 0 || row == 1 || row == 2 || row == 4
		wantSchedule := row == 2 || row == 6
		if p.TowerDefense != wantTower || p.GameSchedule != wantSchedule || p.Active != (row == 5) || p.SourceActive == (row == 3) {
			t.Fatal(row, p)
		}
	}
	// A raw orphan schedule link to template 3 must not mark it scheduled.
	p, _ := a.Find(13)
	if p.GameSchedule || p.Active || !p.Enabled {
		t.Fatal(p)
	}
	// Native rejects every reason when both gates are set, rather than
	// inventing a priority between tower and calendar.
	p, _ = a.Find(12)
	for reason := 0; reason < 256; reason++ {
		if spawn.PlanSignal(p.SignalPolicy(), 1, byte(reason)).Count != 0 {
			t.Fatal("overlapping gates bypassed")
		}
	}
	other, err := b.Classify(scene(t, 7, 3, 5, 6))
	if err != nil {
		t.Fatal(err)
	}
	if other.Summary() != (Summary{Placements: 4, SourceInactive: 1, TowerPlacements: 2, SchedulePlacements: 1, ActivePlacements: 1, SelectedTowerDefinitions: 1, FlagBytes: 4}) {
		t.Fatal(other.Summary())
	}
	q, _ := other.Find(11)
	if !q.TowerDefense || q.GameSchedule {
		t.Fatal("seed-local tower target missing", q)
	}
	if a.bindings != other.bindings || a.bindings != b || a.Summary().FlagBytes != 7 {
		t.Fatal("shared bindings copied or mutated")
	}
	p, _ = a.Find(13)
	if p.TowerDefense {
		t.Fatal("another Zone's seed changed this Zone's target")
	}
	if _, ok := a.At(-1); ok {
		t.Fatal("negative row")
	}
	if _, ok := a.At(7); ok {
		t.Fatal("past end")
	}
	if _, ok := a.Find(999); ok {
		t.Fatal("unknown placement")
	}
}

func TestCoverageAccountsForNativeIgnoredAssociationsAndUsesBoundedIndexes(t *testing.T) {
	b := bindings(t)
	s := b.Coverage()
	if s.Schedules != 2 || s.ScheduleLinks != 4 || s.Towers != 4 || s.Programs != 4 || s.Targets != 8 || s.IgnoredScheduleParents != 1 || s.IgnoredProgramParents != 1 || s.IgnoredTargetParents != 1 || s.NpcTargets != 5 || s.DoodadTargets != 1 || s.UnknownTargets != 1 || s.IndexLogicalBytes != 104 {
		t.Fatal(s)
	}
	p, err := b.Classify(scene(t, 2, 3, 4, 5, 6))
	if err != nil {
		t.Fatal(err)
	}
	if p.Summary().TowerPlacements != 0 {
		t.Fatal("targets marked without a local seed")
	}
	p, _ = b.Classify(scene(t, 1))
	copy, _ := p.At(0)
	copy.TowerDefense = false
	copy.Active = true
	original, _ := p.At(0)
	if !original.TowerDefense || original.Active {
		t.Fatal("caller mutated plan")
	}
	if n := testing.AllocsPerRun(1000, func() { p.Find(10) }); n != 0 {
		t.Fatal("lookup allocates", n)
	}
}

func TestUnsupportedBindingsAndPlacementsAreRejectedWithoutPartialPlan(t *testing.T) {
	amb := fixture(t, "ambient")
	c := fixture(t, "control")
	for _, pair := range [][2]*catalog.Catalog{{nil, amb}, {c, nil}, {amb, amb}, {fixture(t, "unresolved-npc"), amb}} {
		if b, err := New(pair[0], pair[1]); err == nil || b != nil {
			t.Fatal("invalid graph accepted")
		}
	}
	b := bindings(t)
	p, err := b.Classify(scene(t, 1, 999, 0, 8))
	if err != nil {
		t.Fatal(err)
	}
	if p.Summary().MissingDescriptors != 2 || p.Summary().EmptyMemberPlacements != 1 {
		t.Fatal(p.Summary())
	}
	for _, key := range []uint32{11, 12, 13} {
		q, ok := p.Find(key)
		if !ok || q.Initializable || q.Enabled || q.Active || q.SignalPolicy().Enabled {
			t.Fatal("failed native initialization became active", q)
		}
	}
	if p, err := b.Classify(nil); err == nil || p != nil {
		t.Fatal("nil scene")
	}
}
