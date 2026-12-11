package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Controlled transport fixtures test the controller's consumer of the existing
// pair protocol. They do not represent an actual aggressive World encounter.
func TestAggressiveLevelsWaitForExactCurrentPairAndDrainStaleReadLab(t *testing.T) {
	f := newPopulationFixtureProfile(t, false, wire.GoActorProfileWorldSceneV6, wire.GoActorWorldSceneFeaturesV6)
	f.request(t, 0)
	npc := f.commit(t, 1, 0)
	data, err := os.ReadFile("../wire/testdata/player-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Fixtures []struct {
			Hex string `json:"body_hex"`
		}
	}
	if err := json.Unmarshal(data, &input); err != nil || len(input.Fixtures) == 0 {
		t.Fatal(err)
	}
	body, err := hex.DecodeString(input.Fixtures[0].Hex)
	if err != nil {
		t.Fatal(err)
	}
	p, err := wire.DecodeUnitStatePlayer(body)
	if err != nil {
		t.Fatal(err)
	}
	ctx := wire.GoActorContext{Epoch: f.ticket.ActorEpoch, Token: 2, Revision: 1, ID: p.ID, Kind: wire.GoActorCharacter, Operation: wire.GoActorBegin, SnapshotSHA256: sha256.Sum256(body)}
	encoded, err := wire.EncodeGoActorContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range []wire.Frame{{Opcode: wire.GoActorContextOpcode, Body: encoded[:]}, {Opcode: 7, Body: body}} {
		if _, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, frame, 0); err != nil {
			t.Fatal(err)
		}
	}
	player, ok := f.owner.Lookup(p.ID)
	if !ok {
		t.Fatal("Player missing")
	}
	observe := func(a entity.GoActorView, seq, rev, previous uint64) {
		q := wire.ActorObservation{Epoch: f.ticket.ActorEpoch, ZoneID: f.ticket.ZoneID, InstanceID: f.ticket.ActorInstanceID, Sequence: seq, WorldStateRevision: rev, PreviousStateRevision: previous, Actor: wire.WorldThreatLife{Token: a.Context.Token, ID: a.Ref.ID, Kind: a.Ref.Kind, SnapshotSHA256: a.Context.SnapshotSHA256}, State: wire.ActorObservationState{RuntimeWorldID: f.ticket.RuntimeWorldID, CoordinateFrame: wire.ActorObservationWorldFrame, Flags: wire.ActorObservationVisible, HP: 100, MP: 100, Scale: 1}}
		b, err := wire.EncodeActorObservation(q)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, wire.Frame{Opcode: wire.ActorObservationOpcode, Body: b[:]}, 0); err != nil {
			t.Fatal(err)
		}
	}
	observe(npc, 1, 1, 0)
	observe(player, 2, 1, 0)
	state := &runtimeSceneRun{npc: npc.Ref, roaming: &runtimeSceneRoamingRun{}}
	f.scene.states = map[entity.GoActorRef]*runtimeSceneRun{npc.Ref: state}
	request, sent, ready, levels, err := state.prepareAggressiveLevels(f.owner, f.ticket, player.Ref, 0)
	if err != nil || !sent || ready || levels != (entity.ScenePerceptionLevelsLab{}) || request.Opcode != wire.LevelPairRequestOpcodeLab {
		t.Fatal("must request current levels", sent, ready, levels, err)
	}
	if _, sent, ready, _, err := state.prepareAggressiveLevels(f.owner, f.ticket, player.Ref, 0); err != nil || sent || ready {
		t.Fatal("duplicated pending read", err)
	}
	// A newer H4 with the exact same pose invalidates the pair. The old read
	// must drain before a fresh request, even if its producer reports available.
	observe(player, 3, 2, 1)
	if _, sent, ready, _, err := state.prepareAggressiveLevels(f.owner, f.ticket, player.Ref, 0); err != nil || sent || ready {
		t.Fatal("replaced undrained witness", err)
	}
	respond := func(frame wire.Frame) runtimeowner.SceneLevelPairReadLab {
		q, err := wire.DecodeLevelPairRequestLab(frame.Body)
		if err != nil {
			t.Fatal(err)
		}
		r := wire.LevelPairResponseLab{Request: q, RequestSHA256: sha256.Sum256(frame.Body), Available: true, Value: wire.LevelPairValueLab{Domain: 1, Caster: 28, Target: 55}}
		b, err := wire.EncodeLevelPairResponseLab(r)
		if err != nil {
			t.Fatal(err)
		}
		st, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, wire.Frame{Opcode: wire.LevelPairResponseOpcodeLab, Body: b[:]}, 0)
		if err != nil || !st.HasLevelPairRead {
			t.Fatal(err)
		}
		f.scene.acceptLevelRead(st.LevelPairRead)
		return st.LevelPairRead
	}
	if read := respond(request); read.Available {
		t.Fatal("old pair survived newer H4")
	}
	request, sent, ready, _, err = state.prepareAggressiveLevels(f.owner, f.ticket, player.Ref, 0)
	if err != nil || !sent || ready {
		t.Fatal("fresh read not issued after drain", err)
	}
	if read := respond(request); !read.Available {
		t.Fatal("current read unavailable")
	}
	for i := 0; i < 2; i++ {
		_, sent, ready, levels, err = state.prepareAggressiveLevels(f.owner, f.ticket, player.Ref, 0)
		if err != nil || sent || !ready || levels != (entity.ScenePerceptionLevelsLab{NPC: 28, Target: 55}) {
			t.Fatal("current read not consumed", levels, err)
		}
	}
	if _, pending := f.owner.ActionDeadline(); pending {
		t.Fatal("level read created a gameplay action")
	}
	observe(npc, 4, 2, 1)
	_, sent, ready, _, err = state.prepareAggressiveLevels(f.owner, f.ticket, player.Ref, 0)
	if err != nil || !sent || ready {
		t.Fatal("NPC revision failed to invalidate cached levels", err)
	}
}
