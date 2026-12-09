package entity

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"os"
	"testing"
)

func qualifiedPairFixture(t *testing.T) aggro.WorldThreatFactsOwnerSnapshotLab {
	t.Helper()
	b, e := os.ReadFile("../wire/testdata/game-aggro-qualified-v1.json")
	if e != nil {
		t.Fatal(e)
	}
	var v struct {
		Body string `json:"snapshot_hex"`
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	raw, e := hex.DecodeString(v.Body)
	if e != nil {
		t.Fatal(e)
	}
	s, e := wire.DecodeWorldThreatSnapshot(raw)
	if e != nil {
		t.Fatal(e)
	}
	rows := make([]aggro.WorldThreatFactsRowLab, len(s.Rows))
	for i, r := range s.Rows {
		rows[i] = aggro.WorldThreatFactsRowLab{Source: aggro.WorldThreatFactsLifeKey{Token: r.Source.Token, Generation: 1, ID: r.Source.ID, Kind: uint8(r.Source.Kind)}, Damage: r.Damage, Heal: r.Heal, Direct: r.Direct}
	}
	return aggro.WorldThreatFactsOwnerSnapshotLab{WorldRevision: s.WorldRevision, Rows: rows, HasGameEvidence: true, HasNativeQualification: true, GameEvidence: s.GameEvidence}
}
func TestQualifiedDamagePairKeepsNativeHeadAndBirthOrder(t *testing.T) {
	s := qualifiedPairFixture(t)
	i, ok := qualifiedDamageHeadLab(s, aggro.WorldThreatFactsLifeKey{}, 7, 179)
	if !ok || i != 1 {
		t.Fatal("first native birth is not lowest ObjID", i, ok)
	}
	// Head100 versus candidate110 at the exact near ratio rounds to equality:
	// strict native comparison retains the old attention, not an ID tie-break.
	s.Rows[0].Damage = 100
	s.Rows[1].Damage = 110
	for _, base := range []int{8, 168} {
		binary.LittleEndian.PutUint32(s.GameEvidence[base+12:], 100)
		binary.LittleEndian.PutUint32(s.GameEvidence[base+16:], 100)
	}
	i, ok = qualifiedDamageHeadLab(s, s.Rows[0].Source, 7, 179)
	if !ok || i != 0 {
		t.Fatal("strict near hysteresis", i, ok)
	}
	s.Rows[1].Damage = 111
	i, ok = qualifiedDamageHeadLab(s, s.Rows[0].Source, 7, 179)
	if !ok || i != 1 {
		t.Fatal("first passing candidate promotes", i, ok)
	}
}
func TestQualifiedDamageUsesStoredMutationPoseAndRejectsUnknown(t *testing.T) {
	s := qualifiedPairFixture(t)
	s.Rows[0].Damage = 100
	s.Rows[1].Damage = 115
	for _, base := range []int{8, 168} {
		binary.LittleEndian.PutUint32(s.GameEvidence[base+12:], 100)
		binary.LittleEndian.PutUint32(s.GameEvidence[base+16:], 100)
	}
	// Row0's latest zero-input pose is30m; its stored nonzero-input pose is1m.
	// Current observation positions never enter this numerical selection path.
	i, ok := qualifiedDamageHeadLab(s, s.Rows[1].Source, 7, 179)
	if !ok || i != 1 {
		t.Fatal(i, ok)
	}
	s.Rows[0].Damage = 127
	for _, base := range []int{8, 168} {
		binary.LittleEndian.PutUint32(s.GameEvidence[base+12:], 127)
		binary.LittleEndian.PutUint32(s.GameEvidence[base+16:], 127)
	}
	i, ok = qualifiedDamageHeadLab(s, s.Rows[1].Source, 7, 179)
	if !ok || i != 0 {
		t.Fatal("near stored ratio differs from latest far pose", i, ok)
	}
	s.HasNativeQualification = false
	if _, ok = qualifiedDamageHeadLab(s, s.Rows[0].Source, 7, 179); ok {
		t.Fatal("legacy data guessed qualified")
	}
	s.HasNativeQualification = true
	s.GameEvidence[36] &^= 4
	if _, ok = qualifiedDamageHeadLab(s, s.Rows[0].Source, 7, 179); ok {
		t.Fatal("unknown native history accepted")
	}
	s.GameEvidence[36] |= 4
	if _, ok = qualifiedDamageHeadLab(s, s.Rows[0].Source, 8, 179); ok {
		t.Fatal("historical scope mismatch")
	}
	s.Rows = append(s.Rows, s.Rows[0])
	if _, ok = qualifiedDamageHeadLab(s, s.Rows[0].Source, 7, 179); ok {
		t.Fatal("unported larger suffix accepted")
	}
}
