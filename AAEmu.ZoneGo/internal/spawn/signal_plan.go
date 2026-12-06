package spawn

// SignalPolicy contains runtime flags, not npc_spawners.activation_state.
// Native OnEvent (dedicate r575 RVA 0x349800) gates on the REASON union's
// discriminator. The separate serialized trailing "type" is not this gate.
type SignalPolicy struct {
	Enabled, TowerDefense, GameSchedule bool
}

type SignalAction struct {
	Kind          string
	RetryMS       int64 `json:",omitempty"`
	RespectState2 bool  `json:",omitempty"`
}

// SignalPlan is an ordered, bounded instruction list for the future live
// executor. It creates/removes no actors and mutates no controller by itself.
// In particular, planning event 9 is not accepting partial group recovery.
type SignalPlan struct {
	Disposition string
	Count       int
	Actions     [5]SignalAction
}

// PlanSignal preserves all nine branches of OnEvent. code/reason are unsigned
// bytes in the native reader, despite the C# producer's sbyte enums. The action
// order matters: removal may release ownership before SpawnAllOnce clears work.
func PlanSignal(policy SignalPolicy, code, reason byte) SignalPlan {
	p := SignalPlan{Disposition: "accepted"}
	if !policy.Enabled {
		p.Disposition = "ignored_disabled"
		return p
	}
	if policy.TowerDefense && reason != 1 {
		p.Disposition = "ignored_tower_reason"
		return p
	}
	if policy.GameSchedule && reason != 2 {
		p.Disposition = "ignored_schedule_reason"
		return p
	}
	add := func(kind string) {
		p.Actions[p.Count] = SignalAction{Kind: kind}
		p.Count++
	}
	switch code {
	case 1:
		add("activate")
		add("clear_queue")
		add("queue_missing")
		p.Actions[2].RetryMS = 100
	case 2:
		add("deactivate")
		add("clear_queue")
	case 3:
		add("activate")
		add("clear_queue")
		// Native Spawn(force=1, eventContext=null). Only a successful
		// announcement disables active/events; failure leaves active set.
		add("spawn_persistent_one")
		add("disable_on_persistent_success")
	case 4:
		add("deactivate")
		add("clear_queue")
		add("disable_events") // No immediate NPC removal in this branch.
	case 5:
		add("activate")
		if reason != 4 {
			add("remove_spawned")
		}
		add("clear_queue")
		add("spawn_all_once")
		add("deactivate")
	case 6:
		add("deactivate")
		add("remove_spawned")
		p.Actions[1].RespectState2 = reason == 2
		add("clear_queue")
	case 7, 8:
		add("activate")
		add("clear_queue")
		add("spawn_all_once")
		if code == 8 {
			add("deactivate")
		}
	case 9:
		add("respawn_lost_group_members")
	default:
		p.Disposition = "unknown_event"
	}
	return p
}
