package entity

import (
	"fmt"
	"math"
)

// OriginalCryRandomLab is the explicit seeded state behind xlcommon r575
// CryRandom/CryCompatibleRandom: SHA d81ba53e, seed3301a940, twist3301ac20,
// temper3301adf0/3301aed0. The original state is TLS; this value owns no actor,
// clock, goroutine or implicit seed. It does not reproduce OS thread scheduling.
type OriginalCryRandomLab struct {
	words       [624]uint32
	index       int
	initialized bool
}

func NewOriginalCryRandomLab(seed uint32) OriginalCryRandomLab {
	var r OriginalCryRandomLab
	r.words[0] = seed
	for i := 1; i < len(r.words); i++ {
		previous := r.words[i-1]
		r.words[i] = 1812433253*(previous^(previous>>30)) + uint32(i)
	}
	r.index, r.initialized = len(r.words), true
	return r
}

func (r *OriginalCryRandomLab) NextLab() (uint32, error) {
	if r == nil || !r.initialized {
		return 0, fmt.Errorf("explicit original Cry random seed required")
	}
	if r.index == len(r.words) {
		// In-place ordering matters in the second part and final wrap: those reads
		// refer to words already replaced by this twist, exactly as native code.
		for i := range r.words {
			mixed := (r.words[i] & 0x80000000) | (r.words[(i+1)%624] & 0x7fffffff)
			value := r.words[(i+397)%624] ^ (mixed >> 1)
			if mixed&1 != 0 {
				value ^= 0x9908b0df
			}
			r.words[i] = value
		}
		r.index = 0
	}
	y := r.words[r.index]
	r.index++
	y ^= y >> 11
	y ^= (y & 0xff3a58ad) << 7
	y ^= (y & 0xffffdf8c) << 15
	y ^= y >> 18
	return y, nil
}

// This consumes exactly one word from the SAME native Cry stream. It is not
// CRT rand and must not reseed or maintain a separate sequence for timeouts.
func (r *OriginalCryRandomLab) NextCompatibleLab() (uint32, error) {
	value, err := r.NextLab()
	return value & 0x7fff, err
}

// OriginalLuaRoamingRandomLab is the separate CRT state used by Lua math.random
// with no arguments (cryscriptsystem3555c2e0, SHA9bca4e30). MSVCR100 rand797a9474
// updates its TLS word at+1c; srand797a9458 stores the exact unsigned seed.
// Explicit initialization avoids inventing the application's current TLS seed.
type OriginalLuaRoamingRandomLab struct {
	state       uint32
	initialized bool
}

func NewOriginalLuaRoamingRandomLab(seed uint32) OriginalLuaRoamingRandomLab {
	return OriginalLuaRoamingRandomLab{state: seed, initialized: true}
}

func (r *OriginalLuaRoamingRandomLab) NextLab() (float64, error) {
	if r == nil || !r.initialized {
		return 0, fmt.Errorf("explicit original Lua CRT random seed required")
	}
	r.state = r.state*214013 + 2531011
	raw := (r.state >> 16) & 0x7fff
	// The original takes rand()%32767 BEFORE multiplying by the stored f64
	// reciprocal. raw32767 maps to zero, so no-argument math.random never yields1.
	return float64(raw%32767) * math.Float64frombits(0x3f00002000400080), nil
}

// CalcNextRoamingPosition consumes X/Y first; Create_roaming then draws the
// branch and constructs both native timeout goals. The independent generators
// must outlive cycles; neither one is reset at each actor life or goal.
type OriginalRoamingDrawsLab struct {
	XY       [2]float64
	Branch   float64
	Timeouts [2]uint32
}

func NextOriginalRoamingDrawsLab(lua *OriginalLuaRoamingRandomLab, cry *OriginalCryRandomLab) (OriginalRoamingDrawsLab, error) {
	// Validate both BEFORE consuming either stream: no partially drawn goal.
	if lua == nil || !lua.initialized || cry == nil || !cry.initialized {
		return OriginalRoamingDrawsLab{}, fmt.Errorf("both original roaming random streams required")
	}
	var draws OriginalRoamingDrawsLab
	draws.XY[0], _ = lua.NextLab()
	draws.XY[1], _ = lua.NextLab()
	draws.Branch, _ = lua.NextLab()
	draws.Timeouts[0], _ = cry.NextCompatibleLab()
	draws.Timeouts[1], _ = cry.NextCompatibleLab()
	return draws, nil
}
