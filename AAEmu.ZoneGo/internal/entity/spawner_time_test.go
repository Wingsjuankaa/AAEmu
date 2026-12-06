package entity

import (
	"math"
	"testing"
)

func TestSpawnerTimeNativeWindowAndRetirementBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name           string
		window         SpawnerTime
		previous, hour float32
		open, destroy  bool
	}{
		{"day before", SpawnerTime{Start: 6, End: 18, Destroy: 19}, 5, 5.99, false, false},
		{"day start", SpawnerTime{Start: 6, End: 18, Destroy: 19}, 5, 6, true, false},
		{"end only stops births", SpawnerTime{Start: 6, End: 18, Destroy: 19}, 17, 18, false, false},
		{"destroy equality deferred", SpawnerTime{Start: 6, End: 18, Destroy: 19}, 18, 19, false, false},
		{"destroy leaving boundary", SpawnerTime{Start: 6, End: 18, Destroy: 19}, 19, 19.01, false, true},
		{"night at midnight", SpawnerTime{Start: 18, End: 6, Destroy: 6.1}, 23.99, 0, true, false},
		{"night before start", SpawnerTime{Start: 18, End: 6, Destroy: 6.1}, 17, 17.99, false, false},
		{"night end", SpawnerTime{Start: 18, End: 6, Destroy: 6.1}, 5.9, 6, false, false},
		{"night destroy", SpawnerTime{Start: 18, End: 6, Destroy: 6.1}, 6.1, 6.2, false, true},
		{"equal bounds all day", SpawnerTime{Start: 10, End: 10}, 9, 10, true, false},
		{"zero bounds at zero", SpawnerTime{}, 23.9, 0, true, false},
		{"literal 24 is not normalized", SpawnerTime{}, 23, 24, false, false},
		{"source start 24", SpawnerTime{Start: 24, End: 6}, 23, 0, true, false},
		{"destroy24 at midnight", SpawnerTime{Destroy: 24}, 23, 0, true, false},
		{"destroy24 after midnight", SpawnerTime{Destroy: 24}, 0, 0.01, true, true},
		{"same sample no repeat", SpawnerTime{Destroy: 10}, 10.01, 10.01, true, false},
		{"threshold disabled", SpawnerTime{Destroy: 0.001}, 0, 0.002, true, false},
		{"threshold above enabled", SpawnerTime{Destroy: math.Nextafter32(0.001, 1)}, 0, 0.002, true, true},
		{"small rewind no wrap", SpawnerTime{Destroy: 5}, 5.05, 5, true, false},
		{"native rewind threshold", SpawnerTime{Destroy: 10}, 10.2, 10.05, true, true},
		{"native float32 wrap cancellation", SpawnerTime{Start: math.Float32frombits(96), End: math.SmallestNonzeroFloat32}, 0, 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := tc.window.Evaluate(tc.previous, tc.hour)
			if err != nil || d != (TimeDecision{tc.open, tc.destroy}) {
				t.Fatal(d, err)
			}
		})
	}
}

func TestSpawnerTimeInvalidSamplesDoNotProduceActions(t *testing.T) {
	for _, bad := range []float32{-1, 24.001, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		for i := 0; i < 5; i++ {
			v := [5]float32{6, 18, 19, 17, 20}
			v[i] = bad
			d, err := (SpawnerTime{Start: v[0], End: v[1], Destroy: v[2]}).Evaluate(v[3], v[4])
			if err != ErrSpawnerTime || d != (TimeDecision{}) {
				t.Fatal(i, bad, d, err)
			}
		}
	}
}

func TestSpawnerTimeCatalogViewDoesNotActivateOrMutateContent(t *testing.T) {
	c := birthContent(t)
	active, err := c.SpawnerTime(1)
	if err != nil || active != (SpawnerTime{InitiallyActive: true}) {
		t.Fatal(active, err)
	}
	inactive, err := c.SpawnerTime(4)
	if err != nil || inactive.InitiallyActive {
		t.Fatal(inactive, err)
	}
	d, err := inactive.Evaluate(1, 2)
	if err != nil || !d.SpawnWindowOpen {
		t.Fatal("activation must remain a separate gate", d, err)
	}
	timed, err := c.SpawnerTime(5)
	if err != nil || timed.Start != 10 || timed.End != 0 {
		t.Fatal(timed, err)
	}
	timed.Start = 23
	again, _ := c.SpawnerTime(5)
	if again.Start != 10 {
		t.Fatal("catalog aliased mutable view")
	}
	if _, err = c.SpawnerTime(999); err != ErrSpawnerTime {
		t.Fatal(err)
	}
	var decision TimeDecision
	var evaluationError error
	if n := testing.AllocsPerRun(100, func() { decision, evaluationError = active.Evaluate(23, 0) }); n != 0 || evaluationError != nil || !decision.SpawnWindowOpen {
		t.Fatal("per-tick allocation or invalid decision", n, decision, evaluationError)
	}
}

func FuzzSpawnerTime(f *testing.F) {
	for _, v := range [][5]float32{{18, 6, 6.1, 23.9, 0}, {0, 0, 0, 0, 0}, {6, 18, 19, 19, 19.01}, {24, 6, 24, 0, 0.1}} {
		f.Add(math.Float32bits(v[0]), math.Float32bits(v[1]), math.Float32bits(v[2]), math.Float32bits(v[3]), math.Float32bits(v[4]))
	}
	f.Fuzz(func(t *testing.T, a, b, c, d, e uint32) {
		v := [5]float32{math.Float32frombits(a), math.Float32frombits(b), math.Float32frombits(c), math.Float32frombits(d), math.Float32frombits(e)}
		result, err := (SpawnerTime{Start: v[0], End: v[1], Destroy: v[2]}).Evaluate(v[3], v[4])
		valid := true
		for _, h := range v {
			valid = valid && gameHour(h)
		}
		if !valid {
			if err != ErrSpawnerTime || result != (TimeDecision{}) {
				t.Fatal("invalid sample accepted", v, result, err)
			}
			return
		}
		if err != nil {
			t.Fatal(v, err)
		}
		// The real-number circular oracle applies away from rounding boundaries:
		// native float32 +24 can collapse very close endpoints to the same value.
		// Those cases have explicit native arithmetic regression fixtures above.
		if v[4] < 24 && math.Abs(float64(v[4])-float64(v[1])) > 4*float64(math.Nextafter32(24, 25)-24) {
			want := v[4] >= v[0] && v[4] < v[1]
			if v[1] <= v[0] {
				want = v[4] >= v[0] || v[4] < v[1]
			}
			if v[0] == v[1] {
				want = true
			}
			if result.SpawnWindowOpen != want {
				t.Fatal("circular interval", v, result, want)
			}
		}
		if v[3] == v[4] && result.DestroyCrossed {
			t.Fatal("stationary clock repeated retirement", v)
		}
		if v[2] <= 0.001 && result.DestroyCrossed {
			t.Fatal("disabled retirement", v)
		}
	})
}
