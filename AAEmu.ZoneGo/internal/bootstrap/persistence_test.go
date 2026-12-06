package bootstrap

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func persistentFrames(t testing.TB) ([]wire.Frame, wire.Frame) {
	t.Helper()
	raw, err := os.ReadFile("testdata/persistence-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Fixtures []fixture `json:"fixtures"`
		Saved    string    `json:"saved_dead_frame_hex"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	decode := func(value string) wire.Frame {
		raw, err := hex.DecodeString(value)
		if err != nil {
			t.Fatal(err)
		}
		frame, err := wire.ReadFrame(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return frame
	}
	if len(doc.Fixtures) != 3 {
		t.Fatal("expected three actual C# producer chunks")
	}
	frames := make([]wire.Frame, len(doc.Fixtures))
	for i, row := range doc.Fixtures {
		frames[i] = decode(row.Hex)
	}
	return frames, decode(doc.Saved)
}

func TestPersistentChunksRetainNativeOrderAndDetachedOwnership(t *testing.T) {
	frames, saved := persistentFrames(t)
	s := New()
	if rows, ready := s.PersistentSpawners(); ready || rows != nil {
		t.Fatal("visible before final chunk")
	}
	for i, frame := range frames {
		if err := s.Apply(frame); err != nil {
			t.Fatal(err)
		}
		rows, ready := s.PersistentSpawners()
		if i < 2 && (ready || rows != nil) {
			t.Fatal("partial list escaped")
		}
	}
	rows, ready := s.PersistentSpawners()
	if !ready || len(rows) != 201 || s.spawnerIDs != nil {
		t.Fatal("missing final rows or retained dedup index")
	}
	for i, row := range rows {
		if row != (Spawner{uint32(9000 - i), 0xf0000000 + uint32(i), byte(i % 3)}) {
			t.Fatalf("wire row %d changed: %+v", i, row)
		}
	}
	rows[0] = Spawner{}
	next, _ := s.PersistentSpawners()
	if next[0].ID != 9000 {
		t.Fatal("consumer mutated retained state")
	}
	if err := s.Apply(saved); err == nil {
		t.Fatal("second final accepted")
	}
	if after, _ := s.PersistentSpawners(); !reflect.DeepEqual(next, after) {
		t.Fatal("rejected final mutated state")
	}
	other := New()
	if err := other.Apply(saved); err != nil {
		t.Fatal(err)
	}
	dead, ready := other.PersistentSpawners()
	if !ready || !reflect.DeepEqual(dead, []Spawner{{70, 202, 0}}) {
		t.Fatal("actual saved NPC identity lost")
	}
	if empty := New(); empty.Apply(wire.Frame{Opcode: SpawnerList, Body: []byte{1, 0}}) != nil {
		t.Fatal("empty final rejected")
	} else if rows, ready := empty.PersistentSpawners(); !ready || len(rows) != 0 || empty.spawnerIDs != nil {
		t.Fatal("empty final ownership")
	}
}

func TestPersistentChunkRejectionsAreAtomicAndRecoverable(t *testing.T) {
	frames, _ := persistentFrames(t)
	for _, bad := range []wire.Frame{
		frames[0], // Duplicate across chunks.
		{Opcode: SpawnerList, Body: []byte{0, 0}},
		{Opcode: SpawnerList, Body: append(append([]byte(nil), frames[1].Body...), 0)},
		{Opcode: SpawnerList, Body: frames[1].Body[:len(frames[1].Body)-1]},
	} {
		s := New()
		if err := s.Apply(frames[0]); err != nil {
			t.Fatal(err)
		}
		before := append([]Spawner(nil), s.spawners...)
		if err := s.Apply(bad); err == nil {
			t.Fatal("accepted malformed/duplicate chunk")
		}
		if !reflect.DeepEqual(before, s.spawners) || s.spawnerFinal || len(s.spawnerIDs) != 100 {
			t.Fatal("rejection partially mutated state")
		}
		for _, valid := range frames[1:] {
			if err := s.Apply(valid); err != nil {
				t.Fatal("valid recovery rejected", err)
			}
		}
	}
	// Same-chunk duplicate must reject the whole chunk, even when its first row is new.
	body := append([]byte(nil), frames[1].Body...)
	copy(body[11:15], body[2:6])
	s := New()
	if s.Apply(wire.Frame{Opcode: SpawnerList, Body: body}) == nil || len(s.spawners) != 0 || len(s.spawnerIDs) != 0 {
		t.Fatal("duplicate row leaked into state")
	}
	// Bound enforcement must leave room to receive a final marker.
	for n := 0; n < 262144; n++ {
		id := uint32(n)
		s.spawners = append(s.spawners, Spawner{ID: id})
		s.spawnerIDs[id] = struct{}{}
	}
	overflow := make([]byte, 11)
	overflow[0], overflow[1] = 1, 1
	binary.LittleEndian.PutUint32(overflow[2:], 0xfffffffe)
	if s.Apply(wire.Frame{Opcode: SpawnerList, Body: overflow}) == nil || s.spawnerFinal || len(s.spawners) != 262144 {
		t.Fatal("oversized list changed state")
	}
	if err := s.Apply(wire.Frame{Opcode: SpawnerList, Body: []byte{1, 0}}); err != nil || s.spawnerIDs != nil {
		t.Fatal("bounded list cannot finalize")
	}
}

func FuzzPersistentChunkSequence(f *testing.F) {
	frames, saved := persistentFrames(f)
	for _, frame := range append(frames, saved) {
		f.Add(frame.Body)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		s := New()
		if err := s.Apply(frames[0]); err != nil {
			t.Fatal(err)
		}
		before := append([]Spawner(nil), s.spawners...)
		err := s.Apply(wire.Frame{Opcode: SpawnerList, Body: body})
		if err != nil && (!reflect.DeepEqual(before, s.spawners) || s.spawnerFinal || len(s.spawnerIDs) != 100) {
			t.Fatal("rejection mutated bootstrap")
		}
		if err == nil && s.spawnerFinal && s.spawnerIDs != nil {
			t.Fatal("final retained dedup index")
		}
	})
}
