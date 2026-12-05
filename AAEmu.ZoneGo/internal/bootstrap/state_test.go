package bootstrap

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type fixture struct {
	Name string `json:"name"`
	Hex  string `json:"frame_hex"`
}

func frames(t testing.TB) []wire.Frame {
	t.Helper()
	b, err := os.ReadFile("testdata/bootstrap-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Fixtures []fixture `json:"fixtures"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Fixtures) != 8 {
		t.Fatal("expected 8 C# producer fixtures")
	}
	out := make([]wire.Frame, len(file.Fixtures))
	for i, f := range file.Fixtures {
		raw, err := hex.DecodeString(f.Hex)
		if err != nil {
			t.Fatal(err)
		}
		out[i], err = wire.ReadFrame(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestActualCSharpBootstrapChunksAndFields(t *testing.T) {
	s := New()
	all := frames(t)
	for i, frame := range all {
		if s.Complete() && i < 7 {
			t.Fatalf("ready before complete bootstrap: %d", i)
		}
		if err := s.Apply(frame); err != nil {
			t.Fatalf("frame %d opcode %x: %v", i, frame.Opcode, err)
		}
	}
	if got := s.Summary(); !got.Complete || got.Factions != 2 || got.Relations != 1 || got.PersistentSpawners != 0 || !got.ClockSeeded {
		t.Fatalf("summary: %+v", got)
	}
	f := s.factions[148]
	if f.MotherID != 3 || f.Name != "Facción ñ" || f.OwnerID != 0xfedcba98 || f.OwnerName != "Propietario" || f.UnitOwnerType != -2 ||
		f.PoliticalSystem != 7 || f.CreatedUnix != 0x11223344 || !f.AggroLink || f.DiplomacyTarget || f.AllowChangeName != 2 || f.RenameUnix != 0x55667788 || !f.IntegrationFaction {
		t.Fatalf("faction: %+v", f)
	}
	r := s.relations[0]
	if r.ID != 148 || r.OtherID != 149 || r.State != 3 || r.NextState != 4 || r.UpdateUnix != 123456 || r.ChangeUnix != 654321 ||
		r.UpdaterID != 0xf0e1d2c3 || r.UpdaterName != "Actualizador ñ" || r.ConfirmerID != 0x12345678 || r.ConfirmerName != "Confirmador" {
		t.Fatalf("relation: %+v", r)
	}
	if s.hour != 6.25 || s.detailed != ([4]float32{6.25, 0.0012, 0, 24}) || s.worldSeconds != 45555 {
		t.Fatal("clock fields differ")
	}
	movement := s.pendingMovements[uint32(0xffffffef)]
	if movement.Time != 0xfffffffe || uint64(movement.X) != 0xfedcba9876543210 || uint64(movement.Y) != 0x0123456789abcdef ||
		movement.Z != 12.5 || movement.Rotation != ([4]float32{0.1, 0.2, 0.3, 0.4}) || movement.Velocity != ([3]float32{1, 2, 3}) ||
		movement.AngularVelocity != ([3]float32{4, 5, 6}) || movement.Scale != 1.25 {
		t.Fatalf("movement changed: %+v", movement)
	}
	if s.Summary().PendingMovements != 1 {
		t.Fatal("movement was discarded")
	}
}

func TestMalformedFrameHasNoPartialMutation(t *testing.T) {
	for _, frame := range frames(t) {
		for n := 0; n < len(frame.Body); n++ {
			s := New()
			before := s.Summary()
			if err := s.Apply(wire.Frame{Opcode: frame.Opcode, Body: frame.Body[:n]}); err == nil {
				t.Fatalf("accepted truncated opcode %x length %d", frame.Opcode, n)
			}
			if s.Summary() != before {
				t.Fatal("partial state after rejection")
			}
		}
	}
	s := New()
	f := frames(t)[0]
	if err := s.Apply(f); err != nil {
		t.Fatal(err)
	}
	before := s.Summary()
	if err := s.Apply(f); err == nil {
		t.Fatal("duplicate faction accepted")
	}
	if s.Summary() != before {
		t.Fatal("duplicate mutated state")
	}
	if err := s.Apply(wire.Frame{Opcode: 0xffff}); err == nil {
		t.Fatal("unknown opcode silently ignored")
	}
}

func TestZeroListsAndNoEarlyReadiness(t *testing.T) {
	s := New()
	for _, f := range []wire.Frame{{Opcode: FactionList, Body: []byte{0, 0, 0, 0, 0}},
		{Opcode: RelationList, Body: []byte{0, 0, 0, 0, 0}}, {Opcode: SpawnerList, Body: []byte{1, 0}}} {
		if err := s.Apply(f); err != nil {
			t.Fatal(err)
		}
	}
	if s.Complete() {
		t.Fatal("complete before final clock marker")
	}
	if err := s.Apply(wire.Frame{Opcode: WorldGameTime, Body: []byte{0, 0, 0, 0}}); err != nil || !s.Complete() {
		t.Fatal("valid empty bootstrap rejected")
	}
}

func FuzzWorldBootstrap(f *testing.F) {
	for _, frame := range frames(f) {
		f.Add(frame.Opcode, frame.Body)
	}
	f.Fuzz(func(t *testing.T, opcode uint16, body []byte) {
		s := New()
		before := s.Summary()
		if err := s.Apply(wire.Frame{Opcode: opcode, Body: body}); err != nil && s.Summary() != before {
			t.Fatal("rejected packet partially mutated bootstrap")
		}
	})
}
