package entity

import "testing"

func TestAISequenceRangeNativeWordsLab(t *testing.T) {
	// Words derived independently from verified PE constants/instruction order;
	// no DLL execution or native modifier/geometry result is fabricated here.
	for _, v := range []struct {
		name       string
		min, max   int64
		minW, maxW uint32
	}{
		{"original20276", 10, 20, 0x41233333, 0x419e6666},
		{"original39547and49", 0, 4, 0x00000000, 0x40733333},
		{"original39552", 0, 11, 0x00000000, 0x412ccccd},
		{"maximumClamp", 0, 0, 0x00000000, 0x00000000},
		{"minimumNotClampedWhenNegative", -1, 0, 0xbf800000, 0x00000000},
		{"invertedBandReplacement", 5, 1, 0x40a66666, 0x40b66666},
		{"positiveMinimumAndMaximumClamp", 1, -1, 0x3f99999a, 0x3fd9999a},
		{"float32LargeRounding", 16777217, 16777217, 0x4b800000, 0x4b800000},
	} {
		t.Run(v.name, func(t *testing.T) {
			r := ResolveAISequenceRangeLab(v.min, v.max)
			if r.MinimumWord() != v.minW || r.MaximumWord() != v.maxW {
				t.Fatalf("range words %08x/%08x want %08x/%08x", r.MinimumWord(), r.MaximumWord(), v.minW, v.maxW)
			}
		})
	}
}
