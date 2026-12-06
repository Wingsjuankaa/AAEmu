package spawn

import "testing"

func kinds(p SignalPlan) []string {
	r := make([]string, p.Count)
	for i := range r {
		r[i] = p.Actions[i].Kind
	}
	return r
}

func TestSignalPlanMatchesNativeBranchOrder(t *testing.T) {
	// Golden branch effects from OnEvent 0x349800 and SpawnAllOnce 0x349730,
	// not from the historical C# names of the events.
	expected := [][]string{
		nil,
		{"activate", "clear_queue", "queue_missing"},
		{"deactivate", "clear_queue"},
		{"activate", "clear_queue", "spawn_persistent_one", "disable_on_persistent_success"},
		{"deactivate", "clear_queue", "disable_events"},
		{"activate", "remove_spawned", "clear_queue", "spawn_all_once", "deactivate"},
		{"deactivate", "remove_spawned", "clear_queue"},
		{"activate", "clear_queue", "spawn_all_once"},
		{"activate", "clear_queue", "spawn_all_once", "deactivate"},
		{"respawn_lost_group_members"},
	}
	for code := byte(1); code <= 9; code++ {
		p := PlanSignal(SignalPolicy{Enabled: true}, code, 0)
		want := expected[code]
		if p.Disposition != "accepted" || p.Count != len(want) {
			t.Fatal(code, p)
		}
		for i, kind := range want {
			if p.Actions[i].Kind != kind {
				t.Fatal(code, kinds(p), want)
			}
		}
	}
	if PlanSignal(SignalPolicy{Enabled: true}, 1, 0).Actions[2].RetryMS != 100 {
		t.Fatal("event activation lost its 100 ms retry")
	}
}

func TestSignalReasonGatesAndRetirementModesAreSeparate(t *testing.T) {
	for code := byte(0); ; code++ {
		if p := PlanSignal(SignalPolicy{}, code, 0); p.Count != 0 || p.Disposition != "ignored_disabled" {
			t.Fatal("disabled handler processed an event", code, p)
		}
		if code == 255 {
			break
		}
	}
	for _, tc := range []struct {
		policy SignalPolicy
		reason byte
		want   string
	}{
		{SignalPolicy{true, true, false}, 0, "ignored_tower_reason"},
		{SignalPolicy{true, true, false}, 1, "accepted"},
		{SignalPolicy{true, false, true}, 0, "ignored_schedule_reason"},
		{SignalPolicy{true, false, true}, 2, "accepted"},
		{SignalPolicy{true, true, true}, 1, "ignored_schedule_reason"},
		{SignalPolicy{true, true, true}, 2, "ignored_tower_reason"},
	} {
		if p := PlanSignal(tc.policy, 1, tc.reason); p.Disposition != tc.want {
			t.Fatal(tc, p)
		}
	}
	if p := PlanSignal(SignalPolicy{Enabled: true}, 5, 4); p.Count != 4 || p.Actions[1].Kind != "clear_queue" {
		t.Fatal("reason 4 should skip immediate removal", p)
	}
	if p := PlanSignal(SignalPolicy{Enabled: true}, 6, 2); !p.Actions[1].RespectState2 {
		t.Fatal("schedule despawn lost native state-2 exception", p)
	}
	if p := PlanSignal(SignalPolicy{Enabled: true}, 5, 2); p.Actions[1].RespectState2 {
		t.Fatal("respawn-all incorrectly inherited the state-2 exception", p)
	}
	for _, code := range []byte{0, 10, 127, 128, 255} {
		if p := PlanSignal(SignalPolicy{Enabled: true}, code, 0); p.Count != 0 || p.Disposition != "unknown_event" {
			t.Fatal("unknown event changed control state", p)
		}
	}
}

func TestSignalPlanningUsesNoHeapOrGrowingState(t *testing.T) {
	var plan SignalPlan
	if n := testing.AllocsPerRun(1000, func() { plan = PlanSignal(SignalPolicy{Enabled: true}, 5, 0) }); n != 0 || plan.Count != 5 {
		t.Fatal(n, plan)
	}
}

func FuzzSignalPlan(f *testing.F) {
	f.Add(byte(5), byte(4), byte(1))
	f.Add(byte(6), byte(2), byte(5))
	f.Fuzz(func(t *testing.T, code, reason, flags byte) {
		policy := SignalPolicy{flags&1 != 0, flags&2 != 0, flags&4 != 0}
		p := PlanSignal(policy, code, reason)
		if p.Count < 0 || p.Count > len(p.Actions) || (p.Disposition != "accepted" && p.Count != 0) {
			t.Fatal(p)
		}
		if p.Count > 0 && (!policy.Enabled || policy.TowerDefense && reason != 1 || policy.GameSchedule && reason != 2 || code < 1 || code > 9) {
			t.Fatal("native gate was bypassed", policy, code, reason, p)
		}
		for i, a := range p.Actions {
			if i >= p.Count && a != (SignalAction{}) {
				t.Fatal("unused instructions retained state", p)
			}
		}
	})
}
