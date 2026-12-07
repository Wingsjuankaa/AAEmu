// Package actorpeer adapts an explicitly selected private actor connection to
// the typed actor core. It does not negotiate a legacy World/Zone connection.
package actorpeer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrOptions = errors.New("invalid actor peer options")
var ErrProtocol = errors.New("invalid actor peer phase or opcode")
var ErrObserver = errors.New("actor peer observer panicked")

const (
	MinTimeout            = time.Millisecond
	MaxTimeout            = time.Hour
	EventReady            = "ready"
	EventContext          = "context"
	EventSnapshot         = "snapshot"
	EventClosed           = "closed"
	EventWorldDirect      = "world_direct"
	EventWorldThreatFacts = "world_threat_facts"
	EventActorObservation = "actor_observation"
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
	NPCSlots                                    *entity.GoNPCSlotPool // Explicit reusable H4 admission; mutually exclusive with NPCPool.
	HandshakeTimeout, WriteTimeout, ReadTimeout time.Duration
	Observe                                     func(Event)
	WorldDirect                                 *aggro.WorldDirectLimitsLab
	WorldFacts                                  *aggro.WorldThreatFactsLimitsLab
}

// Event contains detached values only. Context/snapshot events follow a
// successful core operation and, when required, successful receipt writing.
// They do not prove remote receipt processing. Closed follows local cleanup.
// Observe runs synchronously and must return promptly; cancellation interrupts
// network waits, not arbitrary callback code.
type Event struct {
	Kind                string
	Summary             entity.GoActorSessionSummary
	Actor               entity.GoActorView
	HasActor            bool
	Receipt             wire.GoActorReceipt
	HasReceipt          bool
	WorldDirect         wire.WorldDirectResult                 `json:",omitzero"`
	HasWorldDirect      bool                                   `json:",omitzero"`
	WorldDirectReplayed bool                                   `json:",omitzero"`
	Threat              entity.GoWorldDirectSummary            `json:",omitzero"`
	WorldFactsAck       wire.WorldThreatAck                    `json:",omitzero"`
	HasWorldFacts       bool                                   `json:",omitzero"`
	WorldFactsReplayed  bool                                   `json:",omitzero"`
	WorldFacts          entity.GoWorldThreatFactsSummary       `json:",omitzero"`
	WorldThreatOwner    aggro.WorldThreatFactsOwnerSnapshotLab `json:",omitzero"`
	ObservationAck      wire.ActorObservationAck               `json:",omitzero"`
	HasObservation      bool                                   `json:",omitzero"`
	ObservationReplayed bool                                   `json:",omitzero"`
	Observation         entity.GoActorObservationView          `json:",omitzero"`
	ObservationSequence uint64                                 `json:",omitzero"`
}

func (o Options) validate() error {
	if o.NPCSlots != nil && (o.NPCPool != nil || o.Hello.Profile != wire.GoActorProfileWorldStateV4) {
		return ErrOptions
	}
	if o.Hello.Validate() != nil || o.Hello.Kind != 1 || o.Capacity < 1 || o.Capacity > 10000 {
		return ErrOptions
	}
	if (o.Hello.Profile == wire.GoActorProfileWorldDirectV2) != (o.WorldDirect != nil) {
		return ErrOptions
	}
	if (o.Hello.Profile == wire.GoActorProfileWorldThreatFactsV3 || o.Hello.Profile == wire.GoActorProfileWorldStateV4) != (o.WorldFacts != nil) {
		return ErrOptions
	}
	if l := o.WorldDirect; l != nil && (l.MaxOwners < 1 || l.MaxOwners > 10000 || l.MaxRowsPerOwner < 1 || l.MaxRowsPerOwner > 128 || l.MaxRelations < 1 || l.MaxRelations > 4096) {
		return ErrOptions
	}
	if l := o.WorldFacts; l != nil && (l.MaxOwners < 1 || l.MaxOwners > 10000 || l.MaxRowsPerOwner < 1 || l.MaxRowsPerOwner > 128 || l.MaxRelations < 1 || l.MaxRelations > 4096) {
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
	if options.WorldDirect != nil {
		limits := *options.WorldDirect
		options.WorldDirect = &limits
	}
	if options.WorldFacts != nil {
		limits := *options.WorldFacts
		options.WorldFacts = &limits
	}
	if ctx == nil || options.validate() != nil {
		return ErrOptions
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	var owner *entity.GoActorSession
	var direct *entity.GoWorldDirectCoordinator
	var facts *entity.GoWorldThreatFactsCoordinator
	defer func() {
		// Close transport before callbacks, even if an observer panics/blocks.
		conn.Close()
		if owner != nil {
			owner.Close()
		}
		if options.Observe == nil {
			return // Cleanup above is mandatory; only diagnostics are optional.
		}
		summary := entity.GoActorSessionSummary{Closed: true}
		if owner != nil {
			summary = owner.Summary()
		}
		event := Event{Kind: EventClosed, Summary: summary}
		if direct != nil {
			event.Threat = direct.Summary()
		}
		if facts != nil {
			event.WorldFacts = facts.Summary()
			event.ObservationSequence = facts.ObservationSequence()
		}
		if e := observe(options.Observe, event); err == nil {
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
	if options.NPCSlots != nil {
		owner, e = entity.NewGoActorSessionWithNPCSlots(options.Hello, ack, options.Capacity, options.NPCSlots)
	} else {
		owner, e = entity.NewGoActorSession(options.Hello, ack, options.Capacity, options.NPCPool)
	}
	if e != nil {
		return e
	}
	if options.WorldDirect != nil {
		direct, e = entity.NewGoWorldDirectCoordinator(owner, *options.WorldDirect)
		if e != nil {
			return e
		}
	}
	if options.WorldFacts != nil {
		facts, e = entity.NewGoWorldThreatFactsCoordinator(owner, *options.WorldFacts)
		if e != nil {
			return e
		}
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if options.Observe != nil {
		ready := Event{Kind: EventReady, Summary: owner.Summary()}
		if direct != nil {
			ready.Threat = direct.Summary()
		}
		if facts != nil {
			ready.WorldFacts = facts.Summary()
		}
		if e = observe(options.Observe, ready); e != nil {
			return e
		}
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
		if frame.Opcode == wire.WorldDirectCommandOpcode {
			if direct == nil {
				return fmt.Errorf("%w: World Direct not negotiated", ErrProtocol)
			}
			command, decodeErr := wire.DecodeWorldDirectCommand(frame.Body)
			if decodeErr != nil {
				return decodeErr
			}
			result, replayed, applyErr := direct.ApplyDirect(command)
			if applyErr != nil {
				return applyErr
			}
			encoded, encodeErr := wire.EncodeWorldDirectResult(result)
			if encodeErr != nil {
				return encodeErr
			}
			if e = conn.SetWriteDeadline(deadline(ctx, options.WriteTimeout)); e != nil {
				return ioFailure(ctx, "Direct result deadline", e)
			}
			if e = wire.WriteFrame(conn, wire.Frame{Opcode: wire.WorldDirectResultOpcode, Body: encoded[:]}); e != nil {
				return ioFailure(ctx, "Direct result write", e)
			}
			if options.Observe != nil {
				actor, present := owner.Lookup(command.Owner.ID)
				if e = observe(options.Observe, Event{Kind: EventWorldDirect, Summary: owner.Summary(), Actor: actor, HasActor: present,
					WorldDirect: result, HasWorldDirect: true, WorldDirectReplayed: replayed, Threat: direct.Summary()}); e != nil {
					return e
				}
			}
			continue
		}
		if frame.Opcode == wire.ActorObservationOpcode {
			if facts == nil || options.Hello.Profile != wire.GoActorProfileWorldStateV4 {
				return fmt.Errorf("%w: actor observations not negotiated", ErrProtocol)
			}
			snapshot, decodeErr := wire.DecodeActorObservation(frame.Body)
			if decodeErr != nil {
				return decodeErr
			}
			result, replayed, applyErr := facts.ApplyActorObservation(snapshot)
			if applyErr != nil {
				return applyErr
			}
			encoded, encodeErr := wire.EncodeActorObservationAck(result)
			if encodeErr != nil {
				return encodeErr
			}
			if e = conn.SetWriteDeadline(deadline(ctx, options.WriteTimeout)); e != nil {
				return ioFailure(ctx, "observation ACK deadline", e)
			}
			if e = wire.WriteFrame(conn, wire.Frame{Opcode: wire.ActorObservationAckOpcode, Body: encoded[:]}); e != nil {
				return ioFailure(ctx, "observation ACK write", e)
			}
			actor, present := owner.Lookup(snapshot.Actor.ID)
			if !present {
				return fmt.Errorf("%w: committed observation lost actor", ErrProtocol)
			}
			stored, valid := facts.Observation(actor.Ref)
			if !valid {
				return fmt.Errorf("%w: committed observation absent", ErrProtocol)
			}
			if options.Observe != nil {
				if e = observe(options.Observe, Event{Kind: EventActorObservation, Summary: owner.Summary(), Actor: actor, HasActor: true,
					ObservationAck: result, HasObservation: true, ObservationReplayed: replayed, Observation: stored,
					ObservationSequence: facts.ObservationSequence(), WorldFacts: facts.Summary()}); e != nil {
					return e
				}
			}
			continue
		}
		if frame.Opcode == wire.WorldThreatFactsSnapshotOpcode {
			if facts == nil {
				return fmt.Errorf("%w: World facts not negotiated", ErrProtocol)
			}
			snapshot, decodeErr := wire.DecodeWorldThreatSnapshot(frame.Body)
			if decodeErr != nil {
				return decodeErr
			}
			result, replayed, applyErr := facts.ApplyWorldSnapshot(snapshot)
			if applyErr != nil {
				return applyErr
			}
			encoded, encodeErr := wire.EncodeWorldThreatAck(result)
			if encodeErr != nil {
				return encodeErr
			}
			if e = conn.SetWriteDeadline(deadline(ctx, options.WriteTimeout)); e != nil {
				return ioFailure(ctx, "facts ACK deadline", e)
			}
			if e = wire.WriteFrame(conn, wire.Frame{Opcode: wire.WorldThreatFactsAckOpcode, Body: encoded[:]}); e != nil {
				return ioFailure(ctx, "facts ACK write", e)
			}
			actor, present := owner.Lookup(snapshot.Owner.ID)
			if !present {
				return fmt.Errorf("%w: committed facts lost actor", ErrProtocol)
			}
			if options.Observe != nil {
				stored, snapshotErr := facts.ThreatSnapshot(actor.Ref)
				if snapshotErr != nil {
					return snapshotErr
				}
				if e = observe(options.Observe, Event{Kind: EventWorldThreatFacts, Summary: owner.Summary(), Actor: actor, HasActor: true,
					WorldFactsAck: result, HasWorldFacts: true, WorldFactsReplayed: replayed, WorldFacts: facts.Summary(), WorldThreatOwner: stored}); e != nil {
					return e
				}
			} else if e = facts.ValidateThreatOwner(actor.Ref); e != nil {
				return e
			}
			continue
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
			if facts != nil {
				receipt, has, e = facts.ApplyContext(c)
			} else if direct == nil {
				receipt, has, e = owner.ApplyContext(c)
			} else {
				receipt, has, e = direct.ApplyContext(c)
			}
		case 7, 2:
			kind = EventSnapshot
			if facts != nil {
				receipt, e = facts.ApplySnapshot(frame)
			} else if direct == nil {
				receipt, e = owner.ApplySnapshot(frame)
			} else {
				receipt, e = direct.ApplySnapshot(frame)
			}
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
		if options.Observe != nil {
			actor, present := owner.Lookup(id)
			event := Event{Kind: kind, Summary: owner.Summary(), Actor: actor, HasActor: present, Receipt: receipt, HasReceipt: has}
			if direct != nil {
				event.Threat = direct.Summary()
			}
			if facts != nil {
				event.WorldFacts = facts.Summary()
			}
			if e = observe(options.Observe, event); e != nil {
				return e
			}
		}
	}
}
