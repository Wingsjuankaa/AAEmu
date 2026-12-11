package lab

import (
	"bytes"
	"crypto/sha256"
	"math"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func scenePopulationRules() spawn.Rules {
	return spawn.Rules{Min: 0, Max: 1, DelayMin: 10, DelayMax: 10}
}

func TestScenePopulationMixedSourceDelaysAndDisabledSlot(t *testing.T) {
	guard := scenePopulationRules()
	roaming := spawn.Rules{Min: 0, Max: 1, DelayMin: 50, DelayMax: 50}
	p, err := newRuntimeScenePopulationSlots([]*spawn.Rules{&guard, nil, &roaming})
	if err != nil {
		t.Fatal(err)
	}
	refs := []entity.GoActorRef{{ID: 1, Kind: wire.GoActorNPC, WorldToken: 11, Generation: 1}, {}, {ID: 3, Kind: wire.GoActorNPC, WorldToken: 13, Generation: 1}}
	for _, slot := range []int{0, 2} {
		s := &p.slots[slot]
		attempt, ok, e := s.controller.BeginImmediate(0)
		if e != nil || !ok {
			t.Fatal(e)
		}
		if e = s.controller.Finish(attempt, spawn.Announced); e != nil {
			t.Fatal(e)
		}
		s.pendingBirth = true
		if _, e = p.committed(slot, refs[slot], 0); e != nil {
			t.Fatal(e)
		}
		observation := entity.GoActorObservationView{WorldStateRevision: 1, State: wire.ActorObservationState{Flags: wire.ActorObservationDead}}
		event, e := p.observed(refs[slot], observation, 1234)
		want := int64(11234)
		if slot == 2 {
			want = 51234
		}
		if e != nil || event == nil || event.DueMS != want {
			t.Fatal("source intervals mixed", event, e)
		}
		if event, e = p.observed(refs[slot], observation, 5000); e != nil || event != nil {
			t.Fatal("duplicate death rescheduled", event, e)
		}
		if event, e = p.retired(refs[slot], 8000); e != nil || event != nil || s.dueMS != want {
			t.Fatal("RETIRE shifted death deadline", event, e)
		}
	}
	disabled := entity.GoActorRef{ID: 2, Kind: wire.GoActorNPC, WorldToken: 12, Generation: 1}
	if event, e := p.committed(1, disabled, 0); e != nil || event != nil {
		t.Fatal(event, e)
	}
	if event, e := p.rejected(1, 0); e != nil || event != nil {
		t.Fatal(event, e)
	}
	if p.slots[1].controller != nil || p.slots[1].activeRef != (entity.GoActorRef{}) {
		t.Fatal("disabled slot acquired scheduling state")
	}
}

func TestScenePopulationRoamingSourceQualification(t *testing.T) {
	r := spawn.Rules{Min: 0, Max: 1, DelayMin: 50, DelayMax: 50}
	c := entity.SpawnerTime{InitiallyActive: true}
	d := entity.Spawn{SpawnerID: 27103, SpawnerType: 3394, TemplateID: 3497}
	if err := qualifiedSoloScenePopulationRules(r, c, 3394, []entity.Spawn{d}); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*spawn.Rules, *entity.SpawnerTime, *entity.Spawn){
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.DelayMin = 0; r.DelayMax = 0 },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.DelayMax++ },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.Start = 1 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.InitiallyActive = false },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.GroupMember = 1 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.SpawnerType++ },
	} {
		badR, badC, badD := r, c, d
		mutate(&badR, &badC, &badD)
		if qualifiedSoloScenePopulationRules(badR, badC, 3394, []entity.Spawn{d, badD}) == nil {
			t.Fatal("later descriptor or unqualified rule accepted")
		}
	}
}

func TestScenePopulationRoamingFreshLifeAtOriginalFiftySeconds(t *testing.T) {
	checkScenePopulationFreshLifeAtFixedDelay(t, 50)
}

func TestScenePopulationHoldFreshLifeAtOriginalFortyFiveSeconds(t *testing.T) {
	checkScenePopulationFreshLifeAtFixedDelay(t, 45)
}

func TestScenePopulationHoldNoPostureFreshLifeAtOriginalFiftyFourSeconds(t *testing.T) {
	checkScenePopulationFreshLifeAtFixedDelay(t, 54)
}

func TestScenePopulationHoldNoPostureExactSourceQualification(t *testing.T) {
	r := spawn.Rules{Min: 0, Max: 1, DelayMin: 54, DelayMax: 54}
	clock := entity.SpawnerTime{InitiallyActive: true}
	d := entity.Spawn{SpawnerID: 66016, SpawnerType: 11752, TemplateID: 10584}
	if err := qualifiedHoldNoPosturePopulationRules(r, clock, []entity.Spawn{d}); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*spawn.Rules, *entity.SpawnerTime, *entity.Spawn){
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.DelayMin = 50; r.DelayMax = 50 },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.DelayMax++ },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.Min = 1 },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.Max = 2 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.InitiallyActive = false },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.Start = 1 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.End = 1 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.Destroy = 1 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.SpawnerID = 66020 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.SpawnerType = 3494 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.TemplateID = 3597 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.GroupID = 1 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.Member = 1 },
	} {
		badRules, badClock, badDescriptor := r, clock, d
		mutate(&badRules, &badClock, &badDescriptor)
		if qualifiedHoldNoPosturePopulationRules(badRules, badClock, []entity.Spawn{badDescriptor}) == nil {
			t.Fatal("unqualified None lifecycle source accepted")
		}
	}
	for _, descriptors := range [][]entity.Spawn{nil, {d, d}} {
		if qualifiedHoldNoPosturePopulationRules(r, clock, descriptors) == nil {
			t.Fatal("non-singleton None lifecycle accepted")
		}
	}
	for _, config := range []*RuntimeConfig{
		{Scene: &RuntimeSceneConfig{Policy: runtimeHoldNoPosture3597Policy, DeathRespawn: true}},
		{Scene: &RuntimeSceneConfig{Policy: runtimeHoldNoPosture10584Policy, DeathRespawn: true}, Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 179}, Spawns: []entity.Spawn{d}}}},
	} {
		if _, err := prepareScenePopulationRules(config, nil); err == nil {
			t.Fatal("protected or wrong-owner None lifecycle reached source population lookup")
		}
	}
}

func TestScenePopulationHoldCrossarmExactSourceQualification(t *testing.T) {
	r := spawn.Rules{Min: 0, Max: 1, DelayMin: 56, DelayMax: 56}
	clock := entity.SpawnerTime{InitiallyActive: true}
	d := entity.Spawn{SpawnerID: 32643, SpawnerType: 8524, TemplateID: 7669}
	if err := qualifiedHoldCrossarmPopulationRules(r, clock, []entity.Spawn{d}); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*spawn.Rules, *entity.SpawnerTime, *entity.Spawn){
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.DelayMin = 50; r.DelayMax = 50 },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.DelayMax++ },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.Min = 1 },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.Max = 2 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.InitiallyActive = false },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.Start = 1 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.End = 1 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.Destroy = 1 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.SpawnerID = 32641 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.SpawnerType = 3494 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.TemplateID = 3597 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.GroupID = 1 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.Member = 1 },
	} {
		badRules, badClock, badDescriptor := r, clock, d
		mutate(&badRules, &badClock, &badDescriptor)
		if qualifiedHoldCrossarmPopulationRules(badRules, badClock, []entity.Spawn{badDescriptor}) == nil {
			t.Fatal("unqualified crossarm lifecycle source accepted")
		}
	}
	for _, descriptors := range [][]entity.Spawn{nil, {d, d}} {
		if qualifiedHoldCrossarmPopulationRules(r, clock, descriptors) == nil {
			t.Fatal("non-singleton crossarm lifecycle accepted")
		}
	}
	for _, config := range []*RuntimeConfig{
		{Scene: &RuntimeSceneConfig{Policy: runtimeHoldNoPosture3597Policy, HoldPosition: &RuntimeSceneHoldPositionConfig{Definition: entity.NavigationAsset{SHA256: entity.SharedHoldCrossarmSourceSHA256Lab}}, DeathRespawn: true}},
		{Scene: &RuntimeSceneConfig{Policy: runtimeHoldPositionBasic4Policy, HoldPosition: &RuntimeSceneHoldPositionConfig{Definition: entity.NavigationAsset{SHA256: entity.SharedHoldCrossarmSourceSHA256Lab}}, DeathRespawn: true}, Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 179}, Spawns: []entity.Spawn{d}}}},
	} {
		if _, err := prepareScenePopulationRules(config, nil); err == nil {
			t.Fatal("wrong-policy or wrong-owner crossarm lifecycle reached source population lookup")
		}
	}
}

func TestScenePopulationHoldCrossarmFreshLifeAtOriginalFiftySixSeconds(t *testing.T) {
	checkScenePopulationFreshLifeAtFixedDelay(t, 56)
}

// Synthetic queue/semantic owner control; original3381 qualification is checked
// separately against the actual source catalog, not asserted by this fixture.
func checkScenePopulationFreshLifeAtFixedDelay(t *testing.T, delay float32) {
	t.Helper()
	f := newPopulationFixture(t, false)
	var err error
	f.scene.population, err = newRuntimeScenePopulation(spawn.Rules{Min: 0, Max: 1, DelayMin: delay, DelayMax: delay}, len(f.scene.spawns))
	if err != nil {
		t.Fatal(err)
	}
	f.request(t, 0)
	a := f.commit(t, 1, 0)
	f.dead(t, a, time.Second)
	f.retire(t, a, 5*time.Second)
	due := time.Second + time.Duration(delay*1000)*time.Millisecond
	if _, emitted, _, e := f.scene.nextPopulationBirth(f.owner, f.ticket, due-time.Millisecond); e != nil || emitted {
		t.Fatal("early singleton birth", e)
	}
	if _, emitted, event, e := f.scene.nextPopulationBirth(f.owner, f.ticket, due); e != nil || !emitted || event.DueMS != due.Milliseconds() {
		t.Fatal("missing original singleton deadline", event, e)
	}
	b := f.commit(t, 2, due+time.Millisecond)
	if b.Ref == a.Ref || b.Ref.Generation <= a.Ref.Generation || b.Ref.WorldToken == a.Ref.WorldToken {
		t.Fatal("replacement reused old life")
	}
	// Old corpse/death notifications cannot release the fresh population unit.
	dead := entity.GoActorObservationView{WorldStateRevision: 99, State: wire.ActorObservationState{Flags: wire.ActorObservationDead}}
	if event, e := f.scene.population.observed(a.Ref, dead, due.Milliseconds()+2); e != nil || event != nil {
		t.Fatal("old death released replacement life", event, e)
	}
	if event, e := f.scene.population.retired(a.Ref, due.Milliseconds()+3); e != nil || event != nil {
		t.Fatal("old retirement released replacement life", event, e)
	}
	if slot := &f.scene.population.slots[0]; slot.activeRef != b.Ref || slot.released || slot.dueMS != 0 {
		t.Fatal("old life contaminated fresh population metadata")
	}
}

// Existing synthetic writer/canonical semantic owner, not an original gameplay
// capture. Diagnostics is deliberately false: scheduling must not need a logger.
type populationFixture struct {
	owner    *runtimeowner.Owner
	scene    *runtimeSceneOwner
	ticket   runtimeowner.Ticket
	content  *entity.Content
	body     []byte
	sequence uint64
}

func newPopulationFixture(t testing.TB, enabled bool) *populationFixture {
	return newPopulationFixtureProfile(t, enabled, wire.GoActorProfileWorldActionsV5, wire.GoActorWorldActionsFeaturesV5)
}

func newPopulationFixtureProfile(t testing.TB, enabled bool, profile wire.GoActorProfile, features uint32) *populationFixture {
	t.Helper()
	c := actionsTestConfig()
	z := c.Zones[0]
	cat, err := catalog.Load(c.Catalog.Path, c.Catalog.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	ticket := RuntimeTicket{RuntimeMapping: z.RuntimeMapping, NormalSessionID: 19, Generation: 10, ControlSerial: 31, ActorEpoch: 77}.ownerTicket()
	hello := wire.GoActorHello{Kind: 1, Profile: profile, ZoneID: z.ZoneID,
		InstanceID: z.ActorInstanceID, Features: features}
	ack := hello
	ack.Kind, ack.Epoch = 2, ticket.ActorEpoch
	o, err := runtimeowner.New(runtimeowner.Options{Ticket: ticket, Request: hello, Ack: ack, Content: content,
		Capacity: 4, Spawns: z.Spawns, WorldFacts: aggro.WorldThreatFactsLimitsLab{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16},
		BirthTimeout: 30 * time.Second, ActionTimeout: time.Minute, MaxHeldBytes: wire.MaxBodyBytes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(o.Close)
	s := &runtimeSceneOwner{spawns: z.Spawns}
	if enabled {
		s.population, err = newRuntimeScenePopulation(scenePopulationRules(), len(z.Spawns))
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, frame := range []wire.Frame{{Opcode: 0x13, Body: make([]byte, 5)}, {Opcode: 0x14, Body: make([]byte, 5)},
		{Opcode: 5, Body: []byte{1, 0}}, {Opcode: 0x85, Body: make([]byte, 4)}} {
		if _, err = o.Handle(ticket, runtimeowner.SideNormal, frame, 0); err != nil {
			t.Fatal(err)
		}
	}
	return &populationFixture{owner: o, scene: s, ticket: ticket, content: content, body: runtimeNPCBody(t)}
}

func (f *populationFixture) request(t testing.TB, now time.Duration) wire.Frame {
	t.Helper()
	frame, _, err := f.scene.requestBirth(f.owner, f.ticket, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

func (f *populationFixture) commit(t testing.TB, token uint64, now time.Duration) entity.GoActorView {
	t.Helper()
	npc, err := entity.DecodeNPC(f.body)
	if err != nil {
		t.Fatal(err)
	}
	begin := wire.GoActorContext{Operation: wire.GoActorBegin, Epoch: 77, Token: token, Revision: 1, ID: npc.ID,
		Kind: wire.GoActorNPC, SnapshotSHA256: sha256.Sum256(f.body), Stats: wire.GoActorStatContext{AggroGetterBits: math.Float32bits(100),
			IncomingGetterBits: math.Float32bits(100), AggroFactorBits: math.Float32bits(1), IncomingFactorBits: math.Float32bits(1)}}
	encoded, err := wire.EncodeGoActorContext(begin)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		side  runtimeowner.Side
		frame wire.Frame
	}{
		{runtimeowner.SideNormal, wire.Frame{Opcode: 2, Body: f.body}},
		{runtimeowner.SideActor, wire.Frame{Opcode: wire.GoActorContextOpcode, Body: encoded[:]}},
		{runtimeowner.SideActor, wire.Frame{Opcode: 2, Body: f.body}},
	} {
		step, e := f.owner.Handle(f.ticket, input.side, input.frame, now)
		if e != nil {
			t.Fatal(e)
		}
		if step.HasBirth && (step.BirthRef.ID != npc.ID || step.BirthRef.WorldToken != token || step.Actor.HasEvent) {
			t.Fatal("birth identity metadata depends on optional diagnostics", step)
		}
		if e = f.scene.acceptBirthSourceLab(f.owner, f.ticket, step); e != nil {
			t.Fatal(e)
		}
		if _, e = f.scene.populationStep(f.owner, step, now); e != nil {
			t.Fatal(e)
		}
	}
	a, ok := f.owner.Lookup(npc.ID)
	if !ok {
		t.Fatal("fixture birth absent")
	}
	return a
}

func (f *populationFixture) dead(t testing.TB, a entity.GoActorView, now time.Duration) (wire.Frame, *RuntimeScenePopulationEvent) {
	t.Helper()
	f.sequence++
	observation := wire.ActorObservation{Epoch: 77, Sequence: f.sequence, ZoneID: f.ticket.ZoneID, InstanceID: f.ticket.ActorInstanceID,
		Actor:              wire.WorldThreatLife{ID: a.Ref.ID, Kind: a.Ref.Kind, Token: a.Ref.WorldToken, SnapshotSHA256: a.Context.SnapshotSHA256},
		WorldStateRevision: 1, State: wire.ActorObservationState{RuntimeWorldID: f.ticket.ActorInstanceID,
			CoordinateFrame: wire.ActorObservationWorldFrame, Flags: wire.ActorObservationDead | wire.ActorObservationVisible, Scale: 1}}
	b, err := wire.EncodeActorObservation(observation)
	if err != nil {
		t.Fatal(err)
	}
	frame := wire.Frame{Opcode: wire.ActorObservationOpcode, Body: b[:]}
	step, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, frame, now)
	if err != nil || !step.HasObservation || step.ObservedRef != a.Ref || !step.HasOutbound || step.Actor.HasEvent {
		t.Fatal("committed H4 must expose exact ref before ACK, without diagnostic observer", step, err)
	}
	event, err := f.scene.populationStep(f.owner, step, now)
	if err != nil {
		t.Fatal(err)
	}
	return frame, event
}

func (f *populationFixture) retire(t testing.TB, a entity.GoActorView, now time.Duration) *RuntimeScenePopulationEvent {
	t.Helper()
	c := a.Context
	c.Operation, c.Revision = wire.GoActorRetire, 2
	c.Stats = wire.GoActorStatContext{}
	b, err := wire.EncodeGoActorContext(c)
	if err != nil {
		t.Fatal(err)
	}
	step, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, wire.Frame{Opcode: wire.GoActorContextOpcode, Body: b[:]}, now)
	if err != nil || !step.HasRetiredRef || step.RetiredRef != a.Ref {
		t.Fatal(step, err)
	}
	event, err := f.scene.populationStep(f.owner, step, now)
	if err != nil {
		t.Fatal(err)
	}
	return event
}

func TestScenePopulationQualifiedSourceAndDefaultDisabled(t *testing.T) {
	descriptors := []entity.Spawn{{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 8172}}
	r, clock := scenePopulationRules(), entity.SpawnerTime{InitiallyActive: true}
	if err := qualifiedScenePopulationRules(r, clock, descriptors); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*spawn.Rules, *entity.SpawnerTime, *entity.Spawn){
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.Min = 1 },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.Max = 2 },
		func(r *spawn.Rules, _ *entity.SpawnerTime, _ *entity.Spawn) { r.DelayMax = 11 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.InitiallyActive = false },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.Destroy = 1 },
		func(_ *spawn.Rules, c *entity.SpawnerTime, _ *entity.Spawn) { c.End = 24 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.SpawnerType++ },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.GroupID = 1 },
		func(_ *spawn.Rules, _ *entity.SpawnerTime, d *entity.Spawn) { d.Member = 1 },
	} {
		badRules, badClock, descriptor := r, clock, descriptors[0]
		mutate(&badRules, &badClock, &descriptor)
		if qualifiedScenePopulationRules(badRules, badClock, []entity.Spawn{descriptor}) == nil {
			t.Fatal("unqualified source rule/group/time admitted")
		}
	}
	if rules, err := prepareScenePopulationRules(&RuntimeConfig{Scene: &RuntimeSceneConfig{}}, nil); err != nil || rules != nil {
		t.Fatal("default false attempted source population load", err)
	}
	f := newPopulationFixture(t, false)
	if _, err := prepareScenePopulationRules(&RuntimeConfig{Scene: &RuntimeSceneConfig{DeathRespawn: true}, Zones: runtimeTestConfig().Zones}, f.content); err == nil {
		t.Fatal("missing/unqualified synthetic source fields became accepted defaults")
	}
	if _, emitted, event, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 0); err != nil || emitted || event != nil {
		t.Fatal("disabled scene manufactured an initial birth", err)
	}
	f.request(t, 0)
	a := f.commit(t, 1, 0)
	_, event := f.dead(t, a, time.Second)
	if event != nil || f.scene.population != nil {
		t.Fatal("default false acquired population metadata")
	}
}

func TestScenePopulationDeathDeadlineNotCorpseRetirement(t *testing.T) {
	f := newPopulationFixture(t, true)
	if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, time.Second); err != nil || emitted {
		t.Fatal("no explicit initial birth was requested", err)
	}
	firstRequest := f.request(t, time.Second)
	a := f.commit(t, 1, time.Second)
	_, event := f.dead(t, a, 1234*time.Millisecond)
	if event == nil || event.Event != "death_release" || event.Ref != a.Ref || event.DeathMS != 1234 || event.DueMS != 11234 || event.Reserved != 0 || event.Queued != 1 {
		t.Fatal("death did not release one source unit at exact first H4 time", event)
	}
	if event = f.retire(t, a, 5*time.Second); event != nil {
		t.Fatal("corpse/operational retirement released death twice", event)
	}
	if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 11233*time.Millisecond); err != nil || emitted {
		t.Fatal("birth before death+10000", err)
	}
	frame, emitted, event, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 11234*time.Millisecond)
	if err != nil || !emitted || !bytes.Equal(frame.Body, firstRequest.Body) || frame.Opcode != firstRequest.Opcode || event.DueMS != 11234 || event.ActualMS != 11234 || event.Ref != a.Ref || event.Reserved != 1 || event.Queued != 0 {
		t.Fatal("replacement did not reuse exact normal request/reserve before write", event, err)
	}
	if _, emitted, _, err = f.scene.nextPopulationBirth(f.owner, f.ticket, 11235*time.Millisecond); err != nil || emitted || f.owner.Summary().PendingBirths != 1 {
		t.Fatal("pending birth overspawned", err)
	}
	stale := runtimeowner.Step{HasBirth: true, Birth: runtimeowner.BirthCommitReceipt{Slot: 0, Descriptor: f.scene.spawns[0]}, BirthRef: a.Ref}
	if _, err := f.scene.populationStep(f.owner, stale, 11235*time.Millisecond); err == nil || !f.scene.population.slots[0].pendingBirth || f.scene.population.slots[0].controller.State().Reserved != 1 {
		t.Fatal("old full-life commit replaced a pending new reservation")
	}
	b := f.commit(t, 2, 11235*time.Millisecond)
	if b.Ref == a.Ref || b.Ref.Generation <= a.Ref.Generation || f.scene.population.slots[0].activeRef != b.Ref {
		t.Fatal("new body did not bind fresh full life")
	}
}

func TestScenePopulationDuplicateDeathAndLateRetirePreserveAnchor(t *testing.T) {
	f := newPopulationFixture(t, true)
	f.request(t, 0)
	a := f.commit(t, 1, 0)
	frame, event := f.dead(t, a, 2*time.Second)
	if event == nil {
		t.Fatal("first dead H4 missing")
	}
	step, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, frame, 9*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if replay, err := f.scene.populationStep(f.owner, step, 9*time.Second); err != nil || replay != nil {
		t.Fatal("duplicate H4 released twice", replay, err)
	}
	if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 12*time.Second); err != nil || emitted {
		t.Fatal("pool slot still held by operational corpse", err)
	}
	f.retire(t, a, 15*time.Second)
	_, emitted, event, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 15*time.Second)
	if err != nil || !emitted || event.DeathMS != 2000 || event.DueMS != 12000 || event.ActualMS != 15000 {
		t.Fatal("late RETIRE restarted source deadline", event, err)
	}
}

func TestScenePopulationFullRefAndOtherSlotCannotRelease(t *testing.T) {
	p, err := newRuntimeScenePopulation(scenePopulationRules(), 2)
	if err != nil {
		t.Fatal(err)
	}
	ref := entity.GoActorRef{ID: 268, Kind: wire.GoActorNPC, WorldToken: 3, Generation: 7, LocalSession: 9, Epoch: 77, ZoneID: 179}
	for i := range p.slots {
		a, ok, err := p.slots[i].controller.BeginImmediate(0)
		if err != nil || !ok || p.slots[i].controller.Finish(a, spawn.Announced) != nil {
			t.Fatal("reservation setup", err)
		}
		p.slots[i].activeRef = ref
		p.slots[i].activeRef.ID += uint32(i)
	}
	observation := entity.GoActorObservationView{WorldStateRevision: 1, State: wire.ActorObservationState{Flags: wire.ActorObservationDead}}
	for _, mutate := range []func(*entity.GoActorRef){
		func(r *entity.GoActorRef) { r.Generation++ }, func(r *entity.GoActorRef) { r.WorldToken++ },
		func(r *entity.GoActorRef) { r.LocalSession++ }, func(r *entity.GoActorRef) { r.Epoch++ },
		func(r *entity.GoActorRef) { r.Kind = wire.GoActorCharacter }, func(r *entity.GoActorRef) { r.ID += 10 },
	} {
		old := ref
		mutate(&old)
		if event, err := p.observed(old, observation, 100); err != nil || event != nil {
			t.Fatal("stale or other life altered source population", event, err)
		}
	}
	if event, err := p.observed(ref, observation, 100); err != nil || event == nil || p.slots[1].controller.State().Reserved != 1 || p.slots[1].controller.State().Queued != 0 {
		t.Fatal("one life changed sibling population", event, err)
	}
}

func TestScenePopulationAliveManualRecreationClearsQueue(t *testing.T) {
	f := newPopulationFixture(t, true)
	f.request(t, 0)
	a := f.commit(t, 1, 0)
	event := f.retire(t, a, time.Second)
	if event == nil || event.Event != "alive_retire_release" || event.DueMS != 11000 {
		t.Fatal("explicit alive retirement failed normal release", event)
	}
	stale := f.ticket
	stale.ControlSerial++
	if _, _, err := f.scene.requestBirth(f.owner, stale, 0, 1001*time.Millisecond); err != runtimeowner.ErrStaleTicket {
		t.Fatal("stale manual control accepted", err)
	}
	if job, ok := f.scene.population.slots[0].controller.NextJob(); !ok || job.DueMS != 11000 {
		t.Fatal("stale control erased queued death/retirement work")
	}
	f.request(t, 1001*time.Millisecond)
	state := f.scene.population.slots[0].controller.State()
	if state.Reserved != 1 || state.Queued != 0 {
		t.Fatal("manual force retained old release job", state)
	}
	b := f.commit(t, 2, 1001*time.Millisecond)
	if b.Ref.Generation <= a.Ref.Generation {
		t.Fatal("manual recreation reused an old generation")
	}
	if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 12*time.Second); err != nil || emitted {
		t.Fatal("old queue created a duplicate after manual recreation", err)
	}
	// Without an explicit recreation, normal live retirement also queues a
	// replacement. Retain its exact predecessor, without labelling it a death.
	g := newPopulationFixture(t, true)
	g.request(t, 0)
	previous := g.commit(t, 1, 0)
	g.retire(t, previous, time.Second)
	_, emitted, event, err := g.scene.nextPopulationBirth(g.owner, g.ticket, 11*time.Second)
	if err != nil || !emitted || event.Ref != previous.Ref || event.DeathMS != 0 || event.AnchorMS != 1000 || event.DueMS != 11000 || event.Reserved != 1 || event.Queued != 0 {
		t.Fatal("live retirement replacement lost predecessor identity or invented a death", event, err)
	}
}

func TestScenePopulationWorldRejectionReturnsReservationWithoutHotLoop(t *testing.T) {
	f := newPopulationFixture(t, true)
	request := f.request(t, 0)
	step, err := f.owner.Handle(f.ticket, runtimeowner.SideNormal, wire.Frame{Opcode: 3, Body: request.Body}, time.Second)
	if err != nil || !step.HasRejectedBirth || step.RejectedBirthSlot != 0 || f.owner.Summary().PendingBirths != 0 {
		t.Fatal("World rejection lost exact request slot", step, err)
	}
	event, err := f.scene.populationStep(f.owner, step, time.Second)
	if err != nil || event == nil || event.Reserved != 0 || event.Queued != 1 || event.DueMS != 11000 {
		t.Fatal("World rejection leaked announced reservation", event, err)
	}
	for _, at := range []time.Duration{time.Second, 2 * time.Second, 10999 * time.Millisecond} {
		if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, at); err != nil || emitted {
			t.Fatal("unknown World rejection spun instead of source-delay adapter recovery", err)
		}
	}
	if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 11*time.Second); err != nil || !emitted {
		t.Fatal("World rejection could not recover later", err)
	}
	f.commit(t, 1, 11*time.Second)
	if state := f.scene.population.slots[0].controller.State(); state.Reserved != 1 || state.Queued != 0 {
		t.Fatal("recovered reservation accounting", state)
	}
}

func TestScenePopulationPendingActionRetireAndLateACKDoNotOverspawn(t *testing.T) {
	f := newPopulationFixture(t, true)
	f.request(t, 0)
	a := f.commit(t, 1, 0)
	requestFrame, err := f.owner.RequestRemove(f.ticket, a.Ref, 0, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	request, err := wire.DecodeZoneActionRequest(requestFrame.Body)
	if err != nil {
		t.Fatal(err)
	}
	f.dead(t, a, 2*time.Second)
	f.retire(t, a, 3*time.Second)
	if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 12*time.Second); err != nil || emitted {
		t.Fatal("pending action ACK failed owner backpressure", err)
	}
	ack := wire.ZoneActionAck{Ticket: request.Ticket, Sequence: request.Sequence, Kind: request.Kind, Life: request.Life,
		RequestSHA256: sha256.Sum256(requestFrame.Body), BaselineRevision: request.BaselineRevision, BaselineDigest: request.BaselineDigest,
		Status: wire.ZoneActionRejectedBeforeCommit}
	b, err := wire.EncodeZoneActionAck(ack)
	if err != nil {
		t.Fatal(err)
	}
	frame := wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: b[:]}
	step, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, frame, 12*time.Second)
	if err != nil || !step.HasActionAck {
		t.Fatal(err)
	}
	if event, err := f.scene.populationStep(f.owner, step, 12*time.Second); err != nil || event != nil {
		t.Fatal("old action ACK affected source population", event, err)
	}
	if _, emitted, _, err := f.scene.nextPopulationBirth(f.owner, f.ticket, 12001*time.Millisecond); err != nil || !emitted {
		t.Fatal("ACK clear did not unblock exactly one due birth", err)
	}
	f.commit(t, 2, 12001*time.Millisecond)
	step, err = f.owner.Handle(f.ticket, runtimeowner.SideActor, frame, 12002*time.Millisecond)
	if err != nil || !step.ActionReplayed {
		t.Fatal("bounded old ACK replay was not recognized", err)
	}
	if event, err := f.scene.populationStep(f.owner, step, 12002*time.Millisecond); err != nil || event != nil || f.scene.population.slots[0].controller.State().Reserved != 1 {
		t.Fatal("ACK after reuse released the new population", event, err)
	}
}
