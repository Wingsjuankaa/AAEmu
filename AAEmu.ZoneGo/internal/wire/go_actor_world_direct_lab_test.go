package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"testing"
)

func worldDirectWireFixture() (WorldDirectCommand, WorldDirectResult) {
	owner := WorldDirectLife{Token: 10, ContextRevision: 2, ID: 200, Kind: GoActorNPC, Stats: GoActorStatContext{0x42c80000, 0x42fa0000, 0x3f800000, 0x3fa00000}}
	source := WorldDirectLife{Token: 11, ContextRevision: 2, ID: 100, Kind: GoActorCharacter, Stats: GoActorStatContext{0x43160000, 0x42c80000, 0x3fc00000, 0x3f800000}}
	for i := range owner.SnapshotSHA256 {
		owner.SnapshotSHA256[i] = 0xaa
		source.SnapshotSHA256[i] = 0xbb
	}
	c := WorldDirectCommand{ZoneID: 129, InstanceID: 7, Epoch: 2000, Sequence: 1, Amount: 7, Owner: owner, Counterpart: source}
	b, _ := EncodeWorldDirectCommand(c)
	v := WorldDirectResult{ZoneID: 129, InstanceID: 7, Epoch: 2000, Sequence: 1, TableRevision: 1, Amount: 7, Owner: owner, Counterpart: source, RequestSHA256: sha256.Sum256(b[:]), After: [3]int32{12, 0, 0}, AfterTotal: 12, Arithmetic: WorldDirectArithmetic{0x41280000, 0x41480000, 10, 12}, Created: true}
	return c, v
}
func TestWorldDirectWireGolden(t *testing.T) {
	c, v := worldDirectWireFixture()
	b, e := EncodeWorldDirectCommand(c)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b[:])
	if hex.EncodeToString(h[:]) != "5bde4a21fa9571dfa294115971c2dc22d7f6f81f99a4ce686bacec39e1fc2ac9" {
		t.Fatalf("command layout: %x", h)
	}
	got, e := DecodeWorldDirectCommand(b[:])
	if e != nil || got != c {
		t.Fatalf("command roundtrip %+v %v", got, e)
	}
	rb, e := EncodeWorldDirectResult(v)
	if e != nil {
		t.Fatal(e)
	}
	h = sha256.Sum256(rb[:])
	if hex.EncodeToString(h[:]) != "46173bf764427afd54ec3051c7f3b863b3f6919ff77e2308b740ea85cd008570" {
		t.Fatalf("result layout: %x", h)
	}
	rv, e := DecodeWorldDirectResult(rb[:])
	if e != nil || rv != v {
		t.Fatalf("result roundtrip %+v %v", rv, e)
	}
	if binary.LittleEndian.Uint64(rb[32:40]) != 0 || binary.LittleEndian.Uint64(rb[40:48]) != 1 || binary.LittleEndian.Uint32(rb[280:284]) != 1 {
		t.Fatal("revision/created offsets")
	}
	// ActorV1 feature equality remains conservative; the new body does not
	// grant a capability or redefine an actor-only Hello.
	hello := GoActorHello{Kind: 1, ZoneID: 129, Features: GoActorFeaturesV1}
	if hello.Validate() != nil {
		t.Fatal("V1 invalid")
	}
	hello.Features = 0x1f
	if hello.Validate() == nil {
		t.Fatal("V1 accepted new bit")
	}
}
func TestWorldDirectWireRejectFraming(t *testing.T) {
	c, v := worldDirectWireFixture()
	cb, _ := EncodeWorldDirectCommand(c)
	rb, _ := EncodeWorldDirectResult(v)
	for _, item := range []struct {
		b      []byte
		decode func([]byte) error
	}{{cb[:], func(b []byte) error { _, e := DecodeWorldDirectCommand(b); return e }}, {rb[:], func(b []byte) error { _, e := DecodeWorldDirectResult(b); return e }}} {
		for n := 0; n < len(item.b); n++ {
			if item.decode(item.b[:n]) == nil {
				t.Fatalf("accepted truncation%d", n)
			}
		}
		if item.decode(append(append([]byte{}, item.b...), 0)) == nil {
			t.Fatal("accepted suffix")
		}
		for _, off := range []int{0, 7, 8, 10, 12, 15} {
			b := append([]byte{}, item.b...)
			b[off] ^= 0x80
			if item.decode(b) == nil {
				t.Fatalf("accepted header mutation%d", off)
			}
		}
	}
	for _, off := range []int{52, 53, 54, 55, 77, 78, 79, 149, 150, 151} {
		b := cb
		b[off] = 1
		if _, e := DecodeWorldDirectCommand(b[:]); !errors.Is(e, ErrWorldDirectWireLab) || !errors.Is(e, ErrBody) {
			t.Fatalf("reserved%d %v", off, e)
		}
	}
	for _, off := range []int{109, 110, 111, 181, 182, 183, 281, 282, 283} {
		b := rb
		b[off] = 1
		if _, e := DecodeWorldDirectResult(b[:]); e == nil {
			t.Fatalf("reserved result%d", off)
		}
	}
	b := rb
	binary.LittleEndian.PutUint32(b[280:284], 2)
	if _, e := DecodeWorldDirectResult(b[:]); e == nil {
		t.Fatal("unknown flags")
	}
}
func TestWorldDirectWireLifeAndCounters(t *testing.T) {
	base, _ := worldDirectWireFixture()
	mutations := []func(*WorldDirectCommand){func(c *WorldDirectCommand) { c.ZoneID = 0 }, func(c *WorldDirectCommand) { c.Epoch = 0 }, func(c *WorldDirectCommand) { c.Epoch = 1 << 63 }, func(c *WorldDirectCommand) { c.Sequence = 0 }, func(c *WorldDirectCommand) { c.Sequence = 1 << 63 }, func(c *WorldDirectCommand) { c.ExpectedTableRevision = GoActorMaxCounter }, func(c *WorldDirectCommand) { c.Owner.Kind = GoActorCharacter }, func(c *WorldDirectCommand) { c.Counterpart.Kind = 2 }, func(c *WorldDirectCommand) { c.Owner.Token = 0 }, func(c *WorldDirectCommand) { c.Counterpart.Token = 1 << 63 }, func(c *WorldDirectCommand) { c.Owner.ID = 0 }, func(c *WorldDirectCommand) { c.Counterpart.ID = 0x1000000 }, func(c *WorldDirectCommand) { c.Owner.ContextRevision = 1 }, func(c *WorldDirectCommand) { c.Counterpart.ContextRevision = 1 << 63 }, func(c *WorldDirectCommand) { c.Counterpart.ID = c.Owner.ID }, func(c *WorldDirectCommand) { c.Owner.Stats.AggroGetterBits = 0x7fc00000 }, func(c *WorldDirectCommand) { c.Counterpart.Stats.IncomingGetterBits = 0x7f800000 }, func(c *WorldDirectCommand) { c.Owner.Stats.AggroFactorBits = 0 }, func(c *WorldDirectCommand) { c.Counterpart.Stats.IncomingFactorBits = 0x80000000 }}
	for i, m := range mutations {
		c := base
		m(&c)
		b, e := EncodeWorldDirectCommand(c)
		if e == nil || b != [WorldDirectCommandBytes]byte{} {
			t.Fatalf("invalid%d emitted bytes", i)
		}
	}
	c := base
	c.Counterpart = c.Owner
	c.Sequence = GoActorMaxCounter
	c.ExpectedTableRevision = GoActorMaxCounter - 1
	c.InstanceID = math.MaxUint32
	c.Amount = math.MinInt32
	if _, e := EncodeWorldDirectCommand(c); e != nil {
		t.Fatalf("valid self/extreme scalar %v", e)
	}
}
func TestWorldDirectWireRawWordsAndOwnership(t *testing.T) {
	c, _ := worldDirectWireFixture()
	c.Owner.Stats = GoActorStatContext{0x80000000, 0xc2c80000, 0x80000000, 0xbf800000}
	c.Amount = -7
	b, e := EncodeWorldDirectCommand(c)
	if e != nil {
		t.Fatal(e)
	}
	original := b
	got, e := DecodeWorldDirectCommand(b[:])
	if e != nil || got != c {
		t.Fatal("signed raw bits changed", e)
	}
	for i := range b {
		b[i] ^= 0xff
	}
	if got != c {
		t.Fatal("decoded value aliases input")
	}
	if c.Owner.Stats.AggroGetterBits != 0x80000000 {
		t.Fatal("encoder mutated input")
	}
	got.Owner.SnapshotSHA256[0] = 0
	if original[80] != 0xaa {
		t.Fatal("digest alias")
	}
	// Existing zero-valued row and newly created zero row are distinguishable.
	_, v := worldDirectWireFixture()
	v.Before = [3]int32{}
	v.After = [3]int32{}
	v.AfterTotal = 0
	v.Arithmetic = WorldDirectArithmetic{0x80000000, 0x80000000, 0, 0}
	v.Created = false
	rb, e := EncodeWorldDirectResult(v)
	if e != nil {
		t.Fatal(e)
	}
	out, e := DecodeWorldDirectResult(rb[:])
	if e != nil || out != v {
		t.Fatal("zero result", e)
	}
	rb[88] = 0
	if out.Owner.Token != 10 {
		t.Fatal("result alias")
	}
}
func TestWorldDirectWireResultConsistency(t *testing.T) {
	_, base := worldDirectWireFixture()
	bad := []func(*WorldDirectResult){func(v *WorldDirectResult) { v.TableRevision = 2 }, func(v *WorldDirectResult) { v.PreviousTableRevision = GoActorMaxCounter }, func(v *WorldDirectResult) { v.Before[1] = 1 }, func(v *WorldDirectResult) { v.After[2] = 1 }, func(v *WorldDirectResult) { v.AfterTotal = 13 }, func(v *WorldDirectResult) { v.BeforeTotal = 1 }, func(v *WorldDirectResult) { v.Before = [3]int32{1, 0, 0}; v.BeforeTotal = 1 }, func(v *WorldDirectResult) { v.After[0] = 13; v.AfterTotal = 13 }, func(v *WorldDirectResult) { v.Arithmetic.SourceProductBits = 0x7f800000 }, func(v *WorldDirectResult) { v.Arithmetic.IncomingProductBits = 0x7fc00000 }, func(v *WorldDirectResult) { v.Arithmetic.SourceTruncated = 11 }, func(v *WorldDirectResult) { v.Arithmetic.IncomingProductBits = 0x4f000000 }}
	for i, m := range bad {
		v := base
		m(&v)
		b, e := EncodeWorldDirectResult(v)
		if e == nil || b != [WorldDirectResultBytes]byte{} {
			t.Fatalf("result%d emitted invalid bytes", i)
		}
	}
	v := base
	v.Created = false
	v.PreviousTableRevision = GoActorMaxCounter - 1
	v.TableRevision = GoActorMaxCounter
	v.Before = [3]int32{math.MinInt32, 0, 0}
	v.BeforeTotal = math.MinInt32
	v.Arithmetic = WorldDirectArithmetic{0xcf000000, 0xcf000000, math.MinInt32, math.MinInt32}
	v.After = [3]int32{}
	v.AfterTotal = 0
	b, e := EncodeWorldDirectResult(v)
	if e != nil {
		t.Fatal("signed endpoint/wrap", e)
	}
	got, e := DecodeWorldDirectResult(b[:])
	if e != nil || got != v {
		t.Fatal("wrapped roundtrip", e)
	}
	// It is NOT this stateless codec's job to prove a SHA or arithmetic result
	// belongs to an outstanding command. That admission remains in coordinator.
	v = base
	v.RequestSHA256 = [32]byte{}
	v.Amount = 99
	if _, e := EncodeWorldDirectResult(v); e != nil {
		t.Fatal("codec invented liveness/correlation check", e)
	}
}
func TestWorldDirectWireZeroAlloc(t *testing.T) {
	c, v := worldDirectWireFixture()
	cb, _ := EncodeWorldDirectCommand(c)
	rb, _ := EncodeWorldDirectResult(v)
	if n := testing.AllocsPerRun(100, func() {
		a, e := EncodeWorldDirectCommand(c)
		if e != nil {
			panic(e)
		}
		x, e := DecodeWorldDirectCommand(cb[:])
		if e != nil || x != c || a != cb {
			panic("command")
		}
		b, e := EncodeWorldDirectResult(v)
		if e != nil {
			panic(e)
		}
		y, e := DecodeWorldDirectResult(rb[:])
		if e != nil || y != v || b != rb {
			panic("result")
		}
	}); n != 0 {
		t.Fatalf("allocs%v", n)
	}
}
func FuzzWorldDirectWireLab(f *testing.F) {
	c, v := worldDirectWireFixture()
	cb, _ := EncodeWorldDirectCommand(c)
	rb, _ := EncodeWorldDirectResult(v)
	f.Add(cb[:])
	f.Add(rb[:])
	f.Add([]byte{})
	f.Add(make([]byte, 200))
	f.Add(make([]byte, 288))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1024 {
			return
		}
		saved := append([]byte(nil), b...)
		if c, e := DecodeWorldDirectCommand(b); e == nil {
			out, e := EncodeWorldDirectCommand(c)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("command roundtrip")
			}
		}
		if v, e := DecodeWorldDirectResult(b); e == nil {
			out, e := EncodeWorldDirectResult(v)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("result roundtrip")
			}
		}
		if !bytes.Equal(saved, b) {
			t.Fatal("input mutated")
		}
	})
}
