package entity

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func birthContent(t *testing.T) *Content {
	t.Helper()
	raw, err := os.ReadFile("testdata/birth.zgpack")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	pack, err := catalog.Load("testdata/birth.zgpack", hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewContent(pack)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func birthArea(id, template int) string {
	return fmt.Sprintf("spawner\n    spawnerId %d\n    spawnAreaType area\n    spawnerType %d\n    points\n        point\n            pos ( x 0, y 0, z 10 )\n            zRot 0\n    triInfos\n        triInfo\n            v1 ( x 0, y 0, z 10 )\n            v2 ( x 4, y 0, z 18 )\n            v3 ( x 0, y 4, z 22 )\n            areaRate 0.75\n        triInfo\n            v1 ( x 10, y 0, z 30 )\n            v2 ( x 14, y 0, z 38 )\n            v3 ( x 10, y 4, z 42 )\n            areaRate 0.25\n", id, template)
}
func birthGroupPoint(id, template int) string {
	return fmt.Sprintf("spawner\n    spawnerId %d\n    spawnAreaType point\n    spawnerType %d\n    points\n        point\n            pos ( x 100, y 200, z 300 )\n            zRot 1.5707963267948966\n", id, template)
}
func TestInitialBirthCoversPopulationUnitsAreasGroupsAndEveryExclusion(t *testing.T) {
	c := birthContent(t)
	sceneText := pointPlacement(1, 1) + birthArea(2, 2) + birthGroupPoint(3, 3)
	for _, id := range []int{4, 5, 6, 7, 8, 9, 12} {
		sceneText += birthGroupPoint(id, id)
	}
	sceneText += strings.ReplaceAll(strings.ReplaceAll(birthArea(10, 10), "areaRate 0.75", "areaRate 0"), "areaRate 0.25", "areaRate 0")
	scene := populationScene(t, sceneText)
	p, err := c.PlanInitialPopulation(scene, 179)
	if err != nil {
		t.Fatal(err)
	}
	if p.Summary.Eligible != 3 || p.Summary.Excluded != 8 || p.Summary.Actors != 16 || p.Summary.PopulationUnits != 12 || p.Summary.GroupInstances != 2 || len(p.Spawns) != 16 || len(p.Units) != 12 {
		t.Fatal(p.Summary)
	}
	for _, reason := range []string{"activation_signal_pending", "timed_lifecycle_pending", "group_leader_contract_pending", "group_npc_dependency_pending", "invalid_member_weight", "invalid_population_field", "invalid_member_weight_sum", "invalid_triangle_rate_sum"} {
		if p.Summary.Reasons[reason] != 1 {
			t.Fatal("exclusion lost", reason, p.Summary.Reasons)
		}
	}
	counts := map[uint8]int{}
	for _, u := range p.Units {
		if u.SpawnerID == 2 {
			counts[u.Member]++
			w := u.Barycentric
			if u.Point != 0 || u.Triangle > 1 || !u.Area || w[0] < 0 || w[1] < 0 || w[2] < 0 || math.Abs(float64(w[0]+w[1]+w[2]-1)) > 1e-6 {
				t.Fatal("triangle sample", u)
			}
			if math.Abs(float64(u.Anchor[2]-(10+2*u.Anchor[0]+3*u.Anchor[1]))) > 1e-4 {
				t.Fatal("sample left analytic source plane", u)
			}
			if u.Heading < 0 || u.Heading >= 2*math.Pi {
				t.Fatal("heading", u)
			}
		}
		if u.GroupType != 0 {
			if u.GroupType != 90 || u.GroupID < 1 || u.GroupID > 2 || u.MoveLeader != 2 || u.Requests != 3 || u.Anchor != [3]float32{100, 200, 300} {
				t.Fatal("group unit", u)
			}
			want := [3][3]float32{{106, 196, 290}, {104, 198, 294}, {100, 200, 300}}
			for child := 0; child < 3; child++ {
				s := p.Spawns[u.FirstRequest+child]
				if s.GroupMember != uint8(child) || s.GroupID != u.GroupID || s.GroupType != 90 {
					t.Fatal("group binding", s)
				}
				for axis, v := range []float32{s.X, s.Y, s.Z} {
					if math.Abs(float64(v-want[child][axis])) > 1e-4 {
						t.Fatal("formation anchored to wrong leader", s)
					}
				}
			}
		}
		for i := 0; i < u.Requests; i++ {
			s := p.Spawns[u.FirstRequest+i]
			if s.Member != u.Member || s.Part != u.Point || s.Table != u.Triangle {
				t.Fatal("wire bucket identity", s, u)
			}
			if err := c.ValidateSpawn(s); err != nil {
				t.Fatal(err)
			}
		}
	}
	if counts[0] != 5 || counts[1] != 2 {
		t.Fatal("native deficit balancing was replaced with independent draws", counts)
	}
	if again, err := c.PlanInitialPopulation(scene, 179); err != nil || !reflect.DeepEqual(p, again) {
		t.Fatal("birth replay changed", err)
	}
	p.Spawns[0].X = 999
	p.Units[0].Anchor[0] = 999
	if again, _ := c.PlanInitialPopulation(scene, 179); again.Spawns[0].X == 999 || again.Units[0].Anchor[0] == 999 {
		t.Fatal("mutable plan aliases shared source")
	}
	if _, err := c.PlanInitialPopulation(populationScene(t, birthGroupPoint(11, 11)), 0); err == nil {
		t.Fatal("oversized population was truncated instead of rejected")
	}
}
func TestGroupViewPreservesFlagsTensionOrderAndHasNoMutableAliases(t *testing.T) {
	c := birthContent(t)
	g, err := c.Group(90)
	if err != nil {
		t.Fatal(err)
	}
	if g.Count() != 3 || g.AggroRule != 2 || !g.EnableRespawn {
		t.Fatal(g)
	}
	m, err := g.Member(1)
	if err != nil || m.ID != 2 || m.NPCID != 701 || !m.Leader || m.MoveLeader || m.Tension != 2 || m.Offset != [3]float32{3, 4, 7} {
		t.Fatal(m, err)
	}
	m.Offset[0] = 999
	if original, _ := g.Member(1); original.Offset[0] == 999 {
		t.Fatal("mutable roster alias")
	}
	if _, err := g.Member(3); err == nil {
		t.Fatal("invented group member")
	}
}
func TestCoincidentFormationOffsetsDoNotMoveTheAnchor(t *testing.T) {
	anchor := [3]float32{16777216, 16777216, 16777216}
	offset := [3]float32{1, 2, 1}
	if got := rotateBirthFormation(anchor, 1.5, offset, offset); got != anchor {
		t.Fatal("subtract member offsets before adding the world anchor", got)
	}
}
func birthSnapshot(t *testing.T, s Spawn, id uint32) []byte {
	t.Helper()
	body := snapshotForAmbient(t)
	binary.LittleEndian.PutUint32(body, s.SpawnerID)
	body[4] = s.Member
	body[5] = s.Part
	binary.LittleEndian.PutUint16(body[6:], s.Table)
	marker := []byte{0xc3, 0xd2, 0xe1, 0xf0}
	if bytes.Count(body, marker) != 1 {
		t.Fatal("template sentinel moved")
	}
	at := bytes.Index(body, marker)
	binary.LittleEndian.PutUint32(body[at:], s.TemplateID)
	identityAt := 35 + 2 + int(binary.LittleEndian.Uint16(body[35:])) + 4
	for _, at := range []int{32, identityAt} {
		body[at] = byte(id)
		body[at+1] = byte(id >> 8)
		body[at+2] = byte(id >> 16)
	}
	tail := len(body) - 9
	binary.LittleEndian.PutUint32(body[tail:], s.GroupType)
	binary.LittleEndian.PutUint32(body[tail+4:], s.GroupID)
	body[tail+8] = s.GroupMember
	return body
}
func TestGroupSnapshotsResolveOutOfOrderWithinOneNativeBucket(t *testing.T) {
	c := birthContent(t)
	p, err := c.PlanInitialPopulation(populationScene(t, birthGroupPoint(3, 3)), 179)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(c, p.Spawns)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := r.Start()
	if err != nil || len(r.pending) != 1 || len(frames) != 6 {
		t.Fatal("group collapsed or invented header indices", err)
	}
	for _, slot := range []int{5, 0, 3, 1, 4} {
		body := birthSnapshot(t, p.Spawns[slot], uint32(1000+slot))
		if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: body}); err != nil || r.LastResolvedSlot() != slot {
			t.Fatal("group response matched another occurrence", slot, err)
		}
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: frames[2].Body}); err != nil || r.LastResolvedSlot() != 2 {
		t.Fatal("group rejection matched another child", err)
	}
	if s := r.Summary(); s.Pending != 0 || s.Created != 5 || s.Rejected != 1 {
		t.Fatal(s)
	}
	if _, err := r.RetireLabActors(); err != nil || r.Summary().Live != 0 {
		t.Fatal("group retirement", err)
	}
	bad := p.Spawns[0]
	bad.GroupType = 91
	if err := c.ValidateSpawn(bad); err == nil {
		t.Fatal("group template differs from spawner descriptor")
	}
	bad = p.Spawns[0]
	bad.GroupMember = 1
	if err := c.ValidateSpawn(bad); err == nil {
		t.Fatal("wrong NPC for roster member")
	}
}
