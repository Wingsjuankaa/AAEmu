package entity

import (
	"errors"
	"math"
	"testing"
)

func soloAdmissionSamplerLab(t *testing.T) *PlacementSampler {
	t.Helper()
	c := birthContent(t)
	s, reason, err := c.PlacementSampler(populationScene(t, birthArea(2, 2)), 0, 179)
	if err != nil || reason != "eligible" {
		t.Fatal(reason, err)
	}
	return s
}

func TestSoloAdmissionSampleNeedsNoRegistryAndRetainsSourceLeaseLab(t *testing.T) {
	s, oracle := soloAdmissionSamplerLab(t), soloAdmissionSamplerLab(t)
	buffer := make([]Spawn, 0, s.MaxChildren())
	oracleBuffer := make([]Spawn, 0, oracle.MaxChildren())
	seenTime := int64(-1)
	first, err := s.SampleSoloAdmittedLab(0, buffer, 1234, func(s Spawn, now int64) ([3]float32, bool, error) {
		seenTime = now
		return [3]float32{s.X, s.Y, s.Z}, false, nil
	})
	baseline, lease, e := oracle.Sample(0, 0, oracleBuffer)
	if e != nil || !errors.Is(err, ErrSpawnCandidateRejectedLab) || first.Source != baseline[0] || first.Spawn != (Spawn{}) || first.Lease != lease || seenTime != 1234 || s.Occupancy() != 0 {
		t.Fatal("direct source rejection", first, err, e)
	}
	if err := oracle.Release(lease); err != nil {
		t.Fatal(err)
	}
	if s.pcg != oracle.pcg || s.Release(first.Lease) == nil {
		t.Fatal("rejection RNG/count release")
	}
	second, err := s.SampleSoloAdmittedLab(0, buffer, 2234, func(s Spawn, _ int64) ([3]float32, bool, error) { return [3]float32{s.X, s.Y, s.Z + .5}, true, nil })
	baseline, lease, e = oracle.Sample(0, 0, oracleBuffer)
	if err != nil || e != nil || second.Source != baseline[0] || second.Lease != lease || s.Occupancy() != 1 || s.pcg != oracle.pcg {
		t.Fatal("direct accepted source", second, err, e)
	}
	want := second.Source
	want.Z += .5
	if second.Spawn != want || second.Lease.Unit.Anchor != lease.Unit.Anchor {
		t.Fatal("adjusted spawn changed source provenance", second)
	}
	before := s.pcg
	if _, err := s.SampleSoloAdmittedLab(0, buffer, 2235, func(Spawn, int64) ([3]float32, bool, error) {
		t.Fatal("occupied key reached producer")
		return [3]float32{}, false, nil
	}); err == nil || s.pcg != before {
		t.Fatal("occupied source lease consumed RNG")
	}
	if err := s.Release(second.Lease); err != nil || s.Occupancy() != 0 {
		t.Fatal("owner closure failed to release its source lease", err)
	}
}

func TestSoloAdmissionCanonicalContextGatePrecedesSamplingLab(t *testing.T) {
	s, oracle := soloAdmissionSamplerLab(t), soloAdmissionSamplerLab(t)
	before := s.pcg
	callback := func(Spawn, int64) ([3]float32, bool, error) {
		t.Fatal("nonzero reason queried geometry")
		return [3]float32{}, false, nil
	}
	invalid := SpawnContext{Reason: SpawnReason{Type: 0, Scalar32: 1}}
	if _, err := s.SampleSoloAdmittedForContextLab(0, make([]Spawn, 0, 1), 0, invalid, callback); err == nil || s.pcg != before || s.Occupancy() != 0 {
		t.Fatal("malformed context consumed source")
	}
	for _, kind := range []byte{1, 2, 4, 9} {
		context := SpawnContext{Reason: SpawnReason{Type: kind}, TrailingType: 99}
		result, err := s.SampleSoloAdmittedForContextLab(0, make([]Spawn, 0, 1), 1, context, callback)
		batch, lease, e := oracle.Sample(0, 0, make([]Spawn, 0, 1))
		if err != nil || e != nil || result.Source != batch[0] || result.Spawn != batch[0] || result.Lease != lease || s.pcg != oracle.pcg {
			t.Fatal("bypass changed source RNG/pose", kind, err, e)
		}
		if err = s.Release(result.Lease); err != nil {
			t.Fatal(err)
		}
		if err = oracle.Release(lease); err != nil {
			t.Fatal(err)
		}
	}
	result, err := s.SampleSoloAdmittedForContextLab(0, make([]Spawn, 0, 1), 2, SpawnContext{Reason: SpawnReason{Type: 2}}, nil)
	if err != nil || result.Source != result.Spawn || s.Occupancy() != 1 {
		t.Fatal("bypassed reason still required a geometry producer", err)
	}
	if err = s.Release(result.Lease); err != nil {
		t.Fatal(err)
	}
}

func TestSoloAdmissionSampleUnknownInvalidAndUnpreparedFailClosedLab(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		s := soloAdmissionSamplerLab(t)
		cause := errors.New("source coverage unavailable")
		result, err := s.SampleSoloAdmittedLab(0, make([]Spawn, 0, s.MaxChildren()), 0, func(s Spawn, _ int64) ([3]float32, bool, error) {
			if invalid {
				return [3]float32{s.X, s.Y, float32(math.Inf(1))}, true, nil
			}
			return [3]float32{}, false, cause
		})
		if !errors.Is(err, ErrSpawnAdmissionUnavailableLab) || !invalid && !errors.Is(err, cause) || result.Spawn != (Spawn{}) || result.Source == (Spawn{}) || s.Occupancy() != 0 || s.Release(result.Lease) == nil {
			t.Fatal("unknown/invalid result retained a usable spawn or source ownership", result, err)
		}
	}
	s := soloAdmissionSamplerLab(t)
	before := s.pcg
	buffer := make([]Spawn, 0, s.MaxChildren())
	admit := func(s Spawn, _ int64) ([3]float32, bool, error) { return [3]float32{s.X, s.Y, s.Z}, true, nil }
	if _, err := s.SampleSoloAdmittedLab(0, buffer, 0, nil); err == nil {
		t.Fatal("missing producer")
	}
	if _, err := s.SampleSoloAdmittedLab(0, buffer, -1, admit); err == nil {
		t.Fatal("negative owner time")
	}
	if s.pcg != before || s.Occupancy() != 0 {
		t.Fatal("invalid setup mutated source")
	}
	var absent *PlacementSampler
	if _, err := absent.SampleSoloAdmittedLab(0, nil, 0, admit); err == nil {
		t.Fatal("nil sampler")
	}
	c := birthContent(t)
	group, reason, err := c.PlacementSampler(populationScene(t, birthGroupPoint(3, 3)), 0, 179)
	if err != nil || reason != "eligible" {
		t.Fatal(reason, err)
	}
	if _, err := group.SampleSoloAdmittedLab(0, make([]Spawn, 0, group.MaxChildren()), 0, admit); err == nil || group.Occupancy() != 0 {
		t.Fatal("group admitted through solo source consumer")
	}
}
