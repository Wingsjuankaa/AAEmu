package geometry

import "fmt"

// Fresh, immutable compiled vegetation registration, not a live part-flags
// capture or a NoGeometry rule. The same explicit source profile supports only
// AI passability PWI(all0,any3) and AI ground/Aim RWI(all2,anyfdff). The fallback
// floor-sphere(any2000f), other queries, material overrides and later callbacks
// are outside it. Raw parts/bounds remain retained.
const StaticMotionAuxiliaryProfileLab = "aa10-fresh-treefir-aux1-ray2-pwi3-v1"
const StaticMotionAuxiliaryCGFSHA256Lab = "e7fa5bc9132dce208719b83751b945ec9cc930c582328c9f23766af119375f14"
const StaticMotionTreeAuxiliaryProfileLab = "aa10-fresh-treefir-bigfir-aux-pwi3-ray2-v1"
const StaticMotionBigFirAuxiliaryCGFSHA256Lab = "b3878f9f3c950e07fbd1fa7c044ec5e58d05a7524ec00605c0e2a97bfc5211be"
const staticMotionAuxiliaryKeyLab = "game/objects/env/05_nature/04_subpol/sub_tree_fir02.cgf"

func IsStaticMotionAuxiliaryProfileLab(profile string) bool {
	return profile == StaticMotionAuxiliaryProfileLab || profile == StaticMotionTreeAuxiliaryProfileLab
}

// CStatObj300442f0 registers1001 with8000; CVegetation30103dc0's auxiliary
// paths use200000/300000, optionally OR2000. AddGeometry stores input&fffdffff
// and may OR400000. Every alternative fails BOTH supported filters.
// Conditional absence is also harmless for these queries, not universal absence.
func staticMotionAuxiliaryExcludedLab(kind int, key string, physical, node, mesh, slot uint32, flags []uint32) (bool, error) {
	return staticMotionAuxiliaryExcludedForProfileLab(StaticMotionAuxiliaryProfileLab, kind, key, physical, node, mesh, slot, flags)
}

func staticMotionAuxiliaryExcludedForProfileLab(profile string, kind int, key string, physical, node, mesh, slot uint32, flags []uint32) (bool, error) {
	expected := []uint32{0x8000, 0x200000, 0x202000, 0x300000, 0x302000}
	qualified := key == staticMotionAuxiliaryKeyLab && physical == 69 && node == 71 && mesh == 70 && slot == 1
	if profile == StaticMotionTreeAuxiliaryProfileLab && key == "game/objects/env/05_nature/04_subpol/sub_tree_bigfir01.cgf" && physical == 56 && node == 58 && mesh == 57 && slot == 1 {
		// Complete CGF b3878f9f and Node58/Mesh57 prove a separate picking
		// StatObj(+188=1): no global aux; fresh compound300442f0 receives it
		// outside the already-treated set and registers1001 with8000. This
		// grants neither geometry absence nor exclusion of ordinary part35.
		expected, qualified = []uint32{0x8000}, true
	}
	if profile == StaticMotionTreeAuxiliaryProfileLab && key == "game/objects/env/05_nature/04_subpol/sub_tree_bigfir01.cgf" && physical == 35 && node == 37 && mesh == 36 && slot == 1 {
		// Separate original top StatObj group1001, not its primary1000/34.
		// Compound uses8000; fresh vegetation global auxiliary alternatives
		// use200000/300000 and optional2000/4000. Preserve their full union.
		expected, qualified = []uint32{0x8000, 0x200000, 0x202000, 0x300000, 0x302000, 0x304000, 0x306000}, true
	}
	if !IsStaticMotionAuxiliaryProfileLab(profile) || kind != 2 || !qualified || len(flags) != len(expected) {
		return false, fmt.Errorf("unsupported qualified auxiliary part binding")
	}
	for i, f := range flags {
		if f != expected[i] {
			return false, fmt.Errorf("auxiliary native flag alternatives differ")
		}
		for _, extra := range [2]uint32{0, 0x400000} {
			stored := (f & 0xfffdffff) | extra
			passabilitySelected := stored&3 != 0
			raySelected := stored&2 == 2 && stored&0xfdff != 0
			if passabilitySelected || raySelected {
				return false, fmt.Errorf("auxiliary can satisfy the configured native query")
			}
		}
	}
	return true, nil
}
