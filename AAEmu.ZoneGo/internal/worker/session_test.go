package worker

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func options() Options {
	return Options{Join: wire.Join{ZoneID: 179}, JoinTimeout: time.Second,
		WriteTimeout: time.Second, HeartbeatInterval: time.Millisecond}
}

func accepted() []byte {
	b := make([]byte, 20)
	b[2], b[4] = 1, 0x31
	return b
}

func TestSessionHeartbeatAndCancellation(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, options()) }()
	frame, err := wire.ReadFrame(server)
	if err != nil || frame.Opcode != wire.ZWJoin {
		t.Fatalf("join: %v", err)
	}
	if err := wire.WriteFrame(server, wire.Frame{Opcode: 0, Body: accepted()}); err != nil {
		t.Fatal(err)
	}
	frame, err = wire.ReadFrame(server)
	if err != nil || frame.Opcode != wire.ZWHeartbeat || len(frame.Body) != 0 {
		t.Fatalf("heartbeat: %+v %v", frame, err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("session reader/write did not stop")
	}
}

func TestSessionRejectsUnknownAndRepeatedJoin(t *testing.T) {
	for _, opcode := range []uint16{0x13, 0} {
		client, server := net.Pipe()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done := make(chan error, 1)
		opts := options()
		opts.HeartbeatInterval = time.Hour // No heartbeat contention on this protocol-negative test.
		go func() { done <- Run(ctx, client, opts) }()
		if _, err := wire.ReadFrame(server); err != nil {
			t.Fatal(err)
		}
		if err := wire.WriteFrame(server, wire.Frame{Body: accepted()}); err != nil {
			t.Fatal(err)
		}
		if err := wire.WriteFrame(server, wire.Frame{Opcode: opcode, Body: accepted()}); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, ErrUnsupported) {
			t.Fatalf("opcode %d: %v", opcode, err)
		}
		cancel()
		_ = server.Close()
	}
}

func TestSessionRejectsRefusedAndMalformedJoin(t *testing.T) {
	refused := accepted()
	refused[0] = 1
	for _, body := range [][]byte{refused, {0}, append(accepted(), 0)} {
		client, server := net.Pipe()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done := make(chan error, 1)
		go func() { done <- Run(ctx, client, options()) }()
		if _, err := wire.ReadFrame(server); err != nil {
			t.Fatal(err)
		}
		if err := wire.WriteFrame(server, wire.Frame{Body: body}); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err == nil {
			t.Fatal("accepted invalid/refused response")
		}
		cancel()
		_ = server.Close()
	}
}

func TestCancellationInterruptsBlockedWrite(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, options()) }()
	cancel() // Peer never reads the join. Run must still stop promptly.
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled session succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked write leaked")
	}
}

func TestGroupRejectsDuplicateBeforeDial(t *testing.T) {
	dials := 0
	err := RunMany(context.Background(), []Options{options(), options()}, func(context.Context, wire.Join) (net.Conn, error) {
		dials++
		return nil, errors.New("must not dial")
	})
	if err == nil || dials != 0 {
		t.Fatalf("duplicate: %v; dials %d", err, dials)
	}
}

func TestWorldBootstrapCompletesOnceAndRejectsUnknownLiveTraffic(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	opts := options()
	opts.WorldBootstrap = true
	opts.HeartbeatInterval = time.Hour
	events := make(chan Event, 8)
	opts.Observe = func(e Event) { events <- e }
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, opts) }()
	if _, err := wire.ReadFrame(server); err != nil {
		t.Fatal(err)
	}
	frames := []wire.Frame{
		{Opcode: wire.WZJoinResponse, Body: accepted()},
		{Opcode: bootstrap.FactionList, Body: make([]byte, 5)},
		{Opcode: bootstrap.RelationList, Body: make([]byte, 5)},
		{Opcode: bootstrap.SpawnerList, Body: []byte{1, 0}},
		{Opcode: bootstrap.WorldGameTime, Body: make([]byte, 4)},
		{Opcode: bootstrap.WorldGameTime, Body: make([]byte, 4)}, // Later clock updates are valid.
		{Opcode: 0xffff},
	}
	for _, frame := range frames {
		if err := wire.WriteFrame(server, frame); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; !errors.Is(err, bootstrap.ErrBootstrap) {
		t.Fatalf("unknown live traffic: %v", err)
	}
	close(events)
	complete := 0
	for e := range events {
		switch e.Kind {
		case "transport_joined":
		case "world_bootstrap_complete":
			complete++
			if !e.Bootstrap.Complete {
				t.Fatal("incomplete state announced")
			}
		default:
			t.Fatalf("unexpected event %q", e.Kind)
		}
	}
	if complete != 1 {
		t.Fatalf("bootstrap complete events: %d", complete)
	}
}

func TestWorldBootstrapHasDeadlineEvenAfterAcceptedJoin(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	opts := options()
	opts.WorldBootstrap = true
	opts.JoinTimeout = 20 * time.Millisecond
	opts.HeartbeatInterval = time.Hour
	done := make(chan error, 1)
	go func() { done <- Run(ctx, client, opts) }()
	if _, err := wire.ReadFrame(server); err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(server, wire.Frame{Opcode: wire.WZJoinResponse, Body: accepted()}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("missing bootstrap was not bounded independently: %v", err)
	}
}
