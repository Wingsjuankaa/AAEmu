package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestReactiveSceneRequiresAuthenticSingleDamageAndObservedLifeLab(t *testing.T) {
	cases := []struct {
		name                  string
		damage, heal, direct  int32
		multiple, dead, valid bool
	}{
		{"damage", 5, 0, 0, false, false, true},
		{"zero", 0, 0, 0, false, false, false},
		{"negative", -1, 0, 0, false, false, false},
		{"Direct is not provocation", 0, 0, 1, false, false, false},
		{"mixed Direct", 5, 0, 1, false, false, false},
		{"mixed Heal", 5, 1, 0, false, false, false},
		{"multiple rows not ranked", 5, 0, 0, true, false, false},
		{"terminal NPC", 0, 0, 0, false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, n, p := observationCoordinator(t)
			npc, _ := c.actors.Lookup(n.ID)
			if _, _, ok := c.SingleDamageScenePlayerLab(npc.Ref); ok {
				t.Fatal("unknown facts granted target")
			}
			f := factsSnapshot(n, p)
			f.Rows = []wire.WorldThreatRow{{Source: factsLife(p), Damage: tc.damage, Heal: tc.heal, Direct: tc.direct}}
			if tc.multiple {
				f.Rows = append(f.Rows, wire.WorldThreatRow{Source: factsLife(n), Damage: 1})
				if f.Rows[0].Source.ID > f.Rows[1].Source.ID {
					f.Rows[0], f.Rows[1] = f.Rows[1], f.Rows[0]
				}
			}
			if tc.dead {
				f.OwnerDead = true
				f.Rows = nil
			}
			if _, _, e := c.ApplyWorldSnapshot(f); e != nil {
				t.Fatal(e)
			}
			if _, _, ok := c.SingleDamageScenePlayerLab(npc.Ref); ok {
				t.Fatal("unobserved Player granted target")
			}
			state := observationInput(p)
			state.State.Flags = wire.ActorObservationVisible
			if _, _, e := c.ApplyActorObservation(state); e != nil {
				t.Fatal(e)
			}
			player, _ := c.actors.Lookup(p.ID)
			ref, obs, ok := c.SingleDamageScenePlayerLab(npc.Ref)
			if ok != tc.valid || ok && (ref != player.Ref || obs.State != state.State) {
				t.Fatal("source qualification", ref, ok, tc.valid)
			}
			if tc.valid {
				// H4 alone cannot preserve a candidate after current visibility/death
				// changes, nor can a replacement life inherit the retired Damage.
				state.Sequence++
				state.PreviousStateRevision = state.WorldStateRevision
				state.WorldStateRevision++
				state.State.Flags |= wire.ActorObservationNoFight
				if _, _, e := c.ApplyActorObservation(state); e != nil {
					t.Fatal(e)
				}
				if _, _, ok := c.SingleDamageScenePlayerLab(npc.Ref); ok {
					t.Fatal("NoFight Player granted target")
				}
			}
		})
	}
}

func TestReactiveSceneRetirementCannotRetargetReusedObjIDLab(t *testing.T) {
	c, n, p := observationCoordinator(t)
	npc, _ := c.actors.Lookup(n.ID)
	f := factsSnapshot(n, p)
	f.Rows = []wire.WorldThreatRow{{Source: factsLife(p), Damage: 7}}
	if _, _, e := c.ApplyWorldSnapshot(f); e != nil {
		t.Fatal(e)
	}
	state := observationInput(p)
	state.State.Flags = wire.ActorObservationVisible
	if _, _, e := c.ApplyActorObservation(state); e != nil {
		t.Fatal(e)
	}
	original, _, ok := c.SingleDamageScenePlayerLab(npc.Ref)
	if !ok {
		t.Fatal("initial Damage source absent")
	}
	if _, _, e := c.ApplyContext(goRetire(p)); e != nil {
		t.Fatal(e)
	}
	p.Token = 3
	if _, _, e := c.ApplyContext(p); e != nil {
		t.Fatal(e)
	}
	if _, e := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: goPlayerFixture(t)}); e != nil {
		t.Fatal(e)
	}
	state = observationInput(p)
	state.Sequence = 2
	state.State.Flags = wire.ActorObservationVisible
	if _, _, e := c.ApplyActorObservation(state); e != nil {
		t.Fatal(e)
	}
	fresh, _ := c.actors.Lookup(p.ID)
	if fresh.Ref == original {
		t.Fatal("life reused")
	}
	if _, _, ok := c.SingleDamageScenePlayerLab(npc.Ref); ok {
		t.Fatal("pruned Damage retargeted fresh ObjID")
	}
	f = factsSnapshot(n, p)
	f.Sequence = 2
	f.WorldRevision = 20
	f.PreviousRevision = 19
	f.Baseline = false
	f.Rows = []wire.WorldThreatRow{{Source: factsLife(p), Damage: 9}}
	if _, _, e := c.ApplyWorldSnapshot(f); e != nil {
		t.Fatal(e)
	}
	ref, _, ok := c.SingleDamageScenePlayerLab(npc.Ref)
	if !ok || ref != fresh.Ref {
		t.Fatal("fresh canonical Damage failed")
	}
	c.Close()
	if _, _, ok := c.SingleDamageScenePlayerLab(npc.Ref); ok {
		t.Fatal("closed target")
	}
}
