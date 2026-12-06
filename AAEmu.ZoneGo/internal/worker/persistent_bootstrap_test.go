package worker

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worlddef"
)

func persistentOptions(t *testing.T) Options {
	t.Helper()
	d, err := worlddef.Decode([]byte(`<World name="instance_hadir_farm" isInstance="0"><ZoneList><Zone id="241"/></ZoneList></World>`))
	if err != nil {
		t.Fatal(err)
	}
	o := options()
	o.Join.ZoneID = 241
	o.Join.InstanceID = 7001
	o.WorldBootstrap = true
	o.Profile = "world-persistent-bootstrap-lab-v1"
	o.WorldDefinition = d
	return o
}

func TestPersistentBootstrapRequiresSourceBoundLocalModeAndNoSimulation(t *testing.T) {
	if err := persistentOptions(t).validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Options){
		func(o *Options) { o.WorldDefinition = nil },
		func(o *Options) { o.Join.ZoneID = 242 },
		func(o *Options) { o.Profile = "world-bootstrap-lab-v1" },
		func(o *Options) { o.WorldBootstrap = false },
		func(o *Options) { o.LabRetireAfter = time.Second },
		func(o *Options) {
			o.WorldDefinition, _ = worlddef.Decode([]byte(`<World name="main_world" isInstance="1"><ZoneList><Zone id="241"/></ZoneList></World>`))
		},
	} {
		o := persistentOptions(t)
		mutate(&o)
		dials := 0
		err := RunMany(context.Background(), []Options{o}, func(context.Context, wire.Join) (net.Conn, error) { dials++; return nil, errors.New("must not dial") })
		if err == nil || dials != 0 {
			t.Fatal("invalid persistent capability dialed", err, dials)
		}
	}
}

func TestPersistentBootstrapPublishesOrderedSnapshotOnlyOnce(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	o := persistentOptions(t)
	o.HeartbeatInterval = time.Hour
	events := make(chan Event, 8)
	o.Observe = func(e Event) { events <- e }
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, o) }()
	if _, err := wire.ReadFrame(server); err != nil {
		t.Fatal(err)
	}
	body := []byte{1, 2}
	for _, row := range []bootstrap.Spawner{{ID: 70, Type: 202, State: 0}, {ID: 60, Type: 101, State: 1}} {
		body = binary.LittleEndian.AppendUint32(body, row.ID)
		body = binary.LittleEndian.AppendUint32(body, row.Type)
		body = append(body, row.State)
	}
	for _, frame := range []wire.Frame{
		{Opcode: wire.WZJoinResponse, Body: accepted()},
		{Opcode: bootstrap.FactionList, Body: make([]byte, 5)},
		{Opcode: bootstrap.RelationList, Body: make([]byte, 5)},
		{Opcode: bootstrap.SpawnerList, Body: body},
		{Opcode: bootstrap.WorldGameTime, Body: make([]byte, 4)},
		{Opcode: bootstrap.WorldGameTime, Body: make([]byte, 4)},
		{Opcode: 0xffff},
	} {
		if err := wire.WriteFrame(server, frame); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; !errors.Is(err, bootstrap.ErrBootstrap) {
		t.Fatal(err)
	}
	close(events)
	snapshots := 0
	for e := range events {
		if e.Kind != "world_bootstrap_complete" {
			if e.PersistentBootstrap != nil {
				t.Fatal("snapshot duplicated on unrelated event")
			}
			continue
		}
		snapshots++
		evidence := e.PersistentBootstrap
		if evidence == nil || evidence.World.Mode != worlddef.DedicatedLocal || evidence.World.XMLInstance != 0 || len(evidence.Rows) != 2 ||
			evidence.Rows[0] != (bootstrap.Spawner{ID: 70, Type: 202, State: 0}) || evidence.Rows[1] != (bootstrap.Spawner{ID: 60, Type: 101, State: 1}) {
			t.Fatal("source-bound snapshot differs", evidence)
		}
	}
	if snapshots != 1 {
		t.Fatal("bootstrap snapshot count", snapshots)
	}
}
