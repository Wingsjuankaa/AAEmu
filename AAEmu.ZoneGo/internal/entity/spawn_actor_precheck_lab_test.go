package entity

import (
	"errors"
	"reflect"
	"testing"
)

type precheckSourceFixtureLab struct {
	flag func(GoActorRef) (SpawnActor8592Lab, error)
	body func(GoActorRef) (SpawnActorModelBodyLab, error)
	pair func(GoActorRef, OriginalSpawnActorPairQueryLab) (SpawnActorPairReturnLab, error)
}

func (s precheckSourceFixtureLab) ReadSpawn8592Lab(r GoActorRef) (SpawnActor8592Lab, error) {
	return s.flag(r)
}
func (s precheckSourceFixtureLab) ReadSpawnModelBodyLab(r GoActorRef) (SpawnActorModelBodyLab, error) {
	return s.body(r)
}
func (s precheckSourceFixtureLab) QuerySpawnActorPairLab(r GoActorRef, q OriginalSpawnActorPairQueryLab) (SpawnActorPairReturnLab, error) {
	return s.pair(r, q)
}

func TestSpawnActorPrecheckCountsAllBeforeReadingAnyActorLab(t *testing.T) {
	c, scope, q := spawnCacheFixtureLab(t)
	defer c.Close()
	shape, _ := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	for id := uint32(1); id <= 51; id++ {
		if _, err := c.Insert(scope, spawnCacheRefLab(id), 1, q.Candidate()); err != nil {
			t.Fatal(err)
		}
	}
	result, err := c.CheckOriginalSpawnActorsLab(scope, q.Candidate(), shape, nil)
	if err != nil || !result.Rejected || result.Candidates != 51 || result.Inspected != 0 || result.PairQueries != 0 {
		t.Fatal(result, err)
	}
	if _, err = c.Remove(scope, spawnCacheRefLab(51)); err != nil {
		t.Fatal(err)
	}
	calls := 0
	result, err = c.CheckOriginalSpawnActorsLab(scope, q.Candidate(), shape, precheckSourceFixtureLab{flag: func(r GoActorRef) (SpawnActor8592Lab, error) {
		calls++
		return SpawnActor8592Lab{r, 0xff}, nil
	}})
	if err != nil || result.Rejected || result.Candidates != 50 || result.Inspected != 50 || result.PairQueries != 0 || calls != 50 {
		t.Fatal("50 must continue to filters", result, calls, err)
	}
}

func TestSpawnActorPrecheckPreservesFilterOrderAndIntegerPairResultLab(t *testing.T) {
	for _, eax := range []int32{1, -1, -2147483648} {
		c, scope, q := spawnCacheFixtureLab(t)
		shape, _ := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
		for id := uint32(1); id <= 5; id++ {
			if _, err := c.Insert(scope, spawnCacheRefLab(id), 1, q.Candidate()); err != nil {
				t.Fatal(err)
			}
		}
		var calls []uint32
		source := precheckSourceFixtureLab{
			flag: func(r GoActorRef) (SpawnActor8592Lab, error) {
				calls = append(calls, r.ID*10+1)
				v := byte(0)
				if r.ID == 1 {
					v = 1
				}
				return SpawnActor8592Lab{r, v}, nil
			},
			body: func(r GoActorRef) (SpawnActorModelBodyLab, error) {
				calls = append(calls, r.ID*10+2)
				kind := SpawnActorBodyPresentLab
				if r.ID == 2 {
					kind = SpawnActorModelAbsentLab
				}
				if r.ID == 3 {
					kind = SpawnActorBodyAbsentLab
				}
				return SpawnActorModelBodyLab{r, kind}, nil
			},
			pair: func(r GoActorRef, pair OriginalSpawnActorPairQueryLab) (SpawnActorPairReturnLab, error) {
				calls = append(calls, r.ID*10+3)
				want := q.Candidate()
				want[2] = float32(want[2] + shape.CenterOffsetZ)
				if pair.Center != want || pair.Direction != ([3]float32{}) || pair.Capsule != shape || pair.PartMaskAny != 1 || pair.AdditionalFlag != 0 {
					t.Fatal("World1e0 request became World200 or a sweep", pair)
				}
				return SpawnActorPairReturnLab{r, eax}, nil
			},
		}
		result, err := c.CheckOriginalSpawnActorsLab(scope, q.Candidate(), shape, source)
		if err != nil || !result.Rejected || result.Candidates != 5 || result.Inspected != 4 || result.PairQueries != 1 || !reflect.DeepEqual(calls, []uint32{11, 21, 22, 31, 32, 41, 42, 43}) {
			t.Fatal(eax, result, calls, err)
		}
		c.Close()
	}
}

func TestSpawnActorPrecheckUnknownOrStaleLifeNeverBecomesMissLab(t *testing.T) {
	for _, phase := range []string{"flag_unknown", "flag_stale", "body_unknown", "body_stale", "pair_unknown", "pair_stale", "zero_kind", "nil_source"} {
		t.Run(phase, func(t *testing.T) {
			c, scope, q := spawnCacheFixtureLab(t)
			defer c.Close()
			shape, _ := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
			c.Insert(scope, spawnCacheRefLab(1), 1, q.Candidate())
			unavailable := errors.New("source physics/profile unknown")
			source := precheckSourceFixtureLab{
				flag: func(r GoActorRef) (SpawnActor8592Lab, error) {
					if phase == "flag_unknown" {
						return SpawnActor8592Lab{}, unavailable
					}
					if phase == "flag_stale" {
						r.Generation++
					}
					return SpawnActor8592Lab{r, 0}, nil
				},
				body: func(r GoActorRef) (SpawnActorModelBodyLab, error) {
					if phase == "body_unknown" {
						return SpawnActorModelBodyLab{}, unavailable
					}
					if phase == "body_stale" {
						r.Generation++
					}
					kind := SpawnActorBodyPresentLab
					if phase == "zero_kind" {
						kind = SpawnActorModelBodyUnknownLab
					}
					return SpawnActorModelBodyLab{r, kind}, nil
				},
				pair: func(r GoActorRef, _ OriginalSpawnActorPairQueryLab) (SpawnActorPairReturnLab, error) {
					if phase == "pair_unknown" {
						return SpawnActorPairReturnLab{}, unavailable
					}
					if phase == "pair_stale" {
						r.Generation++
					}
					return SpawnActorPairReturnLab{r, 0}, nil
				},
			}
			var read SpawnActorPrecheckSourceLab = source
			if phase == "nil_source" {
				read = nil
			}
			if _, err := c.CheckOriginalSpawnActorsLab(scope, q.Candidate(), shape, read); err == nil {
				t.Fatal("unqualified read passed", phase)
			}
		})
	}
}

func TestSpawnActorPrecheckCannotAdmitWithoutRemainingWorldStagesLab(t *testing.T) {
	c, scope, _ := spawnCacheFixtureLab(t)
	defer c.Close()
	shape, _ := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if callback, err := c.OriginalActorPrecheckAdmissionLab(scope, [2]float32{}, shape, nil, nil); err == nil || callback != nil {
		t.Fatal("local cache certified complete admission")
	}
	unknownDomain := errors.New("native bank completeness / World200 unresolved")
	calls := 0
	callback, err := c.OriginalActorPrecheckAdmissionLab(scope, [2]float32{14336, 13312}, shape, nil, func(s Spawn, now int64) ([3]float32, bool, error) {
		calls++
		if s.X != 1 || s.Y != 2 || s.Z != 3 || now != 1234 {
			t.Fatal("local descriptor or clock changed", s, now)
		}
		return [3]float32{}, false, unknownDomain
	})
	if err != nil {
		t.Fatal(err)
	}
	input := Spawn{TemplateID: shape.TemplateID, X: 1, Y: 2, Z: 3}
	if _, accepted, err := callback(input, 1234); accepted || !errors.Is(err, unknownDomain) || calls != 1 {
		t.Fatal("empty local bank became Clear", accepted, err, calls)
	}
	input.TemplateID++
	if _, accepted, err := callback(input, 1234); accepted || err == nil || calls != 1 {
		t.Fatal("wrong capsule source continued")
	}
	c.Close()
	input.TemplateID--
	if _, accepted, err := callback(input, 1234); accepted || err == nil || calls != 1 {
		t.Fatal("closed source continued")
	}
}
