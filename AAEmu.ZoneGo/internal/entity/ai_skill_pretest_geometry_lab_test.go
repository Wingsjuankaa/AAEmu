package entity

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
)

// Synthetic mathematical inputs, not a live World pretest or ray result.
func aiSphereGeometryFixtureLab() AISphereGeometryInputLab {
	return AISphereGeometryInputLab{ShapesKnown: true, Source: AIAimSphereLab{Radius: 1},
		Target:     AIAimSphereLab{Center: [3]float32{6, 0, 0}, Radius: 1},
		RangeKnown: true, RangeWords: AISequenceRangeWordsLab{Maximum32: 100},
		DefinitionKnown: true, Definition: AISkillGeometryDefinitionLab{SkillType: 1, SourceRowSHA256: [32]byte{1}},
		AngleKnown: true, EffectiveAngle32: 360}
}

func aiGeometryCodeLab(t *testing.T, in AISphereGeometryInputLab, want uint8) AISphereGeometryResultLab {
	t.Helper()
	result, err := EvaluateAISphereGeometryLab(in, nil)
	if err != nil || !result.Known || result.NativeGeometryCode != want {
		t.Fatalf("geometry result=%+v err=%v want=%x", result, err, want)
	}
	return result
}

func TestAISphereGeometryOriginalOrderedRangeAndHeightBoundariesLab(t *testing.T) {
	in := aiSphereGeometryFixtureLab() // distance4 after the two radii.
	in.RangeWords.Minimum32 = 4
	in.DefinitionKnown = false // Original range rejection precedes later facts.
	aiGeometryCodeLab(t, in, 0x0e)
	in.RangeWords.Minimum32 = 0
	in.RangeWords.Maximum32 = math.Nextafter32(4, 0)
	aiGeometryCodeLab(t, in, 0x0f)
	in.DefinitionKnown = true
	in.RangeWords.Maximum32 = 4
	aiGeometryCodeLab(t, in, 0)
	in = aiSphereGeometryFixtureLab()
	in.Target = AIAimSphereLab{Center: [3]float32{0, 0, 7}, Radius: 2}
	in.Definition.ValidHeightWord = math.Float32bits(4)
	aiGeometryCodeLab(t, in, 0x0d) // Center-to-center height7.
	in.Definition.HeightEdgeToEdge = true
	result := aiGeometryCodeLab(t, in, 0) // Height7-(1+2)=4, equality passes.
	if result.HeightGap32 != 4 {
		t.Fatal(result)
	}
	in.Definition.ValidHeightWord = math.Float32bits(math.Nextafter32(4, 0))
	aiGeometryCodeLab(t, in, 0x0d)
}

func TestAISphereGeometryHeightRoundsRadiusSumBeforeSubtractionLab(t *testing.T) {
	in := aiSphereGeometryFixtureLab()
	in.Source.Radius = 16777216
	in.Target = AIAimSphereLab{Center: [3]float32{0, 0, 16777218}, Radius: 1}
	in.Definition.ValidHeightWord = math.Float32bits(1.5)
	in.Definition.HeightEdgeToEdge = true
	result := aiGeometryCodeLab(t, in, 0x0d)
	// Native f32 radius sum loses the +1, leaving gap2. A double sum would
	// leave1 and incorrectly accept this height band.
	if result.HeightGap32 != 2 {
		t.Fatal(result)
	}
}

func TestAISphereGeometryNonpositiveHeightAndWholeCircleAngleLab(t *testing.T) {
	in := aiSphereGeometryFixtureLab()
	in.Target.Center[2] = 50
	for _, height := range []float32{0, -1} {
		in.Definition.ValidHeightWord = math.Float32bits(height)
		for _, angle := range []float32{-1, 0, 360, 720} {
			in.EffectiveAngle32 = angle
			aiGeometryCodeLab(t, in, 0)
		}
	}
	in = aiSphereGeometryFixtureLab()
	for _, angle := range []float32{1, 180, 359} {
		in.EffectiveAngle32 = angle
		result, err := EvaluateAISphereGeometryLab(in, func(AISkillRayQueryLab) (AISkillRayOutcomeLab, error) {
			t.Fatal("angle must precede ray")
			return AISkillRayClearLab, nil
		})
		if !errors.Is(err, ErrAISequenceUnsupportedLab) || result.Known || result.RayQueryKnown {
			t.Fatal(result, err)
		}
	}
}

func TestAISphereGeometryRayRequestUsesOriginalSurfaceEndpointAndFlagsLab(t *testing.T) {
	in := aiSphereGeometryFixtureLab()
	in.Target = AIAimSphereLab{Center: [3]float32{3, 4, 0}, Radius: 2}
	in.Definition.CheckObstacle, in.Definition.CheckTerrain = true, true
	for _, terrain := range []bool{false, true} {
		in.Definition.CheckTerrain = terrain
		result, err := EvaluateAISphereGeometryLab(in, nil)
		if !errors.Is(err, ErrAISequenceUnsupportedLab) || result.Known || !result.RayQueryKnown {
			t.Fatal(result, err)
		}
		q := result.RayQuery
		mask := uint32(7)
		if terrain {
			mask = 0x107
		}
		if q.Origin != [3]float32{} || q.EntityMask != mask || q.RayFlags != 0x2048f || q.MaxHits != 1 || !q.ExcludeSourceAndTarget {
			t.Fatal(q)
		}
		// Independent3-4-5 case: direction(.6,.8,0), radius2, f32 product then
		// f64 target subtraction roundedf32, followed by f32 endpoint-origin.
		want := [3]uint32{0x3fe66666, 0x4019999a, 0}
		for i, v := range q.Delta {
			if math.Float32bits(v) != want[i] {
				t.Fatalf("axis%d=%08x want%08x", i, math.Float32bits(v), want[i])
			}
		}
	}
}

func TestAISphereGeometryRayUnknownFailureAndResolvedBranchesLab(t *testing.T) {
	in := aiSphereGeometryFixtureLab()
	in.Definition.CheckObstacle = true
	for _, row := range []struct {
		outcome AISkillRayOutcomeLab
		failure error
		known   bool
		code    uint8
	}{
		{AISkillRayUnknownLab, nil, false, 0}, {AISkillRayClearLab, nil, true, 0},
		{AISkillRayBlockedLab, nil, true, 0x0c}, {AISkillRayClearLab, fmt.Errorf("uncovered"), false, 0},
		{AISkillRayOutcomeLab(255), nil, false, 0},
	} {
		calls := 0
		result, err := EvaluateAISphereGeometryLab(in, func(AISkillRayQueryLab) (AISkillRayOutcomeLab, error) { calls++; return row.outcome, row.failure })
		if calls != 1 || result.Known != row.known || result.NativeGeometryCode != row.code || !result.RayQueryKnown {
			t.Fatal(result, err, calls)
		}
		if row.known && err != nil || !row.known && !errors.Is(err, ErrAISequenceUnsupportedLab) {
			t.Fatal(err)
		}
	}
	in.Target.Center = [3]float32{.1, 0, 0}
	result, err := EvaluateAISphereGeometryLab(in, func(AISkillRayQueryLab) (AISkillRayOutcomeLab, error) {
		t.Fatal("inside-target shortcut must not cast")
		return AISkillRayUnknownLab, nil
	})
	if err != nil || !result.Known || result.NativeGeometryCode != 0 || result.RayQueryKnown {
		t.Fatal(result, err)
	}
}

func TestAISphereGeometryUnknownAndExtremeInputsCannotBecomeClearLab(t *testing.T) {
	for _, change := range []func(*AISphereGeometryInputLab){
		func(v *AISphereGeometryInputLab) { v.ShapesKnown = false },
		func(v *AISphereGeometryInputLab) { v.RangeKnown = false },
		func(v *AISphereGeometryInputLab) { v.DefinitionKnown = false },
		func(v *AISphereGeometryInputLab) { v.Definition.SourceRowSHA256 = [32]byte{} },
		func(v *AISphereGeometryInputLab) { v.AngleKnown = false },
		func(v *AISphereGeometryInputLab) { v.Source.Center[0] = float32(math.NaN()) },
		func(v *AISphereGeometryInputLab) { v.RangeWords.Minimum32 = -1 },
		func(v *AISphereGeometryInputLab) { v.RangeWords.Minimum32 = 101 },
		func(v *AISphereGeometryInputLab) { v.Definition.ValidHeightWord = 0x7f800000 },
		func(v *AISphereGeometryInputLab) { v.EffectiveAngle32 = float32(math.NaN()) },
		func(v *AISphereGeometryInputLab) {
			v.Definition.CheckObstacle = true
			v.Target = AIAimSphereLab{Center: [3]float32{.0001, 0, 0}, Radius: .00001}
		},
	} {
		in := aiSphereGeometryFixtureLab()
		change(&in)
		result, err := EvaluateAISphereGeometryLab(in, func(AISkillRayQueryLab) (AISkillRayOutcomeLab, error) {
			t.Fatal("unqualified values reached ray")
			return AISkillRayClearLab, nil
		})
		if result.Known || !errors.Is(err, ErrAISequenceUnsupportedLab) {
			t.Fatal(result, err)
		}
	}
}

func TestAISphereGeometryActualWorldFramesStillRequireModifierAndRayFactsLab(t *testing.T) {
	data, err := os.ReadFile("testdata/ai-world-spheres-99.json")
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Frames []struct {
			Case        string    `json:"case"`
			Skill       uint32    `json:"skill_type"`
			CasterModel uint32    `json:"caster_model"`
			TargetModel uint32    `json:"target_model"`
			Caster      [4]uint32 `json:"caster_words"`
			Target      [4]uint32 `json:"target_words"`
		} `json:"frames"`
	}
	if err = json.Unmarshal(data, &saved); err != nil || len(saved.Frames) != 7 {
		t.Fatal(err)
	}
	plan, _ := aiSequencePlanFixtureLab(t)
	sphere := func(v [4]uint32) AIAimSphereLab {
		return AIAimSphereLab{Center: [3]float32{math.Float32frombits(v[0]), math.Float32frombits(v[1]), math.Float32frombits(v[2])}, Radius: math.Float32frombits(v[3])}
	}
	for _, frame := range saved.Frames {
		def, ok := plan.SkillGeometryDefinitionLab(frame.Skill)
		if !ok || frame.CasterModel != 10 || frame.TargetModel != 18 {
			t.Fatal(frame)
		}
		in := AISphereGeometryInputLab{ShapesKnown: true, Source: sphere(frame.Caster), Target: sphere(frame.Target), DefinitionKnown: true, Definition: def}
		result, err := EvaluateAISphereGeometryLab(in, nil)
		if result.Known || !errors.Is(err, ErrAISequenceUnsupportedLab) {
			t.Fatal("static definitions are not effective modifiers", frame.Case, result, err)
		}
		// Explicit unit condition ONLY: unmodified integer totals. This is not
		// proof that the recorded actors had no modifiers or remain live now.
		in.RangeKnown = true
		in.RangeWords = ResolveAISequenceRangeLab(int64(def.MinimumRange), int64(def.MaximumRange))
		in.AngleKnown = true
		in.EffectiveAngle32 = float32(def.TargetAngle)
		result, err = EvaluateAISphereGeometryLab(in, nil)
		if result.Known || !errors.Is(err, ErrAISequenceUnsupportedLab) || !result.RayQueryKnown || result.RayQuery.EntityMask != 7 {
			t.Fatal(frame.Case, result, err)
		}
	}
}

func TestAIAimSurfaceRayIndependentOfSkillRangeLab(t *testing.T) {
	in := aiSphereGeometryFixtureLab()
	in.Definition.CheckObstacle = true
	in.RangeWords.Maximum32 = 2
	// The full skill rejects at distance4; the standalone surface-ray helper
	// has no effective-range argument and cannot fabricate skill eligibility.
	aiGeometryCodeLab(t, in, 0x0f)
	q, hasRay, err := BuildAIAimSurfaceRayLab(in.Source, in.Target, false)
	if err != nil || !hasRay || q.Delta != [3]float32{5, 0, 0} || q.RayFlags != 0x2048f {
		t.Fatal(q, hasRay, err)
	}
	q, hasRay, err = BuildAIAimSurfaceRayLab(in.Source, in.Source, false)
	if err != nil || hasRay || q != (AISkillRayQueryLab{}) {
		t.Fatal("inside-target shortcut must not claim a ray", q, hasRay, err)
	}
	for _, target := range []AIAimSphereLab{{Radius: -1}, {Center: [3]float32{float32(math.NaN())}}, {Center: [3]float32{.0001, 0, 0}, Radius: .00001}} {
		q, hasRay, err = BuildAIAimSurfaceRayLab(AIAimSphereLab{}, target, false)
		if !errors.Is(err, ErrAISequenceUnsupportedLab) || hasRay || q != (AISkillRayQueryLab{}) {
			t.Fatal("unqualified ray became available", q, hasRay, err)
		}
	}
}
