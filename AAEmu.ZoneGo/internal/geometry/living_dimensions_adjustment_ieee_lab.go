package geometry

import (
	"errors"
	"fmt"
	"math"
)

var ErrLivingDimensionsAdjustmentIEEELab = errors.New("unqualified Living dimensions adjustment")

// These are ONLY the fields read or changed before3502943e. In particular this
// is not a complete Native parameter block or an applied body snapshot. A
// missing field must be rejected by its producer, never filled with zero here.
// Negative NaN marker words must reach the unused test without arithmetic.
type LivingDimensionsRequestIEEELab struct {
	Pivot, Field08, Collider float32
	Size, Direction          Vec3
	Limit                    float32
	Mode                     uint32
	RetryOnFailure, Flag3c   uint32
}

// Size.Z is the CURRENT cached H+228, not necessarily the geometry's raw half
// height. The caller qualifies a live class3 body, direct mode, base return0,
// World, and the same life/fields throughout all provider calls and final lock.
type LivingDimensionsObservedIEEELab struct {
	Position, Size   Vec3
	Pivot, Collider  float32
	Mode             uint32
	AdjustmentNeeded bool // H+3b8 bit40, with a qualified World
}

type LivingAdjustmentProbeIEEELab struct {
	Position, Direction Vec3
	Size                Vec3
	Pivot, Collider     float32
	Mode                uint32
	Attempt             int
}

type LivingAdjustmentReplyIEEELab struct {
	Delta     float32
	Direction Vec3 // Complete resulting P.dir, including when delta <= 0.
}

// A provider qualifies35027e10, including the current body's rotation, the
// per-attempt TLS context, complete World candidates and its distinct mask2.
// No provider/failed qualification is NOT a zero displacement response.
type LivingAdjustmentProviderIEEELab func(LivingAdjustmentProbeIEEELab) (LivingAdjustmentReplyIEEELab, error)

type LivingDimensionsAdjustmentResultIEEELab struct {
	Parameters       LivingDimensionsRequestIEEELab
	ValidationPassed bool
	Changed          bool
	Attempts, Count  int
	Displacement     float32
	Position         Vec3
	EnterStorePath   bool
	Rejected         bool
	RetryDeferred    bool // P3c became0; caller must arrange v38(P,-1).
}

func livingDimensionsUnusedIEEELab(v float32) bool {
	return math.Float32bits(v)&0xffa00000 == 0xffa00000
}

// ValidateLivingDimensionsIEEELab ports35038380's finite numeric profile,
// BEFORE defaults. It returns AL, not World permission: W+138 decides whether
// false rejects. It does not impose positivity or validate Collider. Diagnostics
// and their callbacks remain the caller's responsibility. Unsupported arithmetic
// or a necessary nonfinite value is an error, not an AL0/miss substitute.
func ValidateLivingDimensionsIEEELab(p LivingDimensionsRequestIEEELab) (bool, error) {
	o := rayTriangleIEEEOps{}
	valid := true
	bound := math.Float32frombits(0x7149f2ca)
	for _, v := range [2]float32{p.Pivot, p.Field08} {
		if livingDimensionsUnusedIEEELab(v) {
			continue
		}
		if !finite(v) {
			return false, ErrLivingDimensionsAdjustmentIEEELab
		}
		a := o.mul(v, v)
		if !(a >= 0 && a < bound) {
			valid = false
		}
	}
	if !livingDimensionsUnusedIEEELab(p.Size.X) {
		if !finiteVector(p.Size) {
			return false, ErrLivingDimensionsAdjustmentIEEELab
		}
		n := o.add(o.add(o.mul(p.Size.X, p.Size.X), o.mul(p.Size.Y, p.Size.Y)), o.mul(p.Size.Z, p.Size.Z))
		a := o.mul(n, n)
		if !(a >= 0 && a < bound) {
			valid = false
		} else {
			n = o.add(o.add(o.mul(p.Size.Y, p.Size.Y), o.mul(p.Size.X, p.Size.X)), o.mul(p.Size.Z, p.Size.Z))
			if !(n >= 0) || n > math.Float32frombits(0x461c4000) {
				valid = false
			}
		}
	}
	if o.bad {
		return false, ErrLivingDimensionsAdjustmentIEEELab
	}
	return valid, nil
}

// ResolveLivingDimensionsAdjustmentIEEELab ports ONLY the direct type1 decision
// through the entry to3502943e. Parameters reflect Native defaults/direction
// mutations even on rejection. EnterStorePath does NOT assert dimensions were
// applied: the subsequent lock, recheck, geometry writes and callbacks are still
// required. No body/actor store or authority is created here. External effects
// of provider calls are not rolled back when a later call fails.
func ResolveLivingDimensionsAdjustmentIEEELab(current LivingDimensionsObservedIEEELab, requested LivingDimensionsRequestIEEELab, validationEnabled bool, provider LivingAdjustmentProviderIEEELab) (LivingDimensionsAdjustmentResultIEEELab, error) {
	r := LivingDimensionsAdjustmentResultIEEELab{Parameters: requested}
	valid, err := ValidateLivingDimensionsIEEELab(requested)
	r.ValidationPassed = valid
	if err != nil {
		return r, err
	}
	if !valid && validationEnabled {
		r.Rejected = true
		return r, nil // Defaults have not been written yet.
	}
	if !finiteVector(current.Position) || !finiteVector(current.Size) || !finite(current.Pivot) || !finite(current.Collider) || current.Mode > 1 {
		return r, ErrLivingDimensionsAdjustmentIEEELab
	}
	p := &r.Parameters
	if livingDimensionsUnusedIEEELab(p.Size.X) {
		p.Size = current.Size
	}
	if livingDimensionsUnusedIEEELab(p.Collider) {
		p.Collider = current.Collider
	}
	if livingDimensionsUnusedIEEELab(p.Pivot) {
		p.Pivot = current.Pivot
	}
	if p.Mode == 0x80000000 {
		p.Mode = current.Mode
	}
	if !finiteVector(p.Size) || !finite(p.Collider) || !finite(p.Pivot) || !finiteVector(p.Direction) || !finite(p.Limit) {
		return r, ErrLivingDimensionsAdjustmentIEEELab
	}
	// UCOMISS/JNZ compares these fields, in order. Y is deliberately absent.
	r.Changed = p.Collider != current.Collider || p.Pivot != current.Pivot || p.Size.X != current.Size.X || p.Size.Z != current.Size.Z || p.Mode != current.Mode
	o := rayTriangleIEEEOps{}
	position := func() Vec3 {
		return Vec3{o.add(o.mul(p.Direction.X, r.Displacement), current.Position.X), o.add(o.mul(p.Direction.Y, r.Displacement), current.Position.Y), o.add(o.mul(p.Direction.Z, r.Displacement), current.Position.Z)}
	}
	if r.Changed && current.AdjustmentNeeded {
		if provider == nil {
			return r, ErrLivingDimensionsAdjustmentIEEELab
		}
		for {
			q := position() // Rebuild from H.pos, never add to the previous q.
			if o.bad {
				return r, ErrLivingDimensionsAdjustmentIEEELab
			}
			r.Attempts++
			reply, err := provider(LivingAdjustmentProbeIEEELab{Position: q, Direction: p.Direction, Size: p.Size, Pivot: p.Pivot, Collider: p.Collider, Mode: p.Mode, Attempt: r.Attempts})
			if err != nil {
				return r, fmt.Errorf("%w: %w", ErrLivingDimensionsAdjustmentIEEELab, err)
			}
			if !finite(reply.Delta) || !finiteVector(reply.Direction) {
				return r, ErrLivingDimensionsAdjustmentIEEELab
			}
			p.Direction = reply.Direction
			r.Displacement = o.add(r.Displacement, o.mul(reply.Delta, math.Float32frombits(0x3f8147ae)))
			if o.bad {
				return r, ErrLivingDimensionsAdjustmentIEEELab
			}
			if r.Displacement >= p.Limit {
				break // Equality precedes the eighth-attempt failure.
			}
			r.Count++
			if r.Count == 8 || !(reply.Delta > 0) {
				break
			}
		}
		if r.Displacement > p.Limit || r.Count == 8 {
			r.Rejected = true
			if p.RetryOnFailure != 0 {
				p.Flag3c = 0
				r.RetryDeferred = true
			}
			return r, nil
		}
	}
	r.Position = position() // Updated direction also matters on the last call.
	if o.bad {
		return r, ErrLivingDimensionsAdjustmentIEEELab
	}
	r.EnterStorePath = true
	return r, nil
}
