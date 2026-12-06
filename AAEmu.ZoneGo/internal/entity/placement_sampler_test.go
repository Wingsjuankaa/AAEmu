package entity

import (
	"math"
	"reflect"
	"testing"
)

func TestPlacementSamplerRetainsOccupancyAndChangesRosterSizeWithoutHistory(t *testing.T) {
	c := birthContent(t)
	scene := populationScene(t, birthGroupPoint(13, 13))
	s, reason, err := c.PlacementSampler(scene, 0, 179)
	if err != nil || reason != "eligible" {
		t.Fatal(reason, err)
	}
	buffer := make([]Spawn, 0, s.MaxChildren())
	_, first, err := s.Sample(0, 1, buffer)
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[int]bool{first.Unit.Requests: true}
	seen := map[uint8]bool{first.Unit.Member: true}
	for n := 2; n < 102; n++ {
		batch, lease, err := s.Sample(1, uint32(n), buffer)
		if err != nil {
			t.Fatal(err)
		}
		if len(batch) != lease.Unit.Requests || s.Occupancy() != 2 {
			t.Fatal(lease)
		}
		sizes[len(batch)] = true
		seen[lease.Unit.Member] = true
		if err = s.Release(lease); err != nil {
			t.Fatal(err)
		}
		if s.Occupancy() != 1 || s.memberCounts[first.Unit.Member] != 1 {
			t.Fatal("live sibling occupancy was lost")
		}
		if err = s.Release(lease); err == nil {
			t.Fatal("double release accepted")
		}
	}
	// One held member forces the other choices to share the remaining slot.
	if len(seen) < 2 || len(sizes) < 2 || len(s.leases) != 2 {
		t.Fatal(seen, sizes)
	}
	if err = s.Release(first); err != nil {
		t.Fatal(err)
	}
	if s.Occupancy() != 0 {
		t.Fatal("unit leaked")
	}
}

func TestSamplerAtomicErrorsAndStaleLeasesDoNotChangeRngOrCounts(t *testing.T) {
	c := birthContent(t)
	scene := populationScene(t, birthArea(2, 2))
	a, _, _ := c.PlacementSampler(scene, 0, 179)
	b, _, _ := c.PlacementSampler(scene, 0, 179)
	buffer := make([]Spawn, 0, a.MaxChildren())
	if _, _, err := a.Sample(-1, 1, buffer); err == nil {
		t.Fatal("invalid key")
	}
	if _, _, err := a.Sample(0, 1, nil); err == nil {
		t.Fatal("insufficient scratch")
	}
	x, lease, err := a.Sample(0, 1, buffer)
	if err != nil {
		t.Fatal(err)
	}
	y, other, err := b.Sample(0, 1, make([]Spawn, 0, b.MaxChildren()))
	if err != nil || !reflect.DeepEqual(x, y) || lease != other {
		t.Fatal("errors consumed RNG")
	}
	if _, _, err := a.Sample(0, 1, buffer); err == nil {
		t.Fatal("duplicate reservation")
	}
	bad := lease
	bad.Unit.Triangle++
	if a.Release(bad) == nil || a.Occupancy() != 1 {
		t.Fatal("forged lease changed occupancy")
	}
	a.Release(lease)
	_, fresh, err := a.Sample(0, 1, buffer)
	if err != nil {
		t.Fatal(err)
	}
	if a.Release(lease) == nil || a.Occupancy() != 1 || fresh.Generation != 2 {
		t.Fatal("old generation released current unit")
	}
	a.Release(fresh)
	for _, n := range a.triangleCounts {
		if n != 0 {
			t.Fatal("triangle occupancy leaked")
		}
	}
	a.leases[0].lease.Generation = math.MaxUint64
	if _, _, err := a.Sample(0, 1, buffer); err == nil {
		t.Fatal("generation wrapped")
	}
}
