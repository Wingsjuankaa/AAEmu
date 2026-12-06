package entity

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

func fixtures(t testing.TB) map[string][]byte {
	t.Helper()
	b, err := os.ReadFile("testdata/entity-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Fixtures []struct {
			Name string
			Body string `json:"body_hex"`
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range doc.Fixtures {
		b, err := hex.DecodeString(f.Body)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = b
	}
	return out
}
func TestProductionNPCSnapshots(t *testing.T) {
	for name, b := range fixtures(t) {
		if !strings.HasPrefix(name, "npc-appearance-") {
			continue
		}
		n, err := DecodeNPC(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if n.ID != 0x112233 || n.TemplateID != 0xf0e1d2c3 || n.SpawnerID != 100200 || n.Member != 2 || n.Part != 3 || n.Table != 0x4567 {
			t.Fatalf("identity: %+v", n)
		}
		if n.Name != "NPC ñ" || n.WorldID != -1 || n.RegionID != -2 || n.Scale != 1.25 || n.ModelID != 0x88776655 || n.Level != 55 || n.HP != 1234500 || n.MP != 678900 {
			t.Fatalf("authoritative fields: %+v", n)
		}
		if n.Creator.Type != 0 || n.Creator.CharacterID != 0xfedcba9876543210 || n.Creator.Value != 0x0123456789abcdef || !n.DespawnOnCreatorDeath || n.UseSummonerAggro || n.LifeTime != 4.5 {
			t.Fatal("spawn context")
		}
		if n.Position.X != -123.25 || n.Position.Y != 456.5 || math.Abs(float64(n.Position.Z)-78.125) > 0.001 {
			t.Fatalf("position %+v", n.Position)
		}
		if n.Slots != [4]int8{-1, -1, -1, -1} || n.OverrideLevel != 0 || n.OverrideHeir != 0 {
			t.Fatal("slot/level semantics")
		}
		if n.GroupType != 3 || n.GroupID != 0xabcdef12 || n.GroupMember != 4 || n.SpawnEffect != 0.75 {
			t.Fatal("trailing metadata")
		}
		ext := byte(name[len(name)-1] - '0')
		if n.Appearance.Type != ext {
			t.Fatal("appearance discriminator")
		}
		if ext >= 1 && (n.Appearance.Colors[0] != 0xf1e2d3c4 || n.Appearance.Widths[0] != 0.25) {
			t.Fatal("hair appearance")
		}
		if ext >= 2 && (n.Appearance.BodyMaps[0] != 0x12345678 || n.Appearance.BodyWeight != 1.5) {
			t.Fatal("body appearance")
		}
		if ext == 3 && (n.Appearance.Face == nil || len(n.Appearance.Face.Modifiers) != 128) {
			t.Fatal("face appearance")
		}
	}
}
func TestAmbientAnnouncementMatchesProductionParserFixture(t *testing.T) {
	s := Spawn{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 8172, X: 1387.93, Y: 1768.73, Z: 126.146, Heading: -3.03687, Scale: 1.25}
	f, err := s.AmbientFrame()
	if err != nil {
		t.Fatal(err)
	}
	if f.Opcode != 2 || !bytes.Equal(f.Body, fixtures(t)["ambient-spawn-production-parser-accepted"]) {
		t.Fatal("ambient wire drift")
	}
	s.Scale = float32(math.NaN())
	if _, err := s.AmbientFrame(); err == nil {
		t.Fatal("NaN announcement")
	}
	s.Scale = 1
	s.SpawnerID = 0
	if _, err := s.AmbientFrame(); err == nil {
		t.Fatal("invented placement identity")
	}
}
func TestNPCTruncationAndUnknownSpawnReason(t *testing.T) {
	b := fixtures(t)["npc-appearance-3"]
	for n := 0; n < len(b); n++ {
		if _, err := DecodeNPC(b[:n]); err == nil {
			t.Fatalf("truncation %d", n)
		}
	}
	bad := append([]byte(nil), b...)
	bad[31] = 7
	if _, err := DecodeNPC(bad); err == nil {
		t.Fatal("unknown spawn reason")
	}
	if _, err := DecodeNPC(append(append([]byte(nil), b...), 0)); err == nil {
		t.Fatal("surplus bytes")
	}
}

func TestNPCSnapshotPreservesUninterpretedScaleAndLifetimeValues(t *testing.T) {
	b := fixtures(t)["npc-appearance-0"]
	n, err := DecodeNPC(b)
	if err != nil {
		t.Fatal(err)
	}
	positionAt := bytes.Index(b, n.Position.Raw[:])
	if positionAt < 0 {
		t.Fatal("position marker")
	}
	binary.LittleEndian.PutUint32(b[27:], math.Float32bits(-1))
	binary.LittleEndian.PutUint32(b[positionAt+11:], 0)
	n, err = DecodeNPC(b)
	if err != nil || n.Scale != 0 || n.LifeTime != -1 {
		t.Fatalf("wire scalars were constrained without a domain contract: %v %+v", err, n)
	}
}
func FuzzNPCSnapshot(f *testing.F) {
	for name, b := range fixtures(f) {
		if name != "ambient-spawn-production-parser-accepted" {
			f.Add(b)
		}
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		n, err := DecodeNPC(b)
		if err != nil {
			return
		}
		if n.ID == 0 || n.TemplateID == 0 || len(n.Equipment) > 34 {
			t.Fatal("invalid accepted NPC")
		}
	})
}
