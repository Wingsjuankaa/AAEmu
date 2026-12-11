package entity

import (
	"encoding/json"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const selfAreaFixtureLab = "spawner\n spawnerId 19\n spawnAreaType area\n spawnerType 100\n roamingArea 19\n points\n  point\n   pos ( x 0, y 0, z 1 )\n   zRot 0\n  point\n   pos ( x 4, y 0, z 1 )\n   zRot 0\n  point\n   pos ( x 0, y 4, z 1 )\n   zRot 0\n triInfos\n  triInfo\n   v1 ( x 0, y 0, z 1 )\n   v2 ( x 4, y 0, z 1 )\n   v3 ( x 0, y 4, z 1 )\n   areaRate 1\n"

func TestSelfRoamingWorldAreaBorrowsOriginalFrameWithoutQueryAllocationLab(t *testing.T) {
	scene := populationScene(t, selfAreaFixtureLab)
	before := scene.CanonicalSHA256()
	boundary, e := placement.NewSelfRoamingBoundaryLab(scene, 19)
	if e != nil {
		t.Fatal(e)
	}
	area, e := NewSelfRoamingWorldAreaLab(boundary, [2]float32{14336, 13312})
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		p    [3]float32
		want bool
	}{
		{[3]float32{14337, 13313, -1000}, true},
		{[3]float32{14338, 13314, 1000}, false}, // exact strict diagonal, independent Z
		{[3]float32{1, 1, 1}, false},            // do not apply the origin twice or omit it
		{[3]float32{14340, 13313, 1}, false},
	} {
		got, e := area.ContainsWorld(v.p)
		if e != nil || got != v.want {
			t.Fatal(v, got, e)
		}
	}
	var got bool
	var err error
	allocs := testing.AllocsPerRun(1000, func() { got, err = area.ContainsWorld([3]float32{14337, 13313, 1}) })
	if !got || err != nil || allocs != 0 || area.source != boundary || scene.CanonicalSHA256() != before {
		t.Fatal("query copied/mutated source or allocated", allocs, err)
	}
	if ok, e := area.ContainsWorld([3]float32{float32(math.NaN()), 0, 0}); ok || e == nil {
		t.Fatal("unknown query admitted")
	}
	if _, e := NewSelfRoamingWorldAreaLab(boundary, [2]float32{float32(math.Inf(1)), 0}); e == nil {
		t.Fatal("unknown frame admitted")
	}
	if _, e := NewSelfRoamingWorldAreaLab(nil, [2]float32{}); e == nil {
		t.Fatal("nil source admitted")
	}
}

func TestSelfRoamingOriginalCohortAuthenticatesMultiplicityAndSharesOneAreaLab(t *testing.T) {
	path, catPath := os.Getenv("ZONEGO_SELF_ROAMING_SOURCE"), os.Getenv("ZONEGO_GUARD_CATALOG")
	if path == "" && os.Getenv("ZONEGO_SOLO_ROAMING_INPUTS") != "" {
		data, e := os.ReadFile(os.Getenv("ZONEGO_SOLO_ROAMING_INPUTS"))
		if e != nil {
			t.Fatal(e)
		}
		var input struct {
			Files map[string]NavigationAsset `json:"files"`
		}
		if e := json.Unmarshal(data, &input); e != nil {
			t.Fatal(e)
		}
		if source := input.Files["placements"]; source.SHA256 == Original179SelfRoamingPlacementsSHA256Lab {
			path = source.Path
		}
	}
	if path == "" || catPath == "" {
		t.Skip("explicit original179 placements and catalog required")
	}
	cat, e := catalog.Load(catPath, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if e != nil {
		t.Fatal(e)
	}
	c, e := NewContent(cat)
	if e != nil {
		t.Fatal(e)
	}
	source := NavigationAsset{Path: path, SHA256: Original179SelfRoamingPlacementsSHA256Lab}
	scene, e := placement.Load(path, source.SHA256)
	if e != nil {
		t.Fatal(e)
	}
	p, ok := scene.Find(4905)
	if !ok {
		t.Fatal("original4905 missing")
	}
	births, _, reason, e := c.initialPlacement(scene, p, 1, 1)
	if e != nil || reason != "eligible" || len(births) != 5 {
		t.Fatal("original4905 count changed", len(births), reason, e)
	}
	origin := [2]float32{14336, 13312}
	areas, e := c.PrepareSelfRoamingAreaCohortLab(source, births, origin)
	if e != nil || len(areas) != 1 || areas[4905] == nil || areas[4905].Name() != "4905" {
		t.Fatal("original cohort rejected", e)
	}
	shared := areas[4905]
	samplers, e := c.PrepareSelfRoamingSamplersLab(source, births, origin, 179)
	if e != nil || len(samplers) != 1 || samplers[4905].Capacity() != 5 {
		t.Fatal("source sampler factory", e)
	}
	sampler := samplers[4905]
	var scratch [1]Spawn
	batch, lease, e := sampler.Sample(0, 0, scratch[:0])
	if e != nil {
		t.Fatal(e)
	}
	raw, area, e := sampler.SelfRoamingSourceForLeaseLab(lease)
	if e != nil || area != shared || raw != batch[0] {
		t.Fatal("source sampler lost raw provenance or shared boundary", e)
	}
	for _, mutate := range []func(*SampleLease){
		func(l *SampleLease) { l.Generation++ },
		func(l *SampleLease) { l.Unit.Triangle++ },
		func(l *SampleLease) { l.Unit.Anchor[2]++ },
	} {
		bad := lease
		mutate(&bad)
		if _, _, e := sampler.SelfRoamingSourceForLeaseLab(bad); e == nil {
			t.Fatal("forged source lease resolved")
		}
	}
	if e = sampler.Release(lease); e != nil {
		t.Fatal(e)
	}
	if _, _, e = sampler.SelfRoamingSourceForLeaseLab(lease); e == nil {
		t.Fatal("retired source lease resolved")
	}
	if got, e := c.PrepareSelfRoamingSamplersLab(source, append(append([]Spawn(nil), births...), births[0]), origin, 179); e == nil || got != nil {
		t.Fatal("sampler factory bypassed initial multiplicity")
	}
	for _, s := range births {
		area, e := c.PrepareSelfRoamingAreaLab(source, s, origin)
		if e != nil || area != shared {
			t.Fatal("area copied per birth", e)
		}
	}
	for _, count := range []int{1, 2, 4, 5} {
		got, e := c.PrepareSelfRoamingAreaCohortLab(source, births[:count], origin)
		if e != nil || len(got) != 1 || got[4905] != shared {
			t.Fatal("genuine subset lost sharing", count, e)
		}
	}
	for _, mutate := range []func([]Spawn) []Spawn{
		func(s []Spawn) []Spawn { return append(s, s[0]) },
		func(s []Spawn) []Spawn { s[1] = s[0]; return s },
		func(s []Spawn) []Spawn { s[1].SpawnerType++; return s },
		func(s []Spawn) []Spawn { s[1].Table++; return s },
		func(s []Spawn) []Spawn { s[1].X = math.Nextafter32(s[1].X, float32(math.Inf(1))); return s },
		func(s []Spawn) []Spawn { s[1].TemplateID++; return s },
		func(s []Spawn) []Spawn { s[1].Scale = 1; return s },
		func(s []Spawn) []Spawn { s[1].GroupID = 1; return s },
		func(s []Spawn) []Spawn { return nil },
	} {
		input := mutate(append([]Spawn(nil), births...))
		got, e := c.PrepareSelfRoamingAreaCohortLab(source, input, origin)
		if e == nil || got != nil || len(c.selfRoamingAreas.areas) != 1 || c.selfRoamingAreas.areas[4905] != shared {
			t.Fatal("invalid multiset published or changed source", e)
		}
	}
	bad := filepath.Join(t.TempDir(), "changed.g")
	if e := os.WriteFile(bad, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if got, e := c.PrepareSelfRoamingAreaCohortLab(NavigationAsset{Path: bad, SHA256: source.SHA256}, births, origin); e == nil || got != nil {
		t.Fatal("cached boundary trusted changed mounted source")
	}
}
