package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func populationOptions(t *testing.T, scheduled ...bool) Options {
	t.Helper()
	path := "../entity/testdata/birth.zgpack"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	pack, err := catalog.Load(path, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(pack)
	if err != nil {
		t.Fatal(err)
	}
	sceneBytes := []byte("spawner\n    spawnerId 1\n    spawnAreaType point\n    spawnerType 1\n    points\n        point\n            pos ( x 1, y 2, z 3 )\n            zRot 0\n")
	timed := len(scheduled) > 0 && scheduled[0]
	if timed {
		sceneBytes = []byte(strings.ReplaceAll(strings.ReplaceAll(string(sceneBytes), "spawnerId 1\n", "spawnerId 14\n"), "spawnerType 1\n", "spawnerType 14\n"))
	}
	scenePath := filepath.Join(t.TempDir(), "scene.g")
	if err = os.WriteFile(scenePath, sceneBytes, 0600); err != nil {
		t.Fatal(err)
	}
	sum = sha256.Sum256(sceneBytes)
	scene, err := placement.Load(scenePath, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := entity.NewPopulationRuntime(content, scene, 179)
	if timed {
		runtime, err = entity.NewScheduledPopulationRuntime(content, scene, 179)
	}
	if err != nil {
		t.Fatal(err)
	}
	o := options()
	o.Profile = "world-source-lifecycle-lab-v1"
	if timed {
		o.Profile = "world-scheduled-lifecycle-lab-v1"
	}
	o.WorldBootstrap = true
	o.EntityContent = content
	o.DynamicPopulation = runtime
	o.LabRetireAfter = 20 * time.Millisecond
	o.HeartbeatInterval = 5 * time.Millisecond
	return o
}

func TestPopulationSessionStopsPendingRequestThenDrainsLateRejection(t *testing.T) {
	o := populationOptions(t)
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	events := make(chan Event, 64)
	o.Observe = func(e Event) { events <- e }
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, o) }()
	if _, err := wire.ReadFrame(server); err != nil {
		t.Fatal(err)
	}
	for _, f := range []wire.Frame{{Body: accepted()}, {Opcode: bootstrap.FactionList, Body: make([]byte, 5)}, {Opcode: bootstrap.RelationList, Body: make([]byte, 5)}, {Opcode: bootstrap.SpawnerList, Body: []byte{1, 0}}, {Opcode: bootstrap.WorldGameTime, Body: make([]byte, 4)}} {
		if err := wire.WriteFrame(server, f); err != nil {
			t.Fatal(err)
		}
	}
	var request wire.Frame
	for {
		f, err := wire.ReadFrame(server)
		if err != nil {
			t.Fatal(err)
		}
		if f.Opcode == 2 {
			request = f
			break
		}
		if f.Opcode != wire.ZWHeartbeat {
			t.Fatal("unexpected output", f.Opcode)
		}
	}
	stopping := false
	for !stopping {
		if f, err := wire.ReadFrame(server); err != nil || f.Opcode != wire.ZWHeartbeat {
			t.Fatal("pending request spawned extra traffic", f, err)
		}
		for len(events) > 0 {
			e := <-events
			if e.RuntimePopulation != nil && e.RuntimePopulation.Stopping {
				stopping = true
			}
		}
	}
	if err := wire.WriteFrame(server, wire.Frame{Opcode: 3, Body: request.Body}); err != nil {
		t.Fatal(err)
	}
	var retired Event
	for retired.Kind == "" {
		select {
		case e := <-events:
			if e.Kind == "npc_lab_retired" {
				retired = e
			}
		case err := <-done:
			t.Fatal("session ended before drain", err)
		case <-ctx.Done():
			t.Fatal("population failed to drain")
		}
	}
	if retired.Entities.Requested != 1 || retired.Entities.Rejected != 1 || retired.Entities.Live != 0 || retired.Entities.Pending != 0 || retired.RuntimePopulation.ReservedUnits != 0 || retired.RuntimePopulation.FreeSlots != retired.RuntimePopulation.ActorCapacity {
		t.Fatal(retired)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLogicalZonesCannotShareMutablePopulationRuntime(t *testing.T) {
	a := populationOptions(t)
	b := a
	b.Join.ZoneID++
	dials := 0
	err := RunMany(context.Background(), []Options{a, b}, func(context.Context, wire.Join) (net.Conn, error) { dials++; return nil, errors.New("must not dial") })
	if err == nil || dials != 0 {
		t.Fatal("mutable runtime was shared", err, dials)
	}
}
