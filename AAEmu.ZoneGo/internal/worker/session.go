// Package worker owns transport sessions for logical Zones. The current profile
// is laboratory-only: it deliberately cannot announce ZoneLoaded or run gameplay.
package worker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrUnsupported = errors.New("unsupported message in transport-lab-v1")

type Options struct {
	Join              wire.Join
	JoinTimeout       time.Duration
	WriteTimeout      time.Duration
	HeartbeatInterval time.Duration // Lab value, not an inferred native cadence.
	Observe           func(Event)
	WorldBootstrap    bool // Explicit laboratory profile; still never emits ZoneLoaded.
}

type Event struct {
	Kind       string
	ZoneID     int32
	InstanceID uint32
	Bootstrap  bootstrap.Summary
}

func (o Options) validate() error {
	if o.Join.ZoneID <= 0 || o.JoinTimeout <= 0 || o.WriteTimeout <= 0 || o.HeartbeatInterval <= 0 {
		return errors.New("positive Zone ID and explicit laboratory timeouts required")
	}
	return nil
}

// Run owns conn and closes it on every return. A child context and a joined reader
// goroutine ensure cancellation cannot leave background reads or sends behind.
func Run(ctx context.Context, conn net.Conn, opts Options) error {
	if conn == nil {
		return errors.New("nil zone connection")
	}
	defer conn.Close()
	if err := opts.validate(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	boot := bootstrap.New()
	emit := func(kind string) {
		if opts.Observe != nil {
			opts.Observe(Event{Kind: kind, ZoneID: opts.Join.ZoneID, InstanceID: opts.Join.InstanceID, Bootstrap: boot.Summary()})
		}
	}
	write := func(frame wire.Frame) error {
		if err := conn.SetWriteDeadline(time.Now().Add(opts.WriteTimeout)); err != nil {
			return err
		}
		return wire.WriteFrame(conn, frame)
	}
	// Close the connection even when cancellation arrives during a blocked write.
	watchDone := make(chan struct{})
	watchStopped := make(chan struct{})
	go func() {
		defer close(watchStopped)
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-watchDone:
		}
	}()
	defer func() { close(watchDone); <-watchStopped }()
	if err := write(opts.Join.Encode()); err != nil {
		return fmt.Errorf("send join: %w", err)
	}
	type received struct {
		frame wire.Frame
		err   error
	}
	incoming := make(chan received, 1)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			frame, err := wire.ReadFrame(conn)
			select {
			case incoming <- received{frame, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer func() { cancel(); _ = conn.Close(); <-readerDone }()
	joinTimer := time.NewTimer(opts.JoinTimeout)
	defer joinTimer.Stop()
	joinExpired := joinTimer.C
	var heartbeat *time.Ticker
	var heartbeatDue <-chan time.Time
	defer func() {
		if heartbeat != nil {
			heartbeat.Stop()
		}
	}()
	joined := false
	bootstrapReported := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-joinExpired:
			return errors.New("laboratory join timeout")
		case next := <-incoming:
			if next.err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("receive: %w", next.err)
			}
			if joined {
				if !opts.WorldBootstrap {
					return fmt.Errorf("%w: opcode 0x%04X", ErrUnsupported, next.frame.Opcode)
				}
				if err := boot.Apply(next.frame); err != nil {
					return err
				}
				if boot.Complete() && !bootstrapReported {
					bootstrapReported = true
					joinTimer.Stop()
					joinExpired = nil
					emit("world_bootstrap_complete")
				}
				continue
			}
			if next.frame.Opcode != wire.WZJoinResponse {
				return fmt.Errorf("%w: opcode 0x%04X joined=%t", ErrUnsupported, next.frame.Opcode, joined)
			}
			response, err := wire.DecodeJoinResponse(next.frame.Body)
			if err != nil {
				return err
			}
			if response.Reason != 0 {
				return fmt.Errorf("join rejected, reason %d", response.Reason)
			}
			joined = true
			joinTimer.Stop()
			if opts.WorldBootstrap {
				joinTimer.Reset(opts.JoinTimeout)
				joinExpired = joinTimer.C
			} else {
				joinExpired = nil
			}
			heartbeat = time.NewTicker(opts.HeartbeatInterval)
			heartbeatDue = heartbeat.C
			emit("transport_joined")
		case <-heartbeatDue:
			if err := write(wire.Frame{Opcode: wire.ZWHeartbeat}); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("heartbeat: %w", err)
			}
			emit("heartbeat_sent")
		}
	}
}

type Dial func(context.Context, wire.Join) (net.Conn, error)

// RunMany is a single-worker ownership group. Any session failure cancels and
// joins all siblings; this behavior is explicit until per-Zone recovery exists.
func RunMany(ctx context.Context, options []Options, dial Dial) error {
	if len(options) == 0 || dial == nil {
		return errors.New("zones and dialer required")
	}
	keys := make(map[[2]uint32]struct{}, len(options))
	for _, opts := range options {
		if err := opts.validate(); err != nil {
			return err
		}
		key := [2]uint32{uint32(opts.Join.ZoneID), opts.Join.InstanceID}
		if _, exists := keys[key]; exists {
			return errors.New("duplicate logical Zone in worker")
		}
		keys[key] = struct{}{}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, len(options))
	for _, opts := range options {
		go func(opts Options) {
			conn, err := dial(ctx, opts.Join)
			if err == nil {
				err = Run(ctx, conn, opts)
			}
			results <- err
		}(opts)
	}
	var first error
	for range options {
		err := <-results
		if first == nil {
			first = err
			cancel()
		}
	}
	return first
}
