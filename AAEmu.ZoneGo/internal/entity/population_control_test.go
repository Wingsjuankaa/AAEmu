package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/control"
)

func controlBindings(t *testing.T, c *Content) *control.Bindings {
	t.Helper()
	path := "../control/testdata/control.zgpack"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	pack, err := catalog.Load(path, hex.EncodeToString(h[:]))
	if err != nil {
		t.Fatal(err)
	}
	b, err := control.New(pack, c.catalog)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestControlledColdStartWithholdsBoundPlacementsBeforeClockOrRequests(t *testing.T) {
	c := birthContent(t)
	s := populationScene(t, birthGroupPoint(100, 1)+birthGroupPoint(101, 2))
	b := controlBindings(t, c)
	p, err := NewControlledPopulationRuntime(c, s, b, 179)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Controlled() || !p.Scheduled() || !p.Fresh() || p.Summary().ControlWithheldPlacements != 2 {
		t.Fatal(p.Summary())
	}
	for _, id := range []uint32{100, 101} {
		policy, ok := p.ControlPolicy(id)
		if !ok || policy.Active || !policy.TowerDefense {
			t.Fatal(policy)
		}
	}
	if err := p.Start(0); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := p.ApplyHour(12, 0); err != nil {
		t.Fatal(err)
	}
	frames, _, err := p.Step(1000)
	if err != nil || len(frames) != 0 || p.Summary().QueuedWakeups != 0 || p.Registry().Summary().Requested != 0 {
		t.Fatal("cold binding bypassed", err, p.Summary())
	}
	// Classification is per runtime; the prior scheduled profile still follows
	// the descriptor and does not silently acquire the new source-control policy.
	prior, err := NewScheduledPopulationRuntime(c, s, 179)
	if err != nil {
		t.Fatal(err)
	}
	prior.Start(0)
	prior.ApplyHour(12, 0)
	f, _, err := prior.Step(1000)
	if err != nil || len(f) == 0 || prior.Controlled() {
		t.Fatal("old profile changed", err)
	}
	if _, ok := prior.ControlPolicy(100); ok {
		t.Fatal("old profile gained control bindings")
	}
	other := birthContent(t)
	if q, err := NewControlledPopulationRuntime(other, s, b, 179); err == nil || q != nil {
		t.Fatal("mixed catalog generation accepted")
	}
	if q, err := NewControlledPopulationRuntime(c, s, nil, 179); err == nil || q != nil {
		t.Fatal("missing shared bindings")
	}
}
