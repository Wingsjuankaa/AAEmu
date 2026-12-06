package entity

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Change only the context prefix of a production C# UnitState fixture. The
// variable reason must move the entire state, including its repeated actor ID.
func snapshotWithContext(t *testing.T, s Spawn, id uint32, c SpawnContext) []byte {
	t.Helper()
	b := birthSnapshot(t, s, id)
	reason, n, err := reasonBytes(c.Reason)
	if err != nil {
		t.Fatal(err)
	}
	result := make([]byte, len(b)+n-1)
	copy(result, b[:8])
	writeCreator(result[8:25], c.Creator)
	if c.DespawnOnCreatorDeath {
		result[25] = 1
	}
	if c.UseSummonerAggroTarget {
		result[26] = 1
	}
	binary.LittleEndian.PutUint32(result[27:], math.Float32bits(c.LifeTime))
	copy(result[31:], reason[:n])
	copy(result[31+n:], b[32:])
	return result
}

func contextReasons() []SpawnReason {
	result := []SpawnReason{{}, {Type: 1, Scalar32: 0xfedcba98, Scalar16: 0x7654}, {Type: 2, Scalar32: 0xabcdef01}, {Type: 4, Scalar32: 4}, {Type: 9, Scalar32: 9}}
	for _, typ := range []byte{3, 6} {
		for kind, size := range []int{7, 15, 14, 12, 8} {
			r := SpawnReason{Type: typ, CastActionBytes: size}
			r.CastAction[0] = byte(kind)
			for i := 1; i < size; i++ {
				r.CastAction[i] = byte(i)
			}
			// Native serializer reads these CastAction bytes as booleans.
			if kind == 2 {
				r.CastAction[12], r.CastAction[13] = 1, 0
			}
			result = append(result, r)
		}
	}
	return result
}

func TestSpawnContextPreservesAllSupportedReasonAndCreatorUnions(t *testing.T) {
	s := syntheticSpawn()
	for _, creator := range []Creator{{CharacterID: 0xfedcba9876543210, Value: 0x0123456789abcdef}, {Type: 1, NPCID: 0xabcdef, TemplateID: 0x87654321, OwnerID: 0xfedcba9876543210, Flag: 0x98}} {
		for _, reason := range contextReasons() {
			c := SpawnContext{Creator: creator, Reason: reason, TrailingType: -17, DespawnOnCreatorDeath: true, UseSummonerAggroTarget: true, LifeTime: math.Float32frombits(0x80000000)}
			f, err := s.FrameWithContext(c)
			if err != nil {
				t.Fatal(err)
			}
			if f.Opcode != 2 || binary.LittleEndian.Uint32(f.Body[66:]) != 0xffffffef {
				t.Fatal("opaque trailing value changed")
			}
			// The signal decoder independently reads the same union primitives.
			reasonWire, n, _ := reasonBytes(reason)
			event := make([]byte, 32+n)
			binary.LittleEndian.PutUint32(event, s.SpawnerID)
			event[4] = 8
			copy(event[5:], reasonWire[:n])
			copy(event[5+n:], f.Body[45:62])
			copy(event[22+n:], f.Body[66:70])
			copy(event[26+n:], f.Body[70+n:76+n])
			e, err := DecodeSpawnerEvent(event)
			if err != nil || e.Context() != c {
				t.Fatal("event union roundtrip", e, err)
			}
			npc, err := DecodeNPC(snapshotWithContext(t, s, 1000, c))
			if err != nil || !c.matches(npc) || npc.Reason != int8(reason.Type) {
				t.Fatal("variable reason shifted UnitState", npc, err)
			}
			if len(f.Body) != 77+n || f.Body[len(f.Body)-1] != 0 {
				t.Fatal("context packet shape")
			}
		}
	}
	ambient, err := s.FrameWithContext(SpawnContext{})
	if err != nil || len(ambient.Body) != 78 || !bytes.Equal(ambient.Body[45:], make([]byte, 33)) {
		t.Fatal("ambient bytes changed")
	}
}

func TestInvalidContextIsRejectedBeforeAnySlotMutation(t *testing.T) {
	s := syntheticSpawn()
	r, _ := NewRegistryPool(syntheticContent(t), 2)
	r.Start()
	bad := []SpawnContext{
		{Creator: Creator{Type: 2}}, {Creator: Creator{NPCID: 1}}, {Creator: Creator{Type: 1, CharacterID: 1}},
		{Creator: Creator{Type: 1, NPCID: 0x1000000}}, {LifeTime: float32(math.Inf(1))}, {LifeTime: float32(math.NaN())},
		{Reason: SpawnReason{Type: 7}}, {Reason: SpawnReason{Scalar32: 1}}, {Reason: SpawnReason{Type: 2, Scalar16: 1}},
		{Reason: SpawnReason{Type: 3, CastActionBytes: 7, CastAction: [15]byte{5}}},
		{Reason: SpawnReason{Type: 6, CastActionBytes: 7, CastAction: [15]byte{0, 0, 0, 0, 0, 0, 0, 1}}},
	}
	for _, c := range bad {
		before := r.Summary()
		a, _ := r.SlotState(0)
		b, _ := r.SlotState(1)
		if _, err := s.FrameWithContext(c); err == nil {
			t.Fatal("invalid context encoded", c)
		}
		if _, err := r.RearmWithContext([]SlotSpawn{{0, s}, {1, s}}, c); err == nil {
			t.Fatal("invalid context accepted", c)
		}
		aa, _ := r.SlotState(0)
		bb, _ := r.SlotState(1)
		if r.Summary() != before || a != aa || b != bb || len(r.pending) != 0 {
			t.Fatal("partial context mutation")
		}
	}
}

func TestPendingContextCorrelatesReorderedRepliesAndIsOwnedByTheBatch(t *testing.T) {
	s := syntheticSpawn()
	r, _ := NewRegistryPool(syntheticContent(t), 3)
	r.Start()
	a := SpawnContext{Creator: Creator{CharacterID: 1}, Reason: SpawnReason{Type: 2, Scalar32: 21}, LifeTime: 12.5, DespawnOnCreatorDeath: true}
	b := a
	b.Creator.CharacterID = 2
	b.Reason = SpawnReason{Type: 1, Scalar32: 9, Scalar16: 4}
	first, err := r.RearmWithContext([]SlotSpawn{{0, s}, {2, s}}, a)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.RearmWithContext([]SlotSpawn{{1, s}}, b)
	if err != nil {
		t.Fatal(err)
	}
	owned := a
	a.Creator.CharacterID = 99
	// The two occurrences in a batch share exactly one owned context, never
	// an actor copy or a pointer to the caller's mutable value.
	bucket := r.pending[keyOf(s)]
	if bucket[0].context != bucket[1].context || bucket[0].context == &a || *bucket[0].context != owned {
		t.Fatal("context ownership")
	}
	wrong := owned
	wrong.UseSummonerAggroTarget = true
	before := r.Summary()
	if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotWithContext(t, s, 1000, wrong)}); err == nil || r.Summary() != before {
		t.Fatal("mismatched context consumed pending slot")
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotWithContext(t, s, 1001, b)}); err != nil || r.LastResolvedSlot() != 1 {
		t.Fatal("reordered creator reply", err)
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: first[1].Body}); err != nil || r.LastResolvedSlot() != 0 {
		t.Fatal("identical echo must resolve FIFO", err)
	}
	if _, err := r.RetireSlots([]int{2}); err != nil {
		t.Fatal(err)
	}
	f, kind, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotWithContext(t, s, 1002, owned)})
	if err != nil || kind != "npc_late_snapshot_retired" || len(f) != 1 || !bytes.Equal(f[0].Body, removeFrame(1002).Body) {
		t.Fatal("late context creation survived", kind, err)
	}
	before = r.Summary()
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: second[0].Body}); err == nil || r.Summary() != before {
		t.Fatal("resolved context echo consumed another occurrence")
	}
	if r.Summary().Pending != 0 || r.Summary().Live != 1 || r.Summary().LateRetired != 1 || len(r.pending) != 0 {
		t.Fatal(r.Summary())
	}
}

func TestInitialContextIsOwnedAndReleasedWithThePendingBatch(t *testing.T) {
	s := syntheticSpawn()
	c := SpawnContext{Creator: Creator{Type: 1, NPCID: 19, TemplateID: 31, OwnerID: 47}, Reason: SpawnReason{Type: 9, Scalar32: 13}, LifeTime: 4}
	r, err := NewRegistryWithContext(syntheticContent(t), []Spawn{s, s}, c)
	if err != nil {
		t.Fatal(err)
	}
	expected := c
	c.Creator.NPCID++
	frames, err := r.Start()
	if err != nil || len(frames) != 2 {
		t.Fatal(err)
	}
	if r.initialContext != nil {
		t.Fatal("resolved construction context retained")
	}
	for i := 0; i < 2; i++ {
		if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotWithContext(t, s, uint32(1000+i), expected)}); err != nil {
			t.Fatal(err)
		}
	}
	if r.Summary().Pending != 0 || len(r.pending) != 0 {
		t.Fatal("batch context retained after resolution")
	}
	if _, err := NewRegistryWithContext(syntheticContent(t), []Spawn{s}, SpawnContext{Reason: SpawnReason{Type: 7}}); err == nil {
		t.Fatal("invalid initial context")
	}
}

func TestAmbientPendingCannotConsumeAContextualReply(t *testing.T) {
	s := syntheticSpawn()
	r, _ := NewRegistryPool(syntheticContent(t), 2)
	r.Start()
	if _, err := r.Rearm([]SlotSpawn{{0, s}}); err != nil {
		t.Fatal(err)
	}
	c := SpawnContext{Creator: Creator{CharacterID: 42}, Reason: SpawnReason{Type: 2, Scalar32: 17}, LifeTime: 12}
	if _, err := r.RearmWithContext([]SlotSpawn{{1, s}}, c); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotWithContext(t, s, 1001, c)}); err != nil || r.LastResolvedSlot() != 1 {
		t.Fatal("ambient consumed contextual reply", r.LastResolvedSlot(), err)
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, 1000)}); err != nil || r.LastResolvedSlot() != 0 {
		t.Fatal("ambient context no longer resolves", err)
	}
	if r.Summary().Pending != 0 || r.Summary().Live != 2 {
		t.Fatal(r.Summary())
	}
}
