package geometry

import (
	"math"
	"testing"
)

func TestAreaSweepEntitySortAndCacheNativeTiesLab(t *testing.T) {
	e := []AreaSweepEntityBoundsIEEELab{{1, Vec3{}, Vec3{1, 2, 10}}, {2, Vec3{}, Vec3{3, 4, 10}}, {3, Vec3{}, Vec3{5, 6, 10}}}
	for _, want := range [][3]uint64{{2, 1, 3}, {1, 2, 3}} {
		seed, ok, err := SortAreaSweepEntityRosterIEEELab(e)
		if err != nil || !ok || [3]uint64{e[0].Identity, e[1].Identity, e[2].Identity} != want || seed != e[2].High {
			t.Fatal(e, seed, ok, err)
		}
	}
	for i, z := range []float32{3, 10, 2} {
		e[i].High.Z = z
	}
	if _, _, err := SortAreaSweepEntityRosterIEEELab(e); err != nil || e[0].High.Z != 10 || e[1].High.Z != 3 || e[2].High.Z != 2 {
		t.Fatal(e, err)
	}
	one := []AreaSweepEntityBoundsIEEELab{{4, Vec3{1, 2, 3}, Vec3{4, 5, 6}}}
	if seed, ok, err := SortAreaSweepEntityRosterIEEELab(one); err != nil || !ok || seed != (Vec3{4, 5, 6}) {
		t.Fatal(seed, ok, err)
	}
	if _, ok, err := SortAreaSweepEntityRosterIEEELab(nil); err != nil || ok {
		t.Fatal(ok, err)
	}
}

func TestAreaSweepEntityPruneDiagonalAndInvalidInputsLab(t *testing.T) {
	e := AreaSweepEntityBoundsIEEELab{Identity: 1, Low: Vec3{0, 0, 3}, High: Vec3{0, 0, 4}}
	if skip, err := SkipAreaSweepEntityIEEELab(e, Vec3{0, 0, 4}); err != nil || skip {
		t.Fatal("JA equality pruned", skip, err)
	}
	if skip, err := SkipAreaSweepEntityIEEELab(e, Vec3{0, 0, 5}); err != nil || !skip {
		t.Fatal(skip, err)
	}
	e.Low = e.High
	if skip, err := SkipAreaSweepEntityIEEELab(e, Vec3{0, 0, 5}); err != nil || skip {
		t.Fatal("cancelled zero diagonal", skip, err)
	}
	e.Low = Vec3{}
	e.High = Vec3{0, 0, 1e-30}
	if skip, err := SkipAreaSweepEntityIEEELab(e, Vec3{0, 0, 2e-30}); err != nil || skip {
		t.Fatal("cancelled underflowed diagonal", skip, err)
	}
	e.Low = Vec3{-math.MaxFloat32, 0, 0}
	e.High = Vec3{math.MaxFloat32, 0, 1}
	if _, err := SkipAreaSweepEntityIEEELab(e, Vec3{}); err == nil {
		t.Fatal("non-finite executed subtraction treated as miss")
	}
	bad := []AreaSweepEntityBoundsIEEELab{{Identity: 1}, {Identity: 2}, {Identity: 3, High: Vec3{0, 0, float32(math.NaN())}}}
	if _, _, err := SortAreaSweepEntityRosterIEEELab(bad); err == nil || bad[0].Identity != 1 || bad[1].Identity != 2 || bad[2].Identity != 3 {
		t.Fatal("invalid roster partially permuted", bad, err)
	}
}

func TestAreaSweepEntityOrderFeedsWorldWinnerAndPointLab(t *testing.T) {
	// REA-043 synthetic consumer control. This is a roster/pair projection,
	// not a claim that these contacts were produced by a Native World scene.
	roster := []AreaSweepEntityBoundsIEEELab{{1, Vec3{0, 0, 9}, Vec3{0, 0, 10}}, {2, Vec3{0, 0, 9}, Vec3{0, 0, 10}}, {3, Vec3{0, 0, 5}, Vec3{0, 0, 6}}}
	for pass, want := range [][]uint64{{2, 1}, {1, 2, 3}} {
		seed, ok, err := SortAreaSweepEntityRosterIEEELab(roster)
		if err != nil || !ok {
			t.Fatal(err)
		}
		state, err := InitialAreaSweepWorldRetainedIEEELab(seed)
		if err != nil {
			t.Fatal(err)
		}
		var visited []uint64
		for _, e := range roster {
			skip, err := SkipAreaSweepEntityIEEELab(e, state.Point)
			if err != nil {
				t.Fatal(err)
			}
			if skip {
				continue
			}
			visited = append(visited, e.Identity)
			pair := AreaSweepPairWorldResultIEEELab{HasContact: true, Travel64: 10, Point: Vec3{0, 0, 5}}
			if e.Identity == 2 {
				pair.Point.Z = 7
			}
			if e.Identity == 3 {
				pair.Travel64 = 9
				pair.Point.Z = 6
			}
			state, _, err = ReduceAreaSweepWorldPairIEEELab(state, pair)
			if err != nil {
				t.Fatal(err)
			}
		}
		if len(visited) != len(want) {
			t.Fatal(pass, visited, want)
		}
		for i := range want {
			if visited[i] != want[i] {
				t.Fatal(pass, visited, want)
			}
		}
		if pass == 0 && (state.Distance64 != 10 || state.Point.Z != 7) {
			t.Fatal(state)
		}
		if pass == 1 && (state.Distance64 != 9 || state.Point.Z != 6) {
			t.Fatal(state)
		}
	}
	// A skip is continue, not break: the following degenerate entity passes.
	point := Vec3{0, 0, 5}
	skipped := AreaSweepEntityBoundsIEEELab{Low: Vec3{0, 0, 3}, High: Vec3{0, 0, 4}}
	for i, e := range []AreaSweepEntityBoundsIEEELab{skipped, {Low: skipped.High, High: skipped.High}} {
		got, err := SkipAreaSweepEntityIEEELab(e, point)
		if err != nil || got != (i == 0) {
			t.Fatal(i, got, err)
		}
	}
}
