package actorpeer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func testOptions() Options {
	return Options{Hello: wire.GoActorHello{Kind: 1, ZoneID: 129, InstanceID: 7, Features: wire.GoActorFeaturesV1}, Capacity: 4, HandshakeTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second}
}
func testACK(o Options) wire.GoActorHello { h := o.Hello; h.Kind = 2; h.Epoch = 77; return h }
func testFixture(t testing.TB, path, expected, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != expected {
		t.Fatal("fixture SHA")
	}
	var j struct {
		Fixtures []struct {
			Name string `json:"name"`
			Body string `json:"body_hex"`
		}
	}
	if e = json.Unmarshal(b, &j); e != nil {
		t.Fatal(e)
	}
	for _, r := range j.Fixtures {
		if r.Name == name {
			v, e := hex.DecodeString(r.Body)
			if e != nil {
				t.Fatal(e)
			}
			return v
		}
	}
	t.Fatal("fixture absent", name)
	return nil
}
func testPlayer(t testing.TB) []byte {
	return testFixture(t, "../wire/testdata/player-fixtures.json", "806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2", "player-default")
}
func testNPC(t testing.TB) []byte {
	// Explicit hybrid transport fixture: same ambient normalization as the
	// existing entity tests. These edits are not claimed as C# or retail bytes.
	b := testFixture(t, "../entity/testdata/entity-fixtures.json", "35541d23226229f70f704428164e0b9261f6d0e17eb4e6924ce9bf7ca2febb83", "npc-appearance-3")
	b[4], b[5] = 0, 0
	binary.LittleEndian.PutUint16(b[6:], 0)
	clear(b[8:31])
	clear(b[len(b)-9:])
	return b
}
func testPool(t testing.TB) *entity.Registry {
	t.Helper()
	c, e := catalog.Load("../entity/testdata/content.zgpack", "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485")
	if e != nil {
		t.Fatal(e)
	}
	v, e := entity.NewContent(c)
	if e != nil {
		t.Fatal(e)
	}
	r, e := entity.NewRegistry(v, []entity.Spawn{{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 0xf0e1d2c3, Scale: 1.25, X: -123.25, Y: 456.5, Z: 78.125}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Start(); e != nil {
		t.Fatal(e)
	}
	return r
}
func testBegin(body []byte, id uint32, kind wire.GoActorKind, token uint64) wire.GoActorContext {
	return wire.GoActorContext{Operation: wire.GoActorBegin, Epoch: 77, Token: token, Revision: 1, ID: id, Kind: kind, SnapshotSHA256: sha256.Sum256(body), Stats: wire.GoActorStatContext{AggroGetterBits: math.Float32bits(100), IncomingGetterBits: math.Float32bits(100), AggroFactorBits: math.Float32bits(1), IncomingFactorBits: math.Float32bits(1)}}
}
func contextFrame(t testing.TB, c wire.GoActorContext) wire.Frame {
	t.Helper()
	b, e := wire.EncodeGoActorContext(c)
	if e != nil {
		t.Fatal(e)
	}
	return wire.Frame{Opcode: wire.GoActorContextOpcode, Body: b[:]}
}

type running struct {
	peer     net.Conn
	result   chan error
	events   chan Event
	finished chan struct{}
	cancel   context.CancelFunc
}

func startConn(t *testing.T, o Options, client, server net.Conn) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{peer: server, result: make(chan error, 1), events: make(chan Event, 64), finished: make(chan struct{}), cancel: cancel}
	prior := o.Observe
	o.Observe = func(e Event) {
		r.events <- e
		if prior != nil {
			prior(e)
		}
	}
	server.SetDeadline(time.Now().Add(3 * time.Second))
	go func() { defer close(r.finished); r.result <- Run(ctx, client, o) }()
	t.Cleanup(func() {
		cancel()
		server.Close()
		select {
		case <-r.finished:
		case <-time.After(3 * time.Second):
			t.Error("Run leaked after cleanup")
		}
	})
	return r
}
func start(t *testing.T, o Options) *running { a, b := net.Pipe(); return startConn(t, o, a, b) }
func (r *running) event(t testing.TB, kind string) Event {
	t.Helper()
	select {
	case e := <-r.events:
		if e.Kind != kind {
			t.Fatal("event order", kind, e)
		}
		return e
	case <-time.After(3 * time.Second):
		t.Fatal("event timeout", kind)
		return Event{}
	}
}
func (r *running) wait(t testing.TB) error {
	t.Helper()
	select {
	case e := <-r.result:
		return e
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return")
		return nil
	}
}
func write(t testing.TB, c net.Conn, f wire.Frame) {
	t.Helper()
	if e := wire.WriteFrame(c, f); e != nil {
		t.Fatal(e)
	}
}
func hello(t testing.TB, r *running, o Options) {
	t.Helper()
	f, e := wire.ReadFrame(r.peer)
	if e != nil {
		t.Fatal(e)
	}
	h, e := wire.DecodeGoActorHello(f.Body)
	if e != nil || f.Opcode != wire.GoActorHelloOpcode || h != o.Hello {
		t.Fatal(h, e)
	}
}
func handshake(t testing.TB, r *running, o Options) {
	t.Helper()
	hello(t, r, o)
	b, e := wire.EncodeGoActorHello(testACK(o))
	if e != nil {
		t.Fatal(e)
	}
	write(t, r.peer, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: b[:]})
	r.event(t, EventReady)
}
func receipt(t testing.TB, r *running, c wire.GoActorContext) {
	t.Helper()
	f, e := wire.ReadFrame(r.peer)
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.DecodeGoActorReceipt(f.Body)
	if e != nil || f.Opcode != wire.GoActorReceiptOpcode || v.Status != wire.GoActorAccepted || v.Operation != c.Operation || v.Token != c.Token || v.Revision != c.Revision || v.ID != c.ID || v.Kind != c.Kind || v.SnapshotSHA256 != c.SnapshotSHA256 {
		t.Fatal("receipt", v, e)
	}
}
func assertClosed(t testing.TB, r *running) {
	t.Helper()
	e := r.event(t, EventClosed)
	if !e.Summary.Closed || e.Summary.Players != 0 || e.Summary.NPCs != 0 || e.Summary.Pending != 0 || e.HasActor || e.HasReceipt {
		t.Fatal("cleanup event", e)
	}
}

func TestRunPipeLifecycleAndDetachedEvents(t *testing.T) {
	o := testOptions()
	r := start(t, o)
	handshake(t, r, o)
	body := testPlayer(t)
	c := testBegin(body, 1698, wire.GoActorCharacter, 1)
	write(t, r.peer, contextFrame(t, c))
	e := r.event(t, EventContext)
	if e.HasReceipt || e.HasActor || e.Summary.Pending != 1 || e.Summary.Players != 0 {
		t.Fatal("BEGIN admitted", e)
	}
	r.peer.SetReadDeadline(time.Now().Add(15 * time.Millisecond))
	if _, e := wire.ReadFrame(r.peer); e == nil {
		t.Fatal("BEGIN emitted success ACK")
	}
	r.peer.SetReadDeadline(time.Now().Add(3 * time.Second))
	write(t, r.peer, wire.Frame{Opcode: 7, Body: body})
	receipt(t, r, c)
	live := r.event(t, EventSnapshot)
	if !live.HasActor || !live.HasReceipt || live.Actor.Player.ID != 1698 || live.Actor.NPC.ID != 0 {
		t.Fatal(live)
	}
	original := live.Actor.Ref
	live.Actor.Player.Name = "changed"
	c.Operation = wire.GoActorUpdate
	c.Revision = 2
	c.Stats.AggroGetterBits = math.Float32bits(150)
	c.Stats.AggroFactorBits = math.Float32bits(1.5)
	write(t, r.peer, contextFrame(t, c))
	receipt(t, r, c)
	updated := r.event(t, EventContext)
	if !updated.HasActor || updated.Actor.Player.Name != "Jugador ñ" || updated.Actor.Player.HP != 1234500 || updated.Actor.Context != c {
		t.Fatal("update/alias", updated)
	}
	c.Operation = wire.GoActorRetire
	c.Revision = 3
	c.Stats = wire.GoActorStatContext{}
	write(t, r.peer, contextFrame(t, c))
	receipt(t, r, c)
	if e := r.event(t, EventContext); e.HasActor || e.Summary.Players != 0 {
		t.Fatal(e)
	}
	c = testBegin(body, 1698, wire.GoActorCharacter, 2)
	write(t, r.peer, contextFrame(t, c))
	r.event(t, EventContext)
	write(t, r.peer, wire.Frame{Opcode: 7, Body: body})
	receipt(t, r, c)
	next := r.event(t, EventSnapshot)
	if next.Actor.Ref == original || next.Actor.Ref.WorldToken != 2 {
		t.Fatal("old life", next)
	}
	r.peer.Close()
	if e := r.wait(t); !errors.Is(e, io.EOF) {
		t.Fatal(e)
	}
	assertClosed(t, r)
	// A new adapter invocation with even the same LAB epoch cannot reuse its
	// local actor reference. The old transport/owner is already closed.
	second := start(t, o)
	handshake(t, second, o)
	c = testBegin(body, 1698, wire.GoActorCharacter, 1)
	write(t, second.peer, contextFrame(t, c))
	second.event(t, EventContext)
	write(t, second.peer, wire.Frame{Opcode: 7, Body: body})
	receipt(t, second, c)
	if got := second.event(t, EventSnapshot); got.Actor.Ref.LocalSession == original.LocalSession || got.Actor.Ref == original {
		t.Fatal("reference crossed reconnect", got)
	}
	second.peer.Close()
	second.wait(t)
	assertClosed(t, second)
}

func TestRunTCPFragmentedACKAndCoalescedFrames(t *testing.T) {
	l, e := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	l.SetDeadline(time.Now().Add(3 * time.Second))
	client, e := net.DialTimeout("tcp", l.Addr().String(), 3*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	server, e := l.Accept()
	if e != nil {
		client.Close()
		t.Fatal(e)
	}
	o := testOptions()
	r := startConn(t, o, client, server)
	hello(t, r, o)
	body := testPlayer(t)
	c := testBegin(body, 1698, wire.GoActorCharacter, 1)
	a, _ := wire.EncodeGoActorHello(testACK(o))
	var b bytes.Buffer
	wire.WriteFrame(&b, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: a[:]})
	wire.WriteFrame(&b, contextFrame(t, c))
	wire.WriteFrame(&b, wire.Frame{Opcode: 7, Body: body})
	raw := b.Bytes()
	for at := 0; at < len(raw); {
		n := 17
		if at == 0 {
			n = 1
		}
		n = min(n, len(raw)-at)
		if _, e = server.Write(raw[at : at+n]); e != nil {
			t.Fatal(e)
		}
		at += n
	}
	receipt(t, r, c)
	r.event(t, EventReady)
	r.event(t, EventContext)
	ev := r.event(t, EventSnapshot)
	if ev.Actor.Player.BodySHA256 != sha256.Sum256(body) {
		t.Fatal(ev)
	}
	server.Close()
	if e = r.wait(t); !errors.Is(e, io.EOF) {
		t.Fatal(e)
	}
	assertClosed(t, r)
}

func TestRunOptionsAndHandshakeFailClosed(t *testing.T) {
	for name, change := range map[string]func(*Options){"kind": func(o *Options) { o.Hello.Kind = 2 }, "scope": func(o *Options) { o.Hello.ZoneID = 0 }, "features": func(o *Options) { o.Hello.Features = 0 }, "capacity0": func(o *Options) { o.Capacity = 0 }, "capacityHigh": func(o *Options) { o.Capacity = 10001 }, "handshake0": func(o *Options) { o.HandshakeTimeout = 0 }, "writeNegative": func(o *Options) { o.WriteTimeout = -1 }, "readTooSmall": func(o *Options) { o.ReadTimeout = MinTimeout - 1 }, "readTooLarge": func(o *Options) { o.ReadTimeout = MaxTimeout + 1 }} {
		t.Run(name, func(t *testing.T) {
			o := testOptions()
			change(&o)
			a, b := net.Pipe()
			defer b.Close()
			if e := Run(context.Background(), a, o); !errors.Is(e, ErrOptions) {
				t.Fatal(e)
			}
			if _, e := wire.ReadFrame(b); !errors.Is(e, io.EOF) {
				t.Fatal("invalid options sent bytes", e)
			}
		})
	}
	a, b := net.Pipe()
	defer b.Close()
	if e := Run(nil, a, testOptions()); !errors.Is(e, ErrOptions) {
		t.Fatal(e)
	}
	if e := Run(context.Background(), nil, testOptions()); !errors.Is(e, ErrOptions) {
		t.Fatal(e)
	}
	for _, bad := range []string{"opcode", "request", "assignment", "reserved-feature", "truncated"} {
		t.Run(bad, func(t *testing.T) {
			o := testOptions()
			r := start(t, o)
			hello(t, r, o)
			a := testACK(o)
			opcode := wire.GoActorHelloOpcode
			switch bad {
			case "opcode":
				opcode = 7
			case "request":
				a = o.Hello
			case "assignment":
				a.InstanceID++
			case "reserved-feature":
			case "truncated":
			}
			v, _ := wire.EncodeGoActorHello(a)
			raw := v[:]
			if bad == "reserved-feature" {
				raw[20] = 0
			}
			if bad == "truncated" {
				raw = raw[:31]
			}
			wire.WriteFrame(r.peer, wire.Frame{Opcode: opcode, Body: raw})
			if e := r.wait(t); e == nil {
				t.Fatal("bad ACK accepted")
			}
			assertClosed(t, r)
			if _, e := wire.ReadFrame(r.peer); e == nil {
				t.Fatal("unexpected ACK")
			}
		})
	}
}

func TestRunCoreErrorsNeverFabricateReceipts(t *testing.T) {
	for _, mode := range []string{"unknown", "malformed-context", "without-begin", "wrong-digest", "wrong-kind", "old-epoch", "capacity", "maximum-frame"} {
		t.Run(mode, func(t *testing.T) {
			o := testOptions()
			o.Capacity = 1
			r := start(t, o)
			handshake(t, r, o)
			body := testPlayer(t)
			c := testBegin(body, 1698, wire.GoActorCharacter, 1)
			switch mode {
			case "unknown":
				write(t, r.peer, wire.Frame{Opcode: 8, Body: []byte{0xa2, 6, 0}})
			case "malformed-context":
				f := contextFrame(t, c)
				f.Body[45] = 1
				write(t, r.peer, f)
			case "without-begin":
				write(t, r.peer, wire.Frame{Opcode: 7, Body: body})
			case "maximum-frame":
				write(t, r.peer, wire.Frame{Opcode: 7, Body: make([]byte, wire.MaxBodyBytes)})
			case "old-epoch":
				c.Epoch++
				write(t, r.peer, contextFrame(t, c))
			default:
				if mode == "wrong-digest" {
					c.SnapshotSHA256[0] ^= 1
				}
				if mode == "wrong-kind" {
					c.Kind = wire.GoActorNPC
				}
				write(t, r.peer, contextFrame(t, c))
				r.event(t, EventContext)
				if mode == "capacity" {
					c.ID++
					c.Token++
					write(t, r.peer, contextFrame(t, c))
				} else {
					write(t, r.peer, wire.Frame{Opcode: 7, Body: body})
				}
			}
			if e := r.wait(t); e == nil {
				t.Fatal("core error accepted")
			}
			assertClosed(t, r)
			if _, e := wire.ReadFrame(r.peer); !errors.Is(e, io.EOF) {
				t.Fatal("fabricated receipt", e)
			}
		})
	}
}

type failWriteConn struct {
	net.Conn
	fail atomic.Bool
}

var errWrite = errors.New("injected write error")

func (c *failWriteConn) Write(b []byte) (int, error) {
	if c.fail.Load() {
		return 0, errWrite
	}
	return c.Conn.Write(b)
}

type failDeadlineConn struct {
	net.Conn
	fail atomic.Bool
}

func (c *failDeadlineConn) SetReadDeadline(d time.Time) error {
	if c.fail.Load() {
		return errWrite
	}
	return c.Conn.SetReadDeadline(d)
}
func TestRunCancellationDeadlinesAndObserverPanic(t *testing.T) {
	t.Run("cancel-blocked-Hello", func(t *testing.T) {
		r := start(t, testOptions())
		r.cancel()
		if e := r.wait(t); !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	})
	t.Run("cancel-idle", func(t *testing.T) {
		o := testOptions()
		o.ReadTimeout = MaxTimeout
		r := start(t, o)
		handshake(t, r, o)
		r.cancel()
		if e := r.wait(t); !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
		assertClosed(t, r)
	})
	t.Run("handshake-timeout", func(t *testing.T) {
		o := testOptions()
		o.HandshakeTimeout = 25 * time.Millisecond
		r := start(t, o)
		hello(t, r, o)
		e := r.wait(t)
		var n net.Error
		if !errors.As(e, &n) || !n.Timeout() {
			t.Fatal(e)
		}
		assertClosed(t, r)
	})
	t.Run("Hello-write-timeout", func(t *testing.T) {
		o := testOptions()
		o.WriteTimeout = 25 * time.Millisecond
		r := start(t, o) // Peer deliberately does not read Hello.
		e := r.wait(t)
		var n net.Error
		if !errors.As(e, &n) || !n.Timeout() {
			t.Fatal(e)
		}
		assertClosed(t, r)
	})
	t.Run("read-timeout", func(t *testing.T) {
		o := testOptions()
		o.ReadTimeout = 25 * time.Millisecond
		r := start(t, o)
		handshake(t, r, o)
		e := r.wait(t)
		var n net.Error
		if !errors.As(e, &n) || !n.Timeout() {
			t.Fatal(e)
		}
		assertClosed(t, r)
	})
	t.Run("deadline-error", func(t *testing.T) {
		o := testOptions()
		a, b := net.Pipe()
		fault := &failDeadlineConn{Conn: a}
		o.Observe = func(e Event) {
			if e.Kind == EventReady {
				fault.fail.Store(true)
			}
		}
		r := startConn(t, o, fault, b)
		handshake(t, r, o)
		if e := r.wait(t); !errors.Is(e, errWrite) {
			t.Fatal(e)
		}
		assertClosed(t, r)
	})
	for _, injected := range []bool{false, true} {
		t.Run(map[bool]string{false: "write-timeout", true: "write-error"}[injected], func(t *testing.T) {
			o := testOptions()
			o.WriteTimeout = 25 * time.Millisecond
			a, b := net.Pipe()
			fault := &failWriteConn{Conn: a}
			r := startConn(t, o, fault, b)
			handshake(t, r, o)
			fault.fail.Store(injected)
			body := testPlayer(t)
			c := testBegin(body, 1698, wire.GoActorCharacter, 1)
			write(t, r.peer, contextFrame(t, c))
			r.event(t, EventContext)
			write(t, r.peer, wire.Frame{Opcode: 7, Body: body})
			e := r.wait(t)
			if injected {
				if !errors.Is(e, errWrite) {
					t.Fatal(e)
				}
			} else {
				var n net.Error
				if !errors.As(e, &n) || !n.Timeout() {
					t.Fatal(e)
				}
			}
			assertClosed(t, r)
		})
	}
	t.Run("observer-panic", func(t *testing.T) {
		o := testOptions()
		o.NPCPool = testPool(t)
		o.Observe = func(e Event) {
			if e.Kind == EventReady {
				panic("observer")
			}
		}
		r := start(t, o)
		hello(t, r, o)
		v, _ := wire.EncodeGoActorHello(testACK(o))
		write(t, r.peer, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: v[:]})
		r.event(t, EventReady)
		if e := r.wait(t); !errors.Is(e, ErrObserver) {
			t.Fatal(e)
		}
		assertClosed(t, r)
		if _, e := entity.NewGoActorSession(o.Hello, testACK(o), o.Capacity, o.NPCPool); e == nil {
			t.Fatal("pool remained reusable")
		}
	})
	t.Run("observer-panic-after-commit", func(t *testing.T) {
		o := testOptions()
		o.NPCPool = testPool(t)
		o.Observe = func(e Event) {
			if e.Kind == EventSnapshot {
				panic("committed observer")
			}
		}
		r := start(t, o)
		handshake(t, r, o)
		body := testPlayer(t)
		c := testBegin(body, 1698, wire.GoActorCharacter, 1)
		write(t, r.peer, contextFrame(t, c))
		r.event(t, EventContext)
		write(t, r.peer, wire.Frame{Opcode: 7, Body: body})
		receipt(t, r, c)
		if v := r.event(t, EventSnapshot); !v.HasActor || !v.HasReceipt {
			t.Fatal(v)
		}
		if e := r.wait(t); !errors.Is(e, ErrObserver) {
			t.Fatal(e)
		}
		assertClosed(t, r)
		if _, e := wire.ReadFrame(r.peer); !errors.Is(e, io.EOF) {
			t.Fatal("observer kept transport alive", e)
		}
		if _, e := entity.NewGoActorSession(o.Hello, testACK(o), o.Capacity, o.NPCPool); e == nil {
			t.Fatal("observer left pool reusable")
		}
	})
}

func TestRunContextDeadlineBoundsHello(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, a, testOptions()) }()
	select {
	case e := <-done:
		var timeout net.Error
		if !errors.Is(e, context.DeadlineExceeded) && !(errors.As(e, &timeout) && timeout.Timeout()) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		cancel()
		b.Close()
		t.Fatal("context did not interrupt Hello write")
	}
}

func TestRunTruncatedFramesRevokeOwner(t *testing.T) {
	for _, partial := range [][]byte{{96}, {98, 0, 1, 0x7f, 1, 2, 3}} {
		t.Run(hex.EncodeToString(partial), func(t *testing.T) {
			o := testOptions()
			o.NPCPool = testPool(t)
			r := start(t, o)
			handshake(t, r, o)
			if _, e := r.peer.Write(partial); e != nil {
				t.Fatal(e)
			}
			r.peer.Close()
			if e := r.wait(t); !errors.Is(e, io.ErrUnexpectedEOF) {
				t.Fatal(e)
			}
			assertClosed(t, r)
			if _, e := entity.NewGoActorSession(o.Hello, testACK(o), o.Capacity, o.NPCPool); e == nil {
				t.Fatal("truncated frame retained pool")
			}
		})
	}
}

func TestRunNPCPoolCloseAndUnclaimedHandshake(t *testing.T) {
	o := testOptions()
	o.NPCPool = testPool(t)
	r := start(t, o)
	handshake(t, r, o)
	body := testNPC(t)
	n, e := entity.DecodeNPC(body)
	if e != nil {
		t.Fatal(e)
	}
	c := testBegin(body, n.ID, wire.GoActorNPC, 1)
	write(t, r.peer, contextFrame(t, c))
	r.event(t, EventContext)
	write(t, r.peer, wire.Frame{Opcode: 2, Body: body})
	receipt(t, r, c)
	ev := r.event(t, EventSnapshot)
	if !ev.HasActor || ev.Actor.NPC.ID != n.ID || ev.Actor.Player.ID != 0 || o.NPCPool.Summary().Created != 1 {
		t.Fatal(ev)
	}
	r.peer.Close()
	r.wait(t)
	assertClosed(t, r)
	if o.NPCPool.Summary().Live != 0 || o.NPCPool.Summary().Pending != 0 {
		t.Fatal("owned pool cleanup")
	}
	if _, e = entity.NewGoActorSession(o.Hello, testACK(o), o.Capacity, o.NPCPool); e == nil {
		t.Fatal("ended pool reclaimed")
	}
	t.Run("preflight-fail-close", func(t *testing.T) {
		o := testOptions()
		o.NPCPool = testPool(t)
		r := start(t, o)
		handshake(t, r, o)
		body := testNPC(t)
		body[0] ^= 1
		n, e := entity.DecodeNPC(body)
		if e != nil {
			t.Fatal(e)
		}
		c := testBegin(body, n.ID, wire.GoActorNPC, 1)
		write(t, r.peer, contextFrame(t, c))
		r.event(t, EventContext)
		write(t, r.peer, wire.Frame{Opcode: 2, Body: body})
		if e = r.wait(t); e == nil || !strings.Contains(e.Error(), "no matching World spawn request") {
			t.Fatal(e)
		}
		assertClosed(t, r)
		if o.NPCPool.Summary().Created != 0 {
			t.Fatal("preflight consumed request")
		}
	})
	t.Run("unclaimed", func(t *testing.T) {
		o := testOptions()
		o.NPCPool = testPool(t)
		r := start(t, o)
		hello(t, r, o)
		r.peer.Close()
		r.wait(t)
		assertClosed(t, r)
		if o.NPCPool.Summary().Pending != 1 {
			t.Fatal("unclaimed pool mutated")
		}
		s, e := entity.NewGoActorSession(o.Hello, testACK(o), o.Capacity, o.NPCPool)
		if e != nil {
			t.Fatal(e)
		}
		s.Close()
	})
}
