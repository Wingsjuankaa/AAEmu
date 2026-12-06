package worker

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/gametime"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func detailedClock(hour, speed float32) wire.Frame {
	b := make([]byte, 16)
	for i, v := range []float32{hour, speed, 0, 24} {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(v))
	}
	return wire.Frame{Opcode: gametime.WZDetailed, Body: b}
}

func TestClockProfileReceivesReseedsAndSamplesWithoutExtraWorldMessages(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	o := options()
	o.WorldBootstrap = true
	o.Profile = "world-clock-lab-v1"
	o.HeartbeatInterval = 10 * time.Millisecond
	var mu sync.Mutex
	var events []Event
	o.Observe = func(e Event) { mu.Lock(); events = append(events, e); mu.Unlock() }
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, o) }()
	if f, err := wire.ReadFrame(server); err != nil || f.Opcode != 0 {
		t.Fatal(f, err)
	}
	for _, f := range []wire.Frame{{Body: accepted()},
		{Opcode: bootstrap.FactionList, Body: make([]byte, 5)},
		{Opcode: bootstrap.RelationList, Body: make([]byte, 5)},
		{Opcode: bootstrap.SpawnerList, Body: []byte{1, 0}},
		detailedClock(6, .5), {Opcode: gametime.WZWorldUTC, Body: make([]byte, 4)}} {
		if err := wire.WriteFrame(server, f); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		f, err := wire.ReadFrame(server)
		if err != nil || f.Opcode != wire.ZWHeartbeat {
			t.Fatal("unexpected world output", f, err)
		}
	}
	// Force-reseed after bootstrap; a paused clock must retain the new hour.
	if err := wire.WriteFrame(server, detailedClock(12, 0)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		f, err := wire.ReadFrame(server)
		if err != nil || f.Opcode != wire.ZWHeartbeat {
			t.Fatal("unexpected post-reseed output", f, err)
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	advanced, paused := false, false
	for _, e := range events {
		if e.Kind == "heartbeat_sent" && e.Clock != nil {
			if e.Clock.Hour > 6 && e.Clock.Hour < 7 && e.Clock.WorldSeeded {
				advanced = true
			}
			if e.Clock.Hour == 12 && e.Clock.Speed == 0 && e.Clock.Revision == 2 {
				paused = true
			}
		}
	}
	if !advanced || !paused {
		t.Fatal("clock advance/reseed not observed", advanced, paused)
	}
}
