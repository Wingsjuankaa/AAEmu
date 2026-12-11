package geometry

import (
	"errors"
	"math"
	"testing"
)

func livingAdjustmentFixtureLab() (LivingDimensionsObservedIEEELab, LivingDimensionsRequestIEEELab) {
	// Explicit observed state, not a Native7648 snapshot. Requested values use
	// the independently derived stance1626/sample.6 words from REA003/028/029.
	c := LivingDimensionsObservedIEEELab{Size: Vec3{.4, .4, .2}, Collider: 1, Mode: 1, AdjustmentNeeded: true}
	p := LivingDimensionsRequestIEEELab{Field08: 0, Size: Vec3{math.Float32frombits(0x3f666667), math.Float32frombits(0x3f666667), math.Float32frombits(0x3d75c290)}, Collider: math.Float32frombits(0x3fd70a3e), Direction: Vec3{Z: 1}, Limit: 1, Mode: 1, Flag3c: 1}
	return c, p
}

func TestLivingDimensionsValidationIEEELab(t *testing.T) {
	_, original := livingAdjustmentFixtureLab()
	unused := math.Float32frombits(0xffbfffff)
	for _, tc := range []struct {
		name    string
		change  func(*LivingDimensionsRequestIEEELab)
		valid   bool
		unknown bool
	}{
		{name: "original_requested_fields", valid: true},
		{name: "inclusive_norm_limit", change: func(p *LivingDimensionsRequestIEEELab) { p.Size = Vec3{X: 100} }, valid: true},
		{name: "next_ULP_above_norm_limit", change: func(p *LivingDimensionsRequestIEEELab) { p.Size = Vec3{X: math.Nextafter32(100, 101)} }},
		{name: "no_invented_positivity", change: func(p *LivingDimensionsRequestIEEELab) { p.Size = Vec3{-1, 0, -.1} }, valid: true},
		{name: "scalar_range_failure", change: func(p *LivingDimensionsRequestIEEELab) { p.Field08 = 1e16 }},
		{name: "unused_vector_skipped_before_arithmetic", change: func(p *LivingDimensionsRequestIEEELab) {
			p.Pivot, p.Field08 = unused, unused
			p.Size = Vec3{unused, math.Float32frombits(0x7fc00000), math.Float32frombits(0x7f800000)}
		}, valid: true},
		{name: "needed_nonfinite_is_unknown", change: func(p *LivingDimensionsRequestIEEELab) { p.Size.Y = math.Float32frombits(0x7fc00000) }, unknown: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := original
			if tc.change != nil {
				tc.change(&p)
			}
			valid, err := ValidateLivingDimensionsIEEELab(p)
			if valid != tc.valid || (err != nil) != tc.unknown {
				t.Fatal(valid, err)
			}
		})
	}
}

func TestLivingDimensionsAdjustmentIEEEExamplesLab(t *testing.T) {
	// Source030 derived examples, not expectations calculated by the Go port.
	for _, tc := range []struct {
		name   string
		deltas []uint32
		t      uint32
		count  int
		enter  bool
	}{
		{"zero", []uint32{0}, 0, 1, true},
		{"negative", []uint32{0xbd800000}, 0xbd8147ae, 1, true},
		{"excess", []uint32{0x3f800000}, 0x3f8147ae, 0, false},
		{"eighth_exact_limit", []uint32{0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721}, 0x3f800000, 7, true},
		{"eighth_zero_below_limit", []uint32{0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0x3dfd7721, 0}, 0x3f600000, 8, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, p := livingAdjustmentFixtureLab()
			calls := 0
			r, err := ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, func(q LivingAdjustmentProbeIEEELab) (LivingAdjustmentReplyIEEELab, error) {
				if calls >= len(tc.deltas) || q.Attempt != calls+1 || q.Size != p.Size || q.Pivot != p.Pivot || q.Collider != p.Collider {
					t.Fatal("provider contract", q, calls)
				}
				delta := math.Float32frombits(tc.deltas[calls])
				calls++
				return LivingAdjustmentReplyIEEELab{Delta: delta, Direction: q.Direction}, nil
			})
			if err != nil || math.Float32bits(r.Displacement) != tc.t || r.Attempts != len(tc.deltas) || calls != r.Attempts || r.Count != tc.count || r.EnterStorePath != tc.enter || r.Rejected == tc.enter {
				t.Fatal(r, err)
			}
			if tc.enter && math.Float32bits(r.Position.Z) != tc.t {
				t.Fatal("final position did not use signed displacement", r)
			}
			if c.Size != (Vec3{.4, .4, .2}) || p.Flag3c != 1 {
				t.Fatal("observed state or original request changed")
			}
		})
	}
}

func TestLivingDimensionsAdjustmentDefaultsAndValidationGateIEEELab(t *testing.T) {
	c, p := livingAdjustmentFixtureLab()
	u := math.Float32frombits(0xffbfffff)
	p.Size, p.Pivot, p.Collider, p.Mode = Vec3{u, u, u}, u, u, 0x80000000
	p.Field08 = u
	r, err := ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, nil)
	if err != nil || !r.EnterStorePath || r.Changed || r.Attempts != 0 || r.Parameters.Size != c.Size || r.Parameters.Pivot != c.Pivot || r.Parameters.Collider != c.Collider || r.Parameters.Mode != c.Mode || math.Float32bits(r.Parameters.Field08) != 0xffbfffff {
		t.Fatal("defaults or unused field lost", r, err)
	}
	p.Size = c.Size
	p.Size.Y++    // Y alone does not trigger the Native changed test.
	p.Field08 = 0 // Still reaches stores; zero must not become an unused field.
	r, err = ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, nil)
	if err != nil || !r.EnterStorePath || r.Changed || r.Attempts != 0 || math.Float32bits(r.Parameters.Field08) != 0 {
		t.Fatal("Y or explicit zero acquired invented semantics", r, err)
	}
	p.Size, p.Pivot = Vec3{u, u, u}, 1e16
	r, err = ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, nil)
	if err != nil || !r.Rejected || r.EnterStorePath || math.Float32bits(r.Parameters.Size.X) != 0xffbfffff {
		t.Fatal("validation must precede defaults", r, err)
	}
	c.AdjustmentNeeded = false
	r, err = ResolveLivingDimensionsAdjustmentIEEELab(c, p, false, nil)
	if err != nil || r.ValidationPassed || !r.EnterStorePath || r.Parameters.Size != c.Size {
		t.Fatal("AL0 ignored actual World validation gate", r, err)
	}
}

func TestLivingDimensionsAdjustmentProviderDirectionAndFailureIEEELab(t *testing.T) {
	c, p := livingAdjustmentFixtureLab()
	c.Position = Vec3{10, 20, 30}
	r, err := ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, nil)
	if !errors.Is(err, ErrLivingDimensionsAdjustmentIEEELab) || r.EnterStorePath || r.Rejected {
		t.Fatal("missing provider became zero or Native rejection", r, err)
	}
	missing := errors.New("World candidate domain unavailable")
	for _, unknown := range []bool{false, true} {
		calls := 0
		r, err = ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, func(q LivingAdjustmentProbeIEEELab) (LivingAdjustmentReplyIEEELab, error) {
			calls++
			if calls == 1 {
				if q.Position != c.Position {
					t.Fatal(q)
				}
				return LivingAdjustmentReplyIEEELab{Delta: math.Float32frombits(0x3dfd7721), Direction: Vec3{Y: 1}}, nil
			}
			if calls != 2 || q.Position != (Vec3{10, 20.125, 30}) {
				t.Fatal("query accumulated old q or ignored mutable direction", q)
			}
			if unknown {
				return LivingAdjustmentReplyIEEELab{}, missing
			}
			return LivingAdjustmentReplyIEEELab{Direction: Vec3{X: 1}}, nil
		})
		if unknown {
			if !errors.Is(err, missing) || !errors.Is(err, ErrLivingDimensionsAdjustmentIEEELab) || r.EnterStorePath || r.Rejected || r.Displacement != .125 || r.Parameters.Direction != (Vec3{Y: 1}) {
				t.Fatal("partial source failure became success/rollback", r, err)
			}
		} else if err != nil || !r.EnterStorePath || r.Position != (Vec3{10.125, 20, 30}) || r.Parameters.Direction != (Vec3{X: 1}) {
			t.Fatal("last provider direction not used for stores", r, err)
		}
	}
	p.RetryOnFailure = 1
	r, err = ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, func(q LivingAdjustmentProbeIEEELab) (LivingAdjustmentReplyIEEELab, error) {
		return LivingAdjustmentReplyIEEELab{Delta: 1, Direction: q.Direction}, nil
	})
	if err != nil || !r.Rejected || !r.RetryDeferred || r.EnterStorePath || r.Parameters.Flag3c != 0 || p.Flag3c != 1 {
		t.Fatal("retry request mutated original or asserted application", r, err)
	}
	r, err = ResolveLivingDimensionsAdjustmentIEEELab(c, p, true, func(q LivingAdjustmentProbeIEEELab) (LivingAdjustmentReplyIEEELab, error) {
		return LivingAdjustmentReplyIEEELab{Delta: math.Float32frombits(0x7fc00000), Direction: q.Direction}, nil
	})
	if err == nil || r.EnterStorePath || r.Rejected || r.RetryDeferred {
		t.Fatal("unqualified nonfinite reply became Native result", r, err)
	}
}
