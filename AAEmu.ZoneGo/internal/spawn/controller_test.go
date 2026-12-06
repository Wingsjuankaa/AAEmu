package spawn

import (
	"math"
	"testing"
)

func begin(t *testing.T, s *Controller, now int64) Attempt {
	t.Helper()
	a, ready, err := s.Begin(now, true)
	if err != nil || !ready {
		t.Fatal("missing attempt", s.State(), err)
	}
	return a
}
func blocked(t *testing.T, s *Controller, now int64, open bool) {
	t.Helper()
	if _, ready, err := s.Begin(now, open); err != nil || ready {
		t.Fatal("unexpected attempt", s.State(), err)
	}
}
func TestControllerCountsAnnouncementsBeforeWorldRepliesAndDelaysReplenishment(t *testing.T) {
	s, _ := NewController(Rules{Min: 0, Max: 2, DelayMin: 10, DelayMax: 10})
	s.Activate(0, 1000)
	a := begin(t, s, 0)
	if a.Key != 1 || a.ForceMinimum {
		t.Fatal(a)
	}
	s.Finish(a, Announced)
	if s.State().Reserved != 1 {
		t.Fatal("pending announcement did not reserve capacity")
	}
	blocked(t, s, 999, true)
	b := begin(t, s, 1000)
	s.Finish(b, Announced)
	blocked(t, s, 100000, true)
	if s.State().Reserved != 2 || s.State().Queued != 0 {
		t.Fatal(s.State())
	}
	if err := s.Release(a.Key, 100000, .5); err != nil {
		t.Fatal(err)
	}
	blocked(t, s, 109999, true)
	c := begin(t, s, 110000)
	if c.Key != a.Key {
		t.Fatal(c)
	}
	s.Finish(c, Announced)
	if s.State().Reserved != 2 {
		t.Fatal(s.State())
	}
}
func TestMinimumBypassesOnlyDeadlineAndStillHonorsThrottleWindowAndActivation(t *testing.T) {
	s, _ := NewController(Rules{Min: 1, Max: 1, DelayMin: 10, DelayMax: 20})
	s.Activate(0, 1000)
	a := begin(t, s, 0)
	s.Finish(a, Announced)
	s.Release(a.Key, 0, .5)
	blocked(t, s, 999, true)
	blocked(t, s, 1000, false)
	b := begin(t, s, 1000)
	if !b.ForceMinimum {
		t.Fatal(b)
	}
	s.Finish(b, Announced)
	s.Deactivate(1000)
	s.Release(b.Key, 1000, .5)
	blocked(t, s, 100000, true)
	s.Activate(100000, 100)
	c := begin(t, s, 100000)
	s.Finish(c, Announced)
	if c.RetryMS != 100 || s.State().Reserved != 1 || s.State().Queued != 0 {
		t.Fatal(c, s.State())
	}
}
func TestSynchronousFailuresKeepJobAndApplyDistinctNativeBackoffs(t *testing.T) {
	for result, wait := range map[Result]int64{RetryShort: 1000, RetryDescriptor: 60000, RetryPlacement: 600000} {
		s, _ := NewController(Rules{Max: 1, DelayMin: 10, DelayMax: 10})
		s.Activate(0, 100)
		job, _ := s.NextJob()
		a := begin(t, s, 0)
		if err := s.Finish(a, result); err != nil {
			t.Fatal(err)
		}
		if after, _ := s.NextJob(); after != job || s.State().Reserved != 0 || s.State().RetryMS != wait {
			t.Fatal(result, s.State())
		}
		blocked(t, s, wait-1, true)
		b := begin(t, s, wait)
		s.Finish(b, Announced)
		if b.Token == a.Token || s.State().RetryMS != 100 {
			t.Fatal("success did not restore queued retry", s.State())
		}
	}
}
func TestReactivationAndLateReleaseDoNotDuplicateQueueOrLoseReservedUnits(t *testing.T) {
	s, _ := NewController(Rules{Max: 3, DelayMin: 10, DelayMax: 10})
	s.Activate(0, 100)
	a := begin(t, s, 0)
	s.Finish(a, Announced)
	b := begin(t, s, 100)
	s.Finish(b, Announced)
	s.Deactivate(100)
	if s.State().Reserved != 2 || s.State().Vacant != 1 {
		t.Fatal(s.State())
	}
	s.Release(a.Key, 100, .5)
	if s.State().Queued != 1 || s.State().Reserved != 1 {
		t.Fatal(s.State())
	}
	s.Activate(100, 100)
	if s.State().Queued != 2 || s.State().Reserved != 1 {
		t.Fatal("duplicate reactivation", s.State())
	}
	s.Activate(100, 100)
	if s.State().Queued != 2 {
		t.Fatal("repeated activate grew queue")
	}
}
func TestControllerInvalidAndStaleOperationsDoNotMutate(t *testing.T) {
	s, _ := NewController(Rules{Max: 1, DelayMin: 10, DelayMax: 10})
	s.Activate(0, 100)
	a := begin(t, s, 0)
	bad := a
	bad.Token++
	before := s.State()
	if s.Finish(bad, Announced) == nil || s.Finish(a, 99) == nil || s.Deactivate(0) == nil || s.Release(0, 0, .5) == nil || s.State() != before {
		t.Fatal("invalid in-flight operation mutated state")
	}
	s.Finish(a, Announced)
	before = s.State()
	if s.Finish(a, Announced) == nil || s.Release(-1, 0, .5) == nil || s.Release(0, -1, .5) == nil || s.Release(0, math.MaxInt64, .5) == nil || s.Release(0, 0, float32(math.NaN())) == nil || s.State() != before {
		t.Fatal("invalid release mutated state")
	}
	if s.Release(0, 0, 0) != nil {
		t.Fatal("valid release failed")
	}
	before = s.State()
	if s.Release(0, 0, 0) == nil || s.State() != before {
		t.Fatal("duplicate release queued twice")
	}
	s.Deactivate(0)
	s.Activate(0, 100)
	s.attemptOrder = math.MaxUint64
	before = s.State()
	if _, _, err := s.Begin(100, true); err == nil || s.State() != before {
		t.Fatal("attempt overflow mutated state")
	}
}
func TestControllerKeeps64BitMonotonicTimeAndNoAllocationsPerCycle(t *testing.T) {
	s, _ := NewController(Rules{Max: 1})
	var now int64 = math.MaxInt32 + 10000
	s.Activate(now, 0)
	allocs := testing.AllocsPerRun(1000, func() {
		a, ready, err := s.Begin(now, true)
		if err != nil || !ready {
			panic("missing attempt")
		}
		if s.Finish(a, Announced) != nil || s.Release(a.Key, now, 0) != nil {
			panic("cycle failed")
		}
		now += 1000
	})
	if allocs != 0 {
		t.Fatal("per-cycle allocations", allocs)
	}
	before := s.State()
	if _, _, err := s.Begin(now-2000, true); err == nil || s.State() != before {
		t.Fatal("clock regression accepted")
	}
}
func TestDelayPrecisionAndInvalidRules(t *testing.T) {
	r := Rules{Max: 1, DelayMin: 1.234567, DelayMax: 9.876543}
	for _, u := range []float32{0, .000001, .5, .999999, 1} {
		expect := int64(float32(float32(float32(u*float32(r.DelayMax-r.DelayMin))+r.DelayMin) * 1000))
		got, err := r.DelayMS(u)
		if err != nil || got != expect {
			t.Fatal(u, got, expect, err)
		}
	}
	for _, change := range []func(*Rules){func(r *Rules) { r.Min = 2 }, func(r *Rules) { r.Min = -1 }, func(r *Rules) { r.Max = 0 }, func(r *Rules) { r.Max = MaxPopulation + 1 }, func(r *Rules) { r.DelayMin = -1 }, func(r *Rules) { r.DelayMax = 0 }, func(r *Rules) { r.DelayMax = float32(math.Inf(1)) }, func(r *Rules) { r.DelayMin = float32(math.NaN()) }} {
		bad := r
		change(&bad)
		if bad.Validate() == nil {
			t.Fatal("invalid rules accepted", bad)
		}
	}
	for _, u := range []float32{-1, 1.1, float32(math.Inf(1)), float32(math.NaN())} {
		if _, err := r.DelayMS(u); err == nil {
			t.Fatal("invalid random sample accepted")
		}
	}
}

func FuzzPopulationController(f *testing.F) {
	f.Add([]byte{3, 0, 1, 2, 128, 7, 99, 2, 1, 4, 8, 255})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		if len(data) > 256 {
			data = data[:256]
		}
		max := int(data[0]%16) + 1
		s, _ := NewController(Rules{Min: int(data[0]) % (max + 1), Max: max, DelayMin: .1, DelayMax: 2})
		now := int64(math.MaxInt32) + 10000
		for _, b := range data {
			now += int64(b)
			switch b % 4 {
			case 0:
				if err := s.Activate(now, int64(b)); err != nil {
					t.Fatal(err)
				}
			case 1:
				if err := s.Deactivate(now); err != nil {
					t.Fatal(err)
				}
			case 2:
				a, ready, err := s.Begin(now, b&0x10 == 0)
				if err != nil {
					t.Fatal(err)
				}
				if ready {
					if err = s.Finish(a, Result(b>>4&3)); err != nil {
						t.Fatal(err)
					}
				}
			case 3:
				key := int(b) % max
				before := s.State()
				err := s.Release(key, now, float32(b)/255)
				if s.units[key] == reserved {
					t.Fatal("valid release failed", err)
				}
				if err != nil && s.State() != before {
					t.Fatal("invalid release mutated state")
				}
			}
			state := s.State()
			if state.Reserved+state.Queued+state.Vacant != max || state.InFlight {
				t.Fatal(state)
			}
			count := 0
			for key, u := range s.units {
				if u == reserved {
					count++
				}
				if (u == queued) != (s.queue.index[key] >= 0) {
					t.Fatal("unit and queue disagree")
				}
			}
			if count != state.Reserved {
				t.Fatal("pending reservation lost")
			}
		}
	})
}

func BenchmarkPopulationReserveRelease(b *testing.B) {
	s, _ := NewController(Rules{Max: 1, DelayMin: 10, DelayMax: 10})
	s.Activate(0, 1000)
	now := int64(0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a, ready, err := s.Begin(now, true)
		if err != nil || !ready {
			b.Fatal(err, s.State())
		}
		if err = s.Finish(a, Announced); err != nil {
			b.Fatal(err)
		}
		if err = s.Release(a.Key, now, 0); err != nil {
			b.Fatal(err)
		}
		now += 10000
	}
}
