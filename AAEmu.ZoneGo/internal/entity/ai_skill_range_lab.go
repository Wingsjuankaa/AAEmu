package entity

import "math"

// AISequenceRangeWordsLab contains the two original 39259970 output words. It is
// range metadata, not a position/geometry query or permission to execute a skill.
type AISequenceRangeWordsLab struct {
	Minimum32, Maximum32 float32
}

func (r AISequenceRangeWordsLab) MinimumWord() uint32 { return math.Float32bits(r.Minimum32) }
func (r AISequenceRangeWordsLab) MaximumWord() uint32 { return math.Float32bits(r.Maximum32) }

// ResolveAISequenceRangeLab applies the original AI validation context to the
// EXACT integer results of the original min_range/range modifiers (attributes
// 17/2). The caller must qualify those results, including template/weapon source
// and full actor lives. World doubles or guessed modifiers are not provenance.
//
// Source: server8936ce89, RVA259970, context RVA1517918: flags0x877, +0.2f/-0.2f.
// Only a minimum strictly above0.01f receives its bonus/clamp; maximum always
// receives its bonus/clamp. If max<min, replace max with float32(min+0.5f).
// Float32 rounding can leave that replacement equal to a very large minimum.
func ResolveAISequenceRangeLab(modifiedMinimum, modifiedMaximum int64) AISequenceRangeWordsLab {
	minimum, maximum := float32(modifiedMinimum), float32(modifiedMaximum)
	if minimum > float32(0.01) {
		minimum = float32(minimum + float32(0.2))
		if minimum <= 0 {
			minimum = 0
		}
	}
	maximum = float32(maximum + float32(-0.2))
	if maximum <= 0 {
		maximum = 0
	}
	if maximum < minimum {
		maximum = float32(minimum + float32(0.5))
	}
	return AISequenceRangeWordsLab{Minimum32: minimum, Maximum32: maximum}
}
