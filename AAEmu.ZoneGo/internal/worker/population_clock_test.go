package worker

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/gametime"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestScheduledSessionWaitsForDetailedClockThenUsesWindowAndDestroyGates(t *testing.T) {
	o := populationOptions(t, true)
	o.LabRetireAfter = 2 * time.Second // Reset retains the native 1 s attempt throttle.
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, o) }()
	if _, err := wire.ReadFrame(server); err != nil {
		t.Fatal(err)
	}
	for _, f := range []wire.Frame{{Body: accepted()}, {Opcode: bootstrap.FactionList, Body: make([]byte, 5)}, {Opcode: bootstrap.RelationList, Body: make([]byte, 5)}, {Opcode: bootstrap.SpawnerList, Body: []byte{1, 0}}, {Opcode: gametime.WZWorldUTC, Body: make([]byte, 4)}} {
		if err := wire.WriteFrame(server, f); err != nil {
			t.Fatal(err)
		}
	}
	if f, err := wire.ReadFrame(server); err != nil || f.Opcode != wire.ZWHeartbeat {
		t.Fatal("NPC announced before detailed clock seed", f, err)
	}
	if err := wire.WriteFrame(server, detailedClock(6, 0)); err != nil {
		t.Fatal(err)
	}
	readSpawn := func() wire.Frame {
		t.Helper()
		for {
			f, err := wire.ReadFrame(server)
			if err != nil {
				t.Fatal(err)
			}
			if f.Opcode == 2 {
				return f
			}
			if f.Opcode != wire.ZWHeartbeat {
				t.Fatal("unexpected output", f)
			}
		}
	}
	first := readSpawn()
	// Close appearance, then cross destroy while this announcement is unresolved.
	for _, h := range []float32{7.5, 8.1} {
		if err := wire.WriteFrame(server, detailedClock(h, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := wire.WriteFrame(server, wire.Frame{Opcode: 3, Body: first.Body}); err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(server, detailedClock(22, 0)); err != nil {
		t.Fatal(err)
	}
	// Destroy reset makes this runnable without waiting its ordinary 10 s delay.
	second := readSpawn()
	if err := wire.WriteFrame(server, wire.Frame{Opcode: 3, Body: second.Body}); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestScheduledPopulationCannotRunUnderStaticProfile(t *testing.T) {
	o := populationOptions(t, true)
	o.Profile = "world-source-lifecycle-lab-v1"
	if err := o.validate(); err == nil {
		t.Fatal("time gates leaked into static profile")
	}
}

func TestControlledProfileCannotReuseAnUncontrolledRuntime(t *testing.T) {
	o := populationOptions(t, true)
	o.Profile = "world-controlled-source-lifecycle-lab-v1"
	if o.validate() == nil {
		t.Fatal("control profile accepted a runtime without source bindings")
	}
}
