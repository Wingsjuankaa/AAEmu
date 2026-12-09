package aggro

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestWorldThreatFactsEvidenceOwnershipReplayAndPurge(t *testing.T) {
	table := factsTable(t, 2, 2, 4)
	owner, a, b := factsKey(100, 1), factsKey(10, 0), factsKey(11, 0)
	s := factsSnapshot(owner, 1, 37, 0, WorldThreatFactsRowLab{Source: a, Damage: 7}, WorldThreatFactsRowLab{Source: b, Damage: 5})
	s.HasGameEvidence = true
	s.GameEvidence = make([]byte, 2*WorldThreatFactsGameEvidenceBytesLab)
	s.GameEvidence[0] = 1
	s.GameEvidence[248] = 2
	canonical := sha256.Sum256([]byte("canonical evidence frame"))
	if _, replay, err := table.ApplySnapshot(s, canonical); err != nil || replay {
		t.Fatal(err, replay)
	}
	s.GameEvidence[0] = 3
	got, err := table.Snapshot(owner)
	if err != nil || !got.HasGameEvidence || got.GameEvidence[0] != 1 {
		t.Fatal("retained metadata aliases input", err)
	}
	got.GameEvidence[0] = 4
	again, _ := table.Snapshot(owner)
	if again.GameEvidence[0] != 1 {
		t.Fatal("snapshot exposes retained buffer")
	}
	if _, _, err = table.ApplySnapshot(s, canonical); err == nil {
		t.Fatal("changed metadata replayed with same supplied digest")
	}
	s.GameEvidence[0] = 1
	if _, replay, err := table.ApplySnapshot(s, canonical); err != nil || !replay {
		t.Fatal("exact replay", err, replay)
	}
	bad := s
	bad.Sequence = 2
	bad.WorldRevision = 38
	bad.PreviousRevision = 37
	bad.Baseline = false
	bad.GameEvidence = bad.GameEvidence[:247]
	if _, _, err = table.ApplySnapshot(bad, canonical); err == nil {
		t.Fatal("accepted misaligned evidence")
	}
	current, _ := table.Snapshot(owner)
	if current.WorldRevision != 37 || !bytes.Equal(current.GameEvidence, s.GameEvidence) {
		t.Fatal("invalid update partially mutated state")
	}
	if _, err = table.RemoveLife(a); err != nil {
		t.Fatal(err)
	}
	current, _ = table.Snapshot(owner)
	if len(current.Rows) != 1 || current.Rows[0].Source != b || len(current.GameEvidence) != 248 || current.GameEvidence[0] != 2 || !current.OperationallyPruned {
		t.Fatal("source purge lost evidence alignment")
	}
	if _, err = table.RemoveLife(b); err != nil {
		t.Fatal(err)
	}
	current, _ = table.Snapshot(owner)
	if len(current.Rows) != 0 || len(current.GameEvidence) != 0 || !current.HasGameEvidence {
		t.Fatal("known empty differs from unknown metadata")
	}
	if _, err = table.RemoveLife(owner); err != nil {
		t.Fatal(err)
	}
	if table.Summary().Owners != 0 || table.Summary().Relations != 0 || table.Summary().Lives != 0 {
		t.Fatal("retirement did not drain")
	}
}
