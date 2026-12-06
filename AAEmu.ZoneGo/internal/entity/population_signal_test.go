package entity

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func queueSignal(id uint32, code, reason byte) wire.Frame {
	var payload int
	switch reason {
	case 1:
		payload = 6
	case 2, 4, 9:
		payload = 4
	}
	b := make([]byte, 33+payload)
	binary.LittleEndian.PutUint32(b, id)
	b[4], b[5] = code, reason
	// Character creator, zero IDs, no suffix capabilities. Nonzero contexts are
	// separately tested below: queue activation must not copy them to spawns.
	return wire.Frame{Opcode: WZNpcSpawnerEvent, Body: b}
}

func signalPopulation(t *testing.T) *PopulationRuntime {
	t.Helper()
	c := birthContent(t)
	s := populationScene(t, birthGroupPoint(30, 3))
	p, err := NewControlledPopulationRuntime(c, s, controlBindings(t, c), 179)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Start(0); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = p.ApplyHour(12, 0); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSignalDeactivateRetainsPendingGenerationsAndActivationDoesNotCopyContext(t *testing.T) {
	p := signalPopulation(t)
	f, n, err := p.Step(0)
	if err != nil || len(f) != 3 || len(n) != 1 {
		t.Fatal(err, n)
	}
	first := n[0]
	before := p.registry.Summary()
	_, _, signal, err := p.ApplySpawnerSignal(queueSignal(30, 2, 0), 1)
	if err != nil || signal.After.Active || signal.After.Queued != 0 || signal.After.Reserved != 1 || p.registry.Summary() != before {
		t.Fatal("deactivation retired pending population", err, signal)
	}
	if frames, _, err := p.Step(5000); err != nil || len(frames) != 0 {
		t.Fatal("inactive work ran", err)
	}
	activate := queueSignal(30, 1, 0)
	binary.LittleEndian.PutUint64(activate.Body[7:], 0xfedcba9876543210)
	binary.LittleEndian.PutUint32(activate.Body[23:], 9)
	activate.Body[27], activate.Body[28] = 1, 1
	binary.LittleEndian.PutUint32(activate.Body[29:], 0x3f800000)
	_, _, signal, err = p.ApplySpawnerSignal(activate, 5001)
	if err != nil || !signal.After.Active || signal.After.Reserved != 1 || signal.After.Queued != 1 {
		t.Fatal(err, signal)
	}
	second, notices, err := p.Step(5001)
	if err != nil || len(second) != 3 || notices[0].Attempt.RetryMS != 100 {
		t.Fatal(err, notices)
	}
	for _, request := range second {
		if len(request.Body) != 78 || !reflect.DeepEqual(request.Body[45:], make([]byte, 33)) {
			t.Fatal("queued spawn acquired event context", request)
		}
	}
	if ref, err := p.OwnedRef(30, first.Ref.Key); err != nil || ref != first.Ref {
		t.Fatal("pending generation changed", ref, err)
	}
	checkPopulation(t, p)
}

func TestSignalFourDisablesHandlerWithoutRetiringLiveActorsOrOtherZone(t *testing.T) {
	p := signalPopulation(t)
	_, notices, err := p.Step(0)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range notices[0].Spawns {
		_, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, uint32(400+i))})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = p.Observe(kind, 0); err != nil {
			t.Fatal(err)
		}
	}
	before := p.registry.Summary()
	frames, _, n, err := p.ApplySpawnerSignal(queueSignal(30, 4, 0), 1)
	if err != nil || len(frames) != 0 || n.PolicyAfter.Enabled || n.After.Active || p.registry.Summary() != before || before.Live != 3 {
		t.Fatal("event 4 removed actors", n, err)
	}
	_, _, ignored, err := p.ApplySpawnerSignal(queueSignal(30, 1, 0), 2)
	if err != nil || ignored.Plan.Disposition != "ignored_disabled" || ignored.After != n.After {
		t.Fatal("closed handler accepted activation", ignored, err)
	}
	other := signalPopulation(t)
	policy, _ := other.ControlPolicy(30)
	if !policy.Enabled || !policy.Active {
		t.Fatal("runtime flags leaked between Zones", policy)
	}
	checkPopulation(t, p)
}

func TestSignalRetirementKeepsPendingSlotsUntilLateRepliesAndClearsQueueAfterLiveRemoval(t *testing.T) {
	p := signalPopulation(t)
	_, notices, err := p.Step(0)
	if err != nil {
		t.Fatal(err)
	}
	group := notices[0]
	_, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, group.Spawns[0], 500)})
	if err != nil {
		t.Fatal(err)
	}
	p.Observe(kind, 0)
	frames, closed, n, err := p.ApplySpawnerSignal(queueSignal(30, 6, 0), 1)
	if err != nil || len(frames) != 1 || len(closed) != 0 || n.After.Active || n.After.Queued != 0 || n.After.Reserved != 1 {
		t.Fatal(err, n)
	}
	for i := 1; i < len(group.Spawns); i++ {
		remove, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, group.Spawns[i], uint32(500+i))})
		if err != nil || len(remove) != 1 || kind != "npc_late_snapshot_retired" {
			t.Fatal("canceled pending identity escaped", kind, err)
		}
		if _, err = p.Observe(kind, 2); err != nil {
			t.Fatal(err)
		}
		checkPopulation(t, p)
	}
	if p.Summary().ReservedUnits != 0 || p.registry.FreeSlotCount() != p.registry.Capacity() {
		t.Fatal(p.Summary())
	}
	if f, _, err := p.Step(1000000); err != nil || len(f) != 0 {
		t.Fatal("retired population respawned while inactive", err)
	}
	// No owned units remain: reason-2 has no actor on which to apply the still
	// unsupported protected-state exception.
	if _, _, _, err = p.ApplySpawnerSignal(queueSignal(30, 6, 2), 1000000); err != nil {
		t.Fatal(err)
	}
}

func TestSignalUnsupportedActionsAndMalformedFramesDoNotPartiallyMutate(t *testing.T) {
	p := signalPopulation(t)
	p.Step(0)
	before, state, summary, now := p.registry.Summary(), p.placements[0].controller.State(), p.Summary(), p.now
	for _, code := range []byte{3, 5, 6, 7, 8, 9} {
		reason := byte(0)
		if code == 6 {
			reason = 2
		}
		f, n, evidence, err := p.ApplySpawnerSignal(queueSignal(30, code, reason), 100)
		if !errors.Is(err, ErrSignalCapability) || len(f) != 0 || len(n) != 0 || evidence != (SpawnerSignalNotice{}) {
			t.Fatal("unsupported action appeared accepted", code, evidence, err)
		}
	}
	valid := queueSignal(30, 4, 0)
	for size := 0; size < len(valid.Body); size++ {
		broken := wire.Frame{Opcode: valid.Opcode, Body: valid.Body[:size]}
		if _, _, _, err := p.ApplySpawnerSignal(broken, 100); err == nil {
			t.Fatal("truncated mutator accepted", size)
		}
	}
	if p.registry.Summary() != before || p.placements[0].controller.State() != state || p.Summary() != summary || p.now != now {
		t.Fatal("rejected signal mutated live state")
	}
	checkPopulation(t, p)
}

func TestSignalReasonGatesStaySeparateFromTrailingType(t *testing.T) {
	for _, template := range []uint32{1, 2} {
		c := birthContent(t)
		s := populationScene(t, birthGroupPoint(int(template), int(template)))
		p, err := NewControlledPopulationRuntime(c, s, controlBindings(t, c), 179)
		if err != nil {
			t.Fatal(err)
		}
		p.Start(0)
		f := queueSignal(template, 1, 0)
		binary.LittleEndian.PutUint32(f.Body[23:], template)
		_, _, n, err := p.ApplySpawnerSignal(f, 0)
		if err != nil || n.Plan.Disposition == "accepted" || p.placements[0].controller.State().Active {
			t.Fatal("trailing type bypassed reason gate", template, err, n)
		}
		_, _, n, err = p.ApplySpawnerSignal(queueSignal(template, 1, byte(template)), 0)
		if err != nil || n.Plan.Disposition != "accepted" || !n.After.Active {
			t.Fatal("matching gate did not activate", template, err, n)
		}
	}
}

func TestSignalUnknownCodesAndOverlappingGatesAreIgnoredWithoutMutation(t *testing.T) {
	p := signalPopulation(t)
	before, now := p.Summary(), p.now
	for code := 0; code < 256; code++ {
		if code >= 1 && code <= 9 {
			continue
		}
		_, _, n, err := p.ApplySpawnerSignal(queueSignal(30, byte(code), 0), 100)
		if err != nil || n.Plan.Disposition != "unknown_event" || n.Before != n.After || p.Summary() != before || p.now != now {
			t.Fatal("unknown event mutated state", code, n, err)
		}
	}
	if _, _, n, err := p.ApplySpawnerSignal(queueSignal(999999, 4, 0), 100); err != nil || n.Plan.Disposition != "ignored_missing_placement" || p.now != now {
		t.Fatal("absent placement changed state", n, err)
	}
	c := birthContent(t)
	s := populationScene(t, birthGroupPoint(1, 1)+birthGroupPoint(2, 2))
	both, err := NewControlledPopulationRuntime(c, s, controlBindings(t, c), 179)
	if err != nil {
		t.Fatal(err)
	}
	both.Start(0)
	for reason := 0; reason < 256; reason++ {
		if reason == 3 || reason == 6 {
			continue
		} // CastAction layouts covered by decoder fuzzing.
		_, _, n, err := both.ApplySpawnerSignal(queueSignal(2, 1, byte(reason)), 0)
		if err != nil || n.Plan.Disposition == "accepted" || n.After.Active {
			t.Fatal("overlapping gates gained a priority", reason, n, err)
		}
	}
}

func FuzzPopulationSignalOwnership(f *testing.F) {
	f.Add([]byte{1, 2, 6, 1, 0, 4, 1, 2})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64 {
			return
		}
		p := signalPopulation(t)
		for i, value := range data {
			now := int64(i * 1000)
			code := []byte{1, 2, 4, 6, 3, 255}[value%6]
			p.ApplySpawnerSignal(queueSignal(30, code, 0), now)
			_, _, err := p.Step(now)
			if err != nil {
				t.Fatal(err)
			}
			if value&1 != 0 {
				for slot, owner := range p.owners {
					state, _ := p.registry.SlotState(slot)
					if !state.Pending {
						continue
					}
					u := p.placements[owner.placement].units[owner.key]
					var request Spawn
					for j, at := range u.slots {
						if at == slot {
							request = u.spawns[j]
						}
					}
					body, _ := request.AmbientFrame()
					_, kind, err := p.registry.Apply(wire.Frame{Opcode: 3, Body: body.Body})
					if err != nil {
						t.Fatal(err)
					}
					if _, err = p.Observe(kind, now); err != nil {
						t.Fatal(err)
					}
				}
			}
			checkPopulation(t, p)
		}
	})
}
