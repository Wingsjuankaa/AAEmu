package lab

import (
	"testing"
	"time"
)

func TestRuntimeActionTimingClocks(t *testing.T) {
	start := time.Now() // Retain the monotonic clock, as the live owner does.
	ms := time.Millisecond
	got := makeRuntimeActionTiming(start, 5*ms, start.Add(8*ms), 10*ms, 11*ms)
	if !got.ClockOrdered || got.RequestCreatedNS != 5000000 || got.FrameReadNS != 8000000 ||
		got.AckHandleNS != 10000000 || got.AckValidatedNS != 11000000 ||
		!got.RequestUTC.Equal(start.Add(5*ms)) || !got.AckUTC.Equal(start.Add(11*ms)) {
		t.Fatal(got)
	}
	if !makeRuntimeActionTiming(start, 0, start, 0, 0).ClockOrdered {
		t.Fatal("zero-time request is valid, not a missing sample")
	}
	// Metadata exposes inconsistent observations; it must not repair clocks,
	// change an ACK result or alter the owner's scheduling to obtain a sample.
	for _, bad := range []RuntimeActionTiming{
		makeRuntimeActionTiming(start, -1, start, 0, 0),
		makeRuntimeActionTiming(start, 5*ms, start.Add(4*ms), 10*ms, 11*ms),
		makeRuntimeActionTiming(start, 5*ms, start.Add(8*ms), 7*ms, 11*ms),
		makeRuntimeActionTiming(start, 5*ms, start.Add(8*ms), 10*ms, 9*ms),
		makeRuntimeActionTiming(start, 5*ms, time.Time{}, 10*ms, 11*ms),
	} {
		if bad.ClockOrdered {
			t.Fatal("invalid ordering was hidden", bad)
		}
	}
}
