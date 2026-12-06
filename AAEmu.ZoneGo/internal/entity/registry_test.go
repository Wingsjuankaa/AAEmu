package entity

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func syntheticContent(t *testing.T) *Content {
	t.Helper()
	b, err := os.ReadFile("testdata/content.zgpack")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	c, err := catalog.Load("testdata/content.zgpack", hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	content, err := NewContent(c)
	if err != nil {
		t.Fatal(err)
	}
	return content
}
func syntheticSpawn() Spawn {
	return Spawn{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 0xf0e1d2c3, Scale: 1.25, X: -123.25, Y: 456.5, Z: 78.125}
}
func snapshotForAmbient(t *testing.T) []byte {
	b := fixtures(t)["npc-appearance-3"]
	b[4] = 0
	b[5] = 0
	binary.LittleEndian.PutUint16(b[6:], 0)
	clear(b[8:31])      // Ambient has the empty character creator, flags and lifetime.
	clear(b[len(b)-9:]) // Group metadata matches this synthetic ordinary member.
	return b
}
func TestSharedContentAndIsolatedMutableRegistries(t *testing.T) {
	c := syntheticContent(t)
	s := syntheticSpawn()
	a, err := NewRegistry(c, []Spawn{s})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewRegistry(c, []Spawn{s})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*Registry{a, b} {
		frames, err := r.Start()
		if err != nil || len(frames) != 1 || len(frames[0].Body) != 78 {
			t.Fatal("start")
		}
		if _, _, err := r.Apply(wire.Frame{Opcode: 8, Body: []byte{0x33, 0x22, 0x11}}); err != nil {
			t.Fatal(err)
		} // World clears stale ID first.
		if _, kind, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotForAmbient(t)}); err != nil || kind != "npc_snapshot_created" {
			t.Fatalf("create: %s %v", kind, err)
		}
	}
	if a.content != b.content {
		t.Fatal("catalog copied")
	}
	a.actors[0x112233].snapshot.HP = 1
	a.actors[0x112233].snapshot.Appearance.Face.Modifiers[0] = 77
	if b.actors[0x112233].snapshot.HP == 1 || b.actors[0x112233].snapshot.Appearance.Face.Modifiers[0] == 77 {
		t.Fatal("mutable state crossed instance boundary")
	}
	frames, err := a.RetireLabActors()
	if err != nil || len(frames) != 1 || frames[0].Opcode != 3 || len(frames[0].Body) != 7 {
		t.Fatal("remove contract")
	}
	if a.Summary().Live != 0 || b.Summary().Live != 1 {
		t.Fatal("retirement crossed instance boundary")
	}
	if _, err := a.RetireLabActors(); err == nil {
		t.Fatal("double retirement")
	}
}
func TestContentRejectsMissingOrMismatchedDependencies(t *testing.T) {
	c := syntheticContent(t)
	s := syntheticSpawn()
	if err := c.ValidateSpawn(s); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Spawn){func(s *Spawn) { s.TemplateID = 999 }, func(s *Spawn) { s.SpawnerType = 999 }, func(s *Spawn) { s.Member = 1 }, func(s *Spawn) { s.Scale = 1 }, func(s *Spawn) { s.GroupType = 2 }} {
		x := s
		change(&x)
		if err := c.ValidateSpawn(x); err == nil {
			t.Fatal("invented/unsupported content dependency")
		}
	}
}

func TestRepeatedNativeBucketResolvesEveryOccurrenceWithoutInventingIndices(t *testing.T) {
	c, s := syntheticContent(t), syntheticSpawn()
	r, err := NewRegistry(c, []Spawn{s, s, s})
	if err != nil {
		t.Fatal(err)
	}
	frames, err := r.Start()
	if err != nil || len(frames) != 3 || r.Summary().Pending != 3 || len(r.pending) != 1 {
		t.Fatal("requests collapsed", err, r.Summary())
	}
	for i, id := range []uint32{0x112233, 0x223344} {
		body := snapshotForAmbient(t)
		// Header ID and the repeated NPC identity both use World-assigned u24.
		marker := []byte{0x33, 0x22, 0x11}
		identityAt := 35 + 2 + int(binary.LittleEndian.Uint16(body[35:])) + 4
		for _, at := range []int{32, identityAt} {
			if !bytes.Equal(body[at:at+3], marker) {
				t.Fatal("fixture identity moved")
			}
			body[at] = byte(id)
			body[at+1] = byte(id >> 8)
			body[at+2] = byte(id >> 16)
		}
		if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: body}); err != nil {
			t.Fatal(err)
		}
		if r.LastResolvedSlot() != i || r.LastCreatedSpawn() != s {
			t.Fatal("occurrence order or source changed")
		}
		if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: body}); err == nil {
			t.Fatal("same World ID accepted twice")
		}
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: frames[2].Body}); err != nil {
		t.Fatal(err)
	}
	if r.LastResolvedSlot() != 2 {
		t.Fatal("rejection occurrence identity")
	}
	state := r.Summary()
	if state.Created != 2 || state.Rejected != 1 || state.Pending != 0 || state.Live != 2 || len(r.pending) != 0 {
		t.Fatal(state)
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: frames[2].Body}); err == nil {
		t.Fatal("unmatched repeat rejection")
	}
	if _, err := r.RetireLabActors(); err != nil || r.Summary().Removed != 2 || r.Summary().Live != 0 {
		t.Fatal("retirement", err)
	}
}
func TestRegistryRejectsUnsolicitedStatesAndAccountsForWorldRejections(t *testing.T) {
	c := syntheticContent(t)
	s := syntheticSpawn()
	r, err := NewRegistry(c, []Spawn{s})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotForAmbient(t)}); err == nil {
		t.Fatal("state before request")
	}
	frames, err := r.Start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RetireLabActors(); err == nil {
		t.Fatal("pending request lost")
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: frames[0].Body}); err != nil {
		t.Fatal(err)
	}
	if s := r.Summary(); s.Pending != 0 || s.Rejected != 1 || s.Created != 0 {
		t.Fatal("rejection accounting")
	}
	if r.LastRejected() != s {
		t.Fatal("rejection identity was lost")
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: frames[0].Body}); err == nil {
		t.Fatal("unmatched duplicate rejection")
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 4, Body: []byte{1, 2, 3}}); err == nil {
		t.Fatal("foreign despawn accepted")
	}
}
