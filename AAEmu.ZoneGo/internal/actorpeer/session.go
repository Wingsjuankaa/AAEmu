// Package actorpeer adapts an explicitly selected private actor connection to
// the typed actor core. It does not negotiate a legacy World/Zone connection.
package actorpeer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrOptions = errors.New("invalid actor peer options")
var ErrProtocol = errors.New("invalid actor peer phase or opcode")
var ErrObserver = errors.New("actor peer observer panicked")

const (
	MinTimeout    = time.Millisecond
	MaxTimeout    = time.Hour
	EventReady    = "ready"
	EventContext  = "context"
	EventSnapshot = "snapshot"
	EventClosed   = "closed"
)

// Options are validated before any bytes are sent. Hello is a request (kind1,
// epoch0) for one exact assignment. ReadTimeout is an explicit idle limit,
// not a reconstructed native heartbeat. NPCPool must be fresh and exclusively
// handed over; the caller starts its pending requests without sending their
// legacy spawn frames on this actor-only connection.
type Options struct {
	Hello                                       wire.GoActorHello
	Capacity                                    int
	NPCPool                                     *entity.Registry
	HandshakeTimeout, WriteTimeout, ReadTimeout time.Duration
	Observe                                     func(Event)
}

// Event contains detached values only. Context/snapshot events follow a
// successful core operation and, when required, successful receipt writing.
// They do not prove remote receipt processing. Closed follows local cleanup.
// Observe runs synchronously and must return promptly; cancellation interrupts
// network waits, not arbitrary callback code.
type Event struct {
	Kind       string
	Summary    entity.GoActorSessionSummary
	Actor      entity.GoActorView
	HasActor   bool
	Receipt    wire.GoActorReceipt
	HasReceipt bool
}

func (o Options) validate() error {
	if o.Hello.Validate() != nil || o.Hello.Kind != 1 || o.Capacity < 1 || o.Capacity > 10000 {
		return ErrOptions
	}
	for _, d := range [...]time.Duration{o.HandshakeTimeout, o.WriteTimeout, o.ReadTimeout} {
		if d < MinTimeout || d > MaxTimeout {
			return ErrOptions
		}
	}
	return nil
}

func observe(f func(Event), event Event) (err error) {
	if f == nil {
		return nil
	}
	defer func() {
		if recover() != nil {
			err = ErrObserver
		}
	}()
	f(event)
	return nil
}

func deadline(ctx context.Context, limit time.Duration) time.Time {
	d := time.Now().Add(limit)
	if end, ok := ctx.Deadline(); ok && end.Before(d) {
		return end
	}
	return d
}

func ioFailure(ctx context.Context, phase string, err error) error {
	if cause := ctx.Err(); cause != nil {
		err = cause
	}
	return fmt.Errorf("actor peer %s: %w", phase, err)
}

// Run takes ownership of conn immediately, including on invalid options, and
// closes it on every return. It claims NPCPool only after a valid ACK and core
// construction; an unclaimed pool is untouched on handshake/options failure.
// After a claim, every exit closes the core and retires the owned pool.
//
// This profile fails closed on any read/write/schema/core/observer error. It
// never synthesizes a Rejected receipt: only receipts returned by the core
// after a successful operation are written. BEGIN alone has no success ACK.
// One receive loop owns all core calls. No session/pool pointer escapes via
// events. An EOF is returned as an error, with cleanup already completed.
func Run(ctx context.Context, conn net.Conn, options Options) (err error) {
	if conn == nil {
		return ErrOptions
	}
	defer conn.Close()
	if ctx == nil || options.validate() != nil {
		return ErrOptions
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	var owner *entity.GoActorSession
	defer func() {
		// Close transport before callbacks, even if an observer panics/blocks.
		conn.Close()
		summary := entity.GoActorSessionSummary{Closed: true}
		if owner != nil {
			owner.Close()
			summary = owner.Summary()
		}
		if e := observe(options.Observe, Event{Kind: EventClosed, Summary: summary}); err == nil {
			err = e
		}
	}()
	// AfterFunc is stopped or joined before returning. No receive goroutine or
	// per-frame watcher is created; cancellation closes blocked network I/O.
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { conn.Close(); close(done) })
	defer func() {
		if !stop() {
			<-done
		}
	}()
	handshakeEnd := deadline(ctx, options.HandshakeTimeout)
	if e := conn.SetDeadline(handshakeEnd); e != nil {
		return ioFailure(ctx, "handshake deadline", e)
	}
	helloWriteEnd := deadline(ctx, options.WriteTimeout)
	if handshakeEnd.Before(helloWriteEnd) {
		helloWriteEnd = handshakeEnd
	}
	if e := conn.SetWriteDeadline(helloWriteEnd); e != nil {
		return ioFailure(ctx, "Hello write deadline", e)
	}
	body, e := wire.EncodeGoActorHello(options.Hello)
	if e != nil {
		return e
	}
	if e = wire.WriteFrame(conn, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: body[:]}); e != nil {
		return ioFailure(ctx, "Hello write", e)
	}
	frame, e := wire.ReadFrame(conn)
	if e != nil {
		return ioFailure(ctx, "ACK read", e)
	}
	if frame.Opcode != wire.GoActorHelloOpcode {
		return fmt.Errorf("%w: expected Hello ACK", ErrProtocol)
	}
	ack, e := wire.DecodeGoActorHello(frame.Body)
	if e != nil {
		return e
	}
	if ack.Kind != 2 || ack.ZoneID != options.Hello.ZoneID || ack.InstanceID != options.Hello.InstanceID {
		return fmt.Errorf("%w: ACK assignment", ErrProtocol)
	}
	if e = conn.SetDeadline(time.Time{}); e != nil {
		return ioFailure(ctx, "clear handshake deadline", e)
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	owner, e = entity.NewGoActorSession(options.Hello, ack, options.Capacity, options.NPCPool)
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = observe(options.Observe, Event{Kind: EventReady, Summary: owner.Summary()}); e != nil {
		return e
	}
	for {
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = conn.SetReadDeadline(deadline(ctx, options.ReadTimeout)); e != nil {
			return ioFailure(ctx, "read deadline", e)
		}
		frame, e = wire.ReadFrame(conn)
		if e != nil {
			return ioFailure(ctx, "frame read", e)
		}
		var receipt wire.GoActorReceipt
		var has bool
		var id uint32
		kind := EventContext
		switch frame.Opcode {
		case wire.GoActorContextOpcode:
			c, decodeErr := wire.DecodeGoActorContext(frame.Body)
			if decodeErr != nil {
				return decodeErr
			}
			id = c.ID
			receipt, has, e = owner.ApplyContext(c)
		case 7, 2:
			kind = EventSnapshot
			receipt, e = owner.ApplySnapshot(frame)
			has, id = e == nil, receipt.ID
		default:
			return fmt.Errorf("%w: opcode %#x", ErrProtocol, frame.Opcode)
		}
		if e != nil {
			return e
		}
		if has {
			encoded, encodeErr := wire.EncodeGoActorReceipt(receipt)
			if encodeErr != nil {
				return encodeErr
			}
			if e = conn.SetWriteDeadline(deadline(ctx, options.WriteTimeout)); e != nil {
				return ioFailure(ctx, "receipt deadline", e)
			}
			if e = wire.WriteFrame(conn, wire.Frame{Opcode: wire.GoActorReceiptOpcode, Body: encoded[:]}); e != nil {
				return ioFailure(ctx, "receipt write", e)
			}
		}
		actor, present := owner.Lookup(id)
		if e = observe(options.Observe, Event{Kind: kind, Summary: owner.Summary(), Actor: actor, HasActor: present, Receipt: receipt, HasReceipt: has}); e != nil {
			return e
		}
	}
}
