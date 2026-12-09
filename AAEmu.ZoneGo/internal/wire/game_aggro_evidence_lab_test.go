package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func gameEvidenceGolden(t *testing.T) ([]byte, []byte) {
	t.Helper()
	b, err := os.ReadFile("testdata/game-aggro-evidence-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Snapshot string `json:"snapshot_hex"`
		Metadata string `json:"metadata_hex"`
		SHA      string `json:"snapshot_sha256"`
	}
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	frame, err := hex.DecodeString(v.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := hex.DecodeString(v.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(frame)
	if hex.EncodeToString(digest[:]) != v.SHA {
		t.Fatal("independent vector digest")
	}
	return frame, metadata
}
func TestGameAggroEvidenceIndependentPythonBytes(t *testing.T) {
	b, metadata := gameEvidenceGolden(t)
	s, err := DecodeWorldThreatSnapshot(b)
	if err != nil || !s.HasGameEvidence || !bytes.Equal(s.GameEvidence, metadata) {
		t.Fatal("decode", err)
	}
	v, err := DecodeGameAggroEvidenceSlot(s.GameEvidence[:248])
	if err != nil {
		t.Fatal(err)
	}
	if v.CaptureID != 42 || v.Creation.Sequence != 4 || v.Latest.Sequence != 9 || v.LastNonzero.Sequence != 4 || v.Creation.InputAmount != 7 || v.Creation.AppliedAmount != 8 ||
		math.Float32bits(v.Creation.OwnerPose.Position[0]) != 0x80000000 || v.Latest.SourcePose.Position[0] != 30 {
		t.Fatal("mutation-time semantics", v)
	}
	out, err := EncodeWorldThreatSnapshot(s)
	if err != nil || !bytes.Equal(out, b) {
		t.Fatal("exact Python encode", err)
	}
	b[172] ^= 1
	if !bytes.Equal(s.GameEvidence, metadata) {
		t.Fatal("decoded metadata aliases input")
	}
}
func TestGameAggroEvidenceRejectsAmbiguousHistory(t *testing.T) {
	b, _ := gameEvidenceGolden(t)
	badLast := append([]byte(nil), b...)
	binary.LittleEndian.PutUint64(badLast[340:], 9)
	if _, err := DecodeWorldThreatSnapshot(badLast); err == nil {
		t.Fatal("latest zero and nonzero witness share a conflicting sequence")
	}
	for _, offset := range []int{172, 190, 200, 204, 212, 352, 480} {
		bad := append([]byte(nil), b...)
		bad[offset] ^= 1
		if _, err := DecodeWorldThreatSnapshot(bad); err == nil {
			t.Fatalf("accepted corruption at %d", offset)
		}
	}
	for _, offset := range []int{224, 228, 232} {
		bad := append([]byte(nil), b...)
		bad[offset] = 0
		bad[offset+1] = 0
		bad[offset+2] = 0xc0
		bad[offset+3] = 0x7f
		if _, err := DecodeWorldThreatSnapshot(bad); err == nil {
			t.Fatal("nonfinite known pose")
		}
	}
	if _, err := DecodeWorldThreatSnapshot(append(b, 0)); err == nil {
		t.Fatal("trailing byte")
	}
}
func TestGameAggroEvidenceUnknownBoundedAndLegacy(t *testing.T) {
	s := factsWireSnapshot()
	legacy, err := EncodeWorldThreatSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(legacy[:8], worldThreatSnapshotMagic[:]) || len(legacy) != 172 {
		t.Fatal("legacy framing changed")
	}
	s.HasGameEvidence = true
	s.GameEvidence = make([]byte, 248)
	encoded, err := EncodeWorldThreatSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := DecodeGameAggroEvidenceSlot(s.GameEvidence)
	if err != nil || unknown.CaptureID != 0 {
		t.Fatal("unknown is not native defaults", err)
	}
	decoded, err := DecodeWorldThreatSnapshot(encoded)
	if err != nil || !decoded.HasGameEvidence {
		t.Fatal(err)
	}
	s.Owner = factsWireLife(9999, 10000, GoActorNPC)
	s.Rows = make([]WorldThreatRow, 128)
	s.GameEvidence = make([]byte, 128*248)
	for i := range s.Rows {
		s.Rows[i] = WorldThreatRow{Source: factsWireLife(uint64(1000+i), uint32(10+i), GoActorCharacter), Damage: 1}
	}
	encoded, err = EncodeWorldThreatSnapshot(s)
	if err != nil || len(encoded) != WorldThreatFactsMaxEvidenceSnapshotBytes {
		t.Fatal("bounded maximum", len(encoded), err)
	}
	if _, err = DecodeWorldThreatSnapshot(encoded); err != nil {
		t.Fatal(err)
	}
	s.HasGameEvidence = false
	if _, err = EncodeWorldThreatSnapshot(s); err == nil {
		t.Fatal("silently dropped metadata")
	}
}
