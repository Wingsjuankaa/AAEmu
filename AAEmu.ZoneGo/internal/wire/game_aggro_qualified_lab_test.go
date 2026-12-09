package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestQualifiedGameEvidenceIndependentBytesAndContradictions(t *testing.T) {
	data, err := os.ReadFile("testdata/game-aggro-qualified-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Body string `json:"snapshot_hex"`
		SHA  string `json:"snapshot_sha256"`
	}
	if err = json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	b, err := hex.DecodeString(v.Body)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(b)
	if hex.EncodeToString(digest[:]) != v.SHA {
		t.Fatal("independent qualified vector hash")
	}
	s, err := DecodeWorldThreatSnapshot(b)
	if err != nil || !s.HasNativeQualification {
		t.Fatal("qualified envelope", err)
	}
	value, err := DecodeGameAggroEvidenceSlot(s.GameEvidence[:248], true)
	if err != nil || !value.NativeIdentityDamage || !value.UnmodifiedDamageHistory || !value.Creation.UnmodifiedDamageInput {
		t.Fatal("explicit proof", err)
	}
	encoded, err := EncodeWorldThreatSnapshot(s)
	if err != nil || !bytes.Equal(encoded, b) {
		t.Fatal("independent exact re-encoding", err)
	}
	for _, change := range []struct {
		offset int
		value  byte
	}{{7, '2'}, {208, 5}, {160, 11}, {296, 3}} {
		bad := append([]byte(nil), b...)
		bad[change.offset] = change.value
		if _, err = DecodeWorldThreatSnapshot(bad); err == nil {
			t.Fatalf("accepted qualification contradiction at%d", change.offset)
		}
	}
	s.HasGameEvidence = false
	if _, err = EncodeWorldThreatSnapshot(s); err == nil {
		t.Fatal("qualification without evidence")
	}
}
