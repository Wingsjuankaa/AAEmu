package lab

import (
	"context"
	"testing"
)

func TestMultipleZoneSessionsShareWorkerAndStop(t *testing.T) {
	for _, count := range []int{1, 2, 8} {
		report, err := SelfTest(context.Background(), count, 2)
		if err != nil {
			t.Fatal(err)
		}
		if report.ObservedJoins != count || report.ObservedHeartbeats != 2*count ||
			report.SimulatedZones != 0 || report.ExternalWorldConnections != 0 || report.SendsZoneLoaded {
			t.Fatalf("invalid lab report: %+v", report)
		}
	}
}

func TestRejectsUnboundedLab(t *testing.T) {
	for _, count := range []int{-1, 0, 33} {
		if _, err := SelfTest(context.Background(), count, 1); err == nil {
			t.Fatal("unbounded lab accepted")
		}
	}
}
