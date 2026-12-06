package worker

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/control"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/gametime"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func signalOptions(t *testing.T, sceneText ...string) Options {
	t.Helper()
	load := func(path string) *catalog.Catalog {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(raw)
		c, err := catalog.Load(path, hex.EncodeToString(h[:]))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	amb := load("../entity/testdata/birth.zgpack")
	c, err := entity.NewContent(amb)
	if err != nil {
		t.Fatal(err)
	}
	b, err := control.New(load("../control/testdata/control.zgpack"), amb)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("spawner\n    spawnerId 30\n    spawnAreaType point\n    spawnerType 3\n    points\n        point\n            pos ( x 1, y 2, z 3 )\n            zRot 0\n")
	if len(sceneText) != 0 {
		raw = []byte(sceneText[0])
	}
	path := filepath.Join(t.TempDir(), "scene.g")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	scene, err := placement.Load(path, hex.EncodeToString(h[:]))
	if err != nil {
		t.Fatal(err)
	}
	p, err := entity.NewControlledPopulationRuntime(c, scene, b, 179)
	if err != nil {
		t.Fatal(err)
	}
	o := options()
	o.Profile, o.WorldBootstrap, o.EntityContent, o.DynamicPopulation = "world-spawner-signal-lab-v1", true, c, p
	o.LabRetireAfter, o.HeartbeatInterval = 5*time.Second, 10*time.Millisecond
	return o
}

func signalFrame(code byte) wire.Frame {
	b := make([]byte, 33)
	binary.LittleEndian.PutUint32(b, 30)
	b[4] = code
	return wire.Frame{Opcode: entity.WZNpcSpawnerEvent, Body: b}
}

func TestSignalSessionRearmsTimerRetainsPendingRepliesAndHonorsDisabledHandler(t *testing.T) {
	o := signalOptions(t)
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	events := make(chan Event, 1024)
	output := make(chan wire.Frame, 1024)
	o.Observe = func(e Event) { events <- e }
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, o) }()
	go func() {
		for {
			f, err := wire.ReadFrame(server)
			if err != nil {
				return
			}
			output <- f
		}
	}()
	write := func(f wire.Frame) {
		t.Helper()
		if err := wire.WriteFrame(server, f); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []wire.Frame{{Body: accepted()}, {Opcode: bootstrap.FactionList, Body: make([]byte, 5)}, {Opcode: bootstrap.RelationList, Body: make([]byte, 5)}, {Opcode: bootstrap.SpawnerList, Body: []byte{1, 0}}, {Opcode: gametime.WZWorldUTC, Body: make([]byte, 4)}, detailedClock(12, 0)} {
		write(f)
	}
	requests := func() []wire.Frame {
		t.Helper()
		var result []wire.Frame
		for len(result) < 3 {
			select {
			case f := <-output:
				if f.Opcode == 2 {
					result = append(result, f)
				} else if f.Opcode != wire.ZWHeartbeat && f.Opcode != wire.ZWJoin {
					t.Fatal("unexpected output", f)
				}
			case <-ctx.Done():
				t.Fatal("missing population announcements")
			}
		}
		return result
	}
	waitSignal := func(code byte, disposition string) Event {
		t.Helper()
		for {
			select {
			case e := <-events:
				if e.Kind != "spawner_signal_applied" {
					continue
				}
				if e.SpawnerSignal == nil || e.SpawnerSignal.Event.Code != code || e.SpawnerSignal.Plan.Disposition != disposition {
					t.Fatal(e)
				}
				return e
			case <-ctx.Done():
				t.Fatal("signal not dispatched")
			}
		}
	}
	first := requests()
	write(signalFrame(2))
	e := waitSignal(2, "accepted")
	if e.Entities.Pending != 3 || e.Entities.Removed != 0 || e.SpawnerSignal.After.Active {
		t.Fatal("deactivation lost pending identities", e)
	}
	for _, f := range first {
		write(wire.Frame{Opcode: 3, Body: f.Body})
	}
	write(signalFrame(1))
	waitSignal(1, "accepted")
	second := requests()
	write(signalFrame(4))
	e = waitSignal(4, "accepted")
	if e.Entities.Pending != 3 || e.SpawnerSignal.PolicyAfter.Enabled {
		t.Fatal(e)
	}
	for _, f := range second {
		write(wire.Frame{Opcode: 3, Body: f.Body})
	}
	write(signalFrame(1))
	waitSignal(1, "ignored_disabled")
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestColdControlProfileStillRejectsLiveSignalsAndEarlySignalFails(t *testing.T) {
	for _, early := range []bool{false, true} {
		o := signalOptions(t)
		if !early {
			o.Profile = "world-controlled-source-lifecycle-lab-v1"
		}
		o.HeartbeatInterval = time.Hour
		client, server := net.Pipe()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		done := make(chan error, 1)
		go func() { done <- Run(ctx, client, o) }()
		if _, err := wire.ReadFrame(server); err != nil {
			t.Fatal(err)
		}
		if err := wire.WriteFrame(server, wire.Frame{Body: accepted()}); err != nil {
			t.Fatal(err)
		}
		if err := wire.WriteFrame(server, signalFrame(2)); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err == nil {
			t.Fatal("signal escaped capability/bootstrap guard")
		}
		cancel()
		server.Close()
	}
}
