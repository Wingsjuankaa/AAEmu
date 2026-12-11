package geometry

import "testing"

func TestPrimitiveSpatialClassBitUsesOriginalLowThreeBitsLab(t *testing.T) {
	for raw := 0; raw < 256; raw++ {
		for class := 0; class < 8; class++ {
			if got := PrimitiveSpatialClassBitMatchesLab(uint32(1)<<class, byte(raw)); got != (raw%8 == class) {
				t.Fatal("spatial class byte projection", raw, class, got)
			}
		}
	}
	// Fresh CPhysicalEntity's constructor writes class0. The brush's literal
	// creation kind1 reaches that constructor; it is not spatial class1.
	for _, mask := range []uint32{5, 13, 0x10107} {
		if !PrimitiveSpatialClassBitMatchesLab(mask, 0) {
			t.Fatal("fresh ordinary brush class excluded", mask)
		}
	}
	if PrimitiveSpatialClassBitMatchesLab(8, 0) || !PrimitiveSpatialClassBitMatchesLab(8, 3) || PrimitiveSpatialClassBitMatchesLab(0x100, 0) {
		t.Fatal("literal8, class0 and special bit8 conflated")
	}
}
