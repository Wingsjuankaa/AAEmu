package worker

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/gametime"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func persistentActorOptions(t *testing.T) Options {
	t.Helper()
	// The second placement is deliberately absent from the saved list. A fully
	// seeded clock must not turn this persistent-only proof into normal spawning.
	scene := "spawner\n    spawnerId 30\n    spawnAreaType point\n    spawnerType 16\n    points\n        point\n            pos ( x 1, y 2, z 3 )\n            zRot 0\n" +
		"spawner\n    spawnerId 31\n    spawnAreaType point\n    spawnerType 14\n    points\n        point\n            pos ( x 4, y 5, z 6 )\n            zRot 0\n"
	o := signalOptions(t, scene)
	source := persistentOptions(t)
	o.Join, o.WorldDefinition = source.Join, source.WorldDefinition
	o.Profile = "world-persistent-lifecycle-lab-v1"
	o.LabRetireAfter, o.HeartbeatInterval = 20*time.Millisecond, 5*time.Millisecond
	return o
}

func TestPersistentActorsRequireExactProfileSourceAndFreshControlledRuntimeBeforeDial(t *testing.T) {
	if err := persistentActorOptions(t).validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Options){
		func(o *Options) { o.WorldDefinition = nil },
		func(o *Options) { o.DynamicPopulation = nil },
		func(o *Options) { o.Join.ZoneID = 242 },
		func(o *Options) { o.LabRetireAfter = 0 },
		func(o *Options) { o.Profile = "world-spawner-signal-lab-v1" },
		func(o *Options) { o.DynamicPopulation.Start(0) },
	} {
		o := persistentActorOptions(t)
		mutate(&o)
		dials := 0
		err := RunMany(context.Background(), []Options{o}, func(context.Context, wire.Join) (net.Conn, error) {
			dials++
			return nil, errors.New("must not dial")
		})
		if err == nil || dials != 0 {
			t.Fatal("invalid persistent actor profile dialed", dials, err)
		}
	}
}

func TestPersistentSessionRestoresBeforeTicksAndDrainsLateRejection(t *testing.T) {
	o := persistentActorOptions(t)
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	events := make(chan Event, 128)
	o.Observe = func(e Event) { events <- e }
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, o) }()
	if _, err := wire.ReadFrame(server); err != nil {
		t.Fatal(err)
	}
	// Split the list so even a fully seeded game clock cannot announce early.
	row := []byte{0, 1}
	row = binary.LittleEndian.AppendUint32(row, 30)
	row = binary.LittleEndian.AppendUint32(row, 701)
	row = append(row, 1)
	for _, f := range []wire.Frame{
		{Body: accepted()}, {Opcode: bootstrap.FactionList, Body: make([]byte, 5)},
		{Opcode: bootstrap.RelationList, Body: make([]byte, 5)},
		{Opcode: bootstrap.SpawnerList, Body: row},
		{Opcode: gametime.WZWorldUTC, Body: make([]byte, 4)}, detailedClock(23, 0),
		{Opcode: bootstrap.SpawnerList, Body: []byte{1, 0}},
	} {
		if err := wire.WriteFrame(server, f); err != nil {
			t.Fatal(err)
		}
	}
	var request wire.Frame
	for request.Opcode != 2 {
		f, err := wire.ReadFrame(server)
		if err != nil {
			t.Fatal(err)
		}
		if f.Opcode != wire.ZWHeartbeat && f.Opcode != 2 {
			t.Fatal("unexpected traffic", f)
		}
		request = f
	}
	var restored, stopped bool
	for !stopped {
		if f, err := wire.ReadFrame(server); err != nil || f.Opcode != wire.ZWHeartbeat {
			t.Fatal("extra announcement from ordinary population or retry", f, err)
		}
		for len(events) != 0 {
			e := <-events
			if e.Kind == "persistent_population_restored" {
				if restored || e.PersistentRestore == nil || e.PersistentRestore.Announced != 1 || e.PersistentRestore.SavedNPCMatches != 1 || e.PersistentRestore.Rows != 1 || !e.Bootstrap.Complete {
					t.Fatal("restoration did not follow complete bootstrap", e)
				}
				restored = true
			} else if e.PersistentRestore != nil {
				t.Fatal("restoration summary repeated", e)
			}
			if e.RuntimePopulation != nil && e.RuntimePopulation.Stopping {
				stopped = true
			}
		}
	}
	if !restored {
		t.Fatal("no restoration evidence")
	}
	if err := wire.WriteFrame(server, wire.Frame{Opcode: 3, Body: request.Body}); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case e := <-events:
			if e.Kind != "npc_lab_retired" {
				continue
			}
			if e.Entities.Requested != 1 || e.Entities.Rejected != 1 || e.Entities.Pending != 0 || e.Entities.Live != 0 || e.RuntimePopulation.ReservedUnits != 0 || e.RuntimePopulation.FreeSlots != e.RuntimePopulation.ActorCapacity {
				t.Fatal("persistent request leaked after late rejection", e)
			}
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			return
		case err := <-done:
			t.Fatal("session ended before drain", err)
		case <-ctx.Done():
			t.Fatal("persistent actor drain timed out")
		}
	}
}
