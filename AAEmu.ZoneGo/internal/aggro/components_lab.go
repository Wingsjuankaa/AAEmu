// Package aggro contains explicitly bounded laboratory primitives. It does not
// receive commands, own an aggro table or admit a native AI/World capability.
package aggro

import "math"

// ComponentsRNELabResult contains detached values from the scalar instruction
// sequence only. Words is the initial state plus DeltaWords, modulo 2^32.
// PostprocessBranch reports the original raw-input-sum gate; it does not run
// postprocessing, publish an event or certify native runtime eligibility.
type ComponentsRNELabResult struct {
	Words             [3]uint32
	DeltaWords        [3]uint32
	FactorBits        uint32
	InputSumRaw       uint32
	PostprocessBranch bool
}

// TransferComponentsRNELab projects the local scalar arithmetic at server
// 0x393213cf..0x393214ea under an explicit binary32 round-nearest-even profile.
// The original source SHA is documented in aggro-component-transfer-lab.v1.md.
// Each conversion/ADD/DIV/MUL rounds separately; DIV by 100 is not replaced by
// multiplication by a reciprocal. Native MXCSR has not been observed.
//
// stat is signed32; each input word is unsigned32 before conversion to float32.
// Products are finite with magnitude <2^57 for these typed input domains, so
// truncation to int64 is defined. Only its low32 bits enter the wrapping ADD.
// Arrays pass by value; this function has no retained state or mutable aliases.
// Caller validation, unit/stat authority, state+0x75, row creation, thresholds,
// target/flags/events, retirement and the Hostile fanout remain outside this API.
func TransferComponentsRNELab(initial, input [3]uint32, stat int32) ComponentsRNELabResult {
	statFloat := float32(stat)
	numerator := float32(statFloat + float32(100))
	factor := float32(numerator / float32(100))
	out := ComponentsRNELabResult{
		FactorBits:  math.Float32bits(factor),
		InputSumRaw: input[0] + input[1] + input[2],
	}
	out.PostprocessBranch = out.InputSumRaw != 0
	for i := range input {
		unsignedFloat := float32(int64(uint64(input[i])))
		product := float32(unsignedFloat * factor)
		delta := uint32(int64(product))
		out.DeltaWords[i] = delta
		out.Words[i] = initial[i] + delta
	}
	return out
}
