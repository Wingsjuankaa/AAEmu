package entity

import (
	"math"
	"testing"
)

func TestOriginalRoamingDistanceDefaultsAndClampOrder(t *testing.T) {
	r, err := NormalizeOriginalRoamingDistancesLab(nil, nil)
	if err != nil || r != [2]float64{1, 6} {
		t.Fatal(r, err)
	}
	low, high := 0.0, 0.0
	r, err = NormalizeOriginalRoamingDistancesLab(&low, &high)
	if err != nil || r != [2]float64{1, 2} {
		t.Fatal("minimum must clamp before maximum", r, err)
	}
	low, high = 4, 2
	r, err = NormalizeOriginalRoamingDistancesLab(&low, &high)
	if err != nil || r != [2]float64{4, 5} || low != 4 || high != 2 {
		t.Fatal("source mutated or range normalized incorrectly", r, err)
	}
	low = 8
	if r != [2]float64{4, 5} {
		t.Fatal("retained caller storage")
	}
}

func TestOriginalRoamingOffsetSignedBranchesAndMidpoint(t *testing.T) {
	r := [2]float64{1, 6}
	for _, row := range []struct{ draw, want float64 }{{0, -3.5}, {0.25, -2.25}, {0.5, 1}, {0.75, 2.25}, {1, 3.5}} {
		got, err := OriginalRoamingOffsetLab(r, row.draw)
		if err != nil || got != row.want {
			t.Fatalf("draw%g: %g %v, want%g", row.draw, got, err, row.want)
		}
	}
	left, err := OriginalRoamingOffsetLab(r, math.Nextafter(0.5, 0))
	if err != nil || left >= 0 {
		t.Fatal("strict negative branch lost at midpoint", left, err)
	}
	right, err := OriginalRoamingOffsetLab(r, math.Nextafter(0.5, 1))
	if err != nil || right < 1 {
		t.Fatal("positive branch lost", right, err)
	}
}

func TestOriginalRoamingDistanceRejectsUnknownNumericInputs(t *testing.T) {
	for _, invalid := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := NormalizeOriginalRoamingDistancesLab(&invalid, nil); err == nil {
			t.Fatal("accepted nonfinite minimum")
		}
		if _, err := NormalizeOriginalRoamingDistancesLab(nil, &invalid); err == nil {
			t.Fatal("accepted nonfinite maximum")
		}
	}
	for _, invalid := range []float64{math.NaN(), math.Inf(1), -0.01, 1.01} {
		if _, err := OriginalRoamingOffsetLab([2]float64{1, 6}, invalid); err == nil {
			t.Fatal("accepted unknown random draw", invalid)
		}
	}
	for _, invalid := range [][2]float64{{0, 6}, {2, 2}, {1, math.Inf(1)}} {
		if _, err := OriginalRoamingOffsetLab(invalid, 0.5); err == nil {
			t.Fatal("accepted unnormalized distances", invalid)
		}
	}
}
