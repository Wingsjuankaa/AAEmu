package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"math"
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
