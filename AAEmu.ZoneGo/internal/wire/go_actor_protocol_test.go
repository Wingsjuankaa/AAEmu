package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
)

func goProtocolVectors(t testing.TB) [][]byte {
	t.Helper()
	b, e := os.ReadFile("testdata/go-actor-protocol-fixtures.json")
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != "0b99acf737e87ba37da9a5b1c42ef899ee983d10f12be7d13cf2b24aa20c1000" {
		t.Fatal("C# protocol corpus hash")
	}
	type row struct {
		Body string `json:"body_hex"`
	}
	var corpus struct{ Hello, Contexts, Receipts []row }
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if len(corpus.Hello) != 2 || len(corpus.Contexts) != 3 || len(corpus.Receipts) < 3 {
		t.Fatal("corpus dimensions")
	}
	var out [][]byte
	for _, rows := range [][]row{corpus.Hello, corpus.Contexts, corpus.Receipts} {
		for _, r := range rows {
			raw, e := hex.DecodeString(r.Body)
			if e != nil {
				t.Fatal(e)
			}
			out = append(out, raw)
		}
	}
	return out
}

func TestGoActorProtocolCSharpGoldenAndOwnership(t *testing.T) {
	vectors := goProtocolVectors(t)
	for _, raw := range vectors {
		source := append([]byte(nil), raw...)
		switch len(raw) {
		case 32:
			h, e := DecodeGoActorHello(raw)
			if e != nil {
				t.Fatal(e)
			}
			b, e := EncodeGoActorHello(h)
			if e != nil || !bytes.Equal(b[:], source) {
				t.Fatal("hello", e)
			}
		case 96:
			c, e := DecodeGoActorContext(raw)
			if e != nil {
				t.Fatal(e)
			}
			for i := range raw {
				raw[i] ^= 255
			}
			b, e := EncodeGoActorContext(c)
			if e != nil || !bytes.Equal(b[:], source) {
				t.Fatal("context ownership", e)
			}
		case 80:
			r, e := DecodeGoActorReceipt(raw)
			if e != nil {
				t.Fatal(e)
			}
			for i := range raw {
				raw[i] ^= 255
			}
			b, e := EncodeGoActorReceipt(r)
			if e != nil || !bytes.Equal(b[:], source) {
				t.Fatal("receipt ownership", e)
			}
		default:
			t.Fatal("unrecognized vector length")
		}
	}
}

func TestGoActorProtocolWorldGetterRepresentation(t *testing.T) {
	b, e := os.ReadFile("testdata/player-fixtures.json")
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct {
		Cases []struct{ Out, In, FactorOut, FactorIn uint32 } `json:"unused"`
		Stats []struct {
			Out       uint32 `json:"outgoing_percent_bits"`
			In        uint32 `json:"incoming_percent_bits"`
			FactorOut uint32 `json:"outgoing_factor_bits"`
			FactorIn  uint32 `json:"incoming_factor_bits"`
		} `json:"stat_cases"`
	}
	if e = json.Unmarshal(b, &corpus); e != nil || len(corpus.Stats) != 5 {
		t.Fatal(e)
	}
	for _, v := range corpus.Stats {
		s := GoActorStatContext{v.Out, v.In, v.FactorOut, v.FactorIn}
		if e = s.Validate(); e != nil {
			t.Fatal("C# getters", v, e)
		}
	}
	for _, s := range []GoActorStatContext{{0x80000000, 0, 0x80000000, 0}, {0, 0x80000000, 0, 0x80000000}} {
		if e = s.Validate(); e != nil {
			t.Fatal("signed zero", e)
		}
	}
	s := GoActorStatContext{math.Float32bits(100), math.Float32bits(100), math.Float32bits(2), math.Float32bits(1)}
	if e = s.Validate(); !errors.Is(e, ErrGoActorProtocol) {
		t.Fatal("native delta interpretation admitted", e)
	}
	for _, bad := range []uint32{0x7f800000, 0xff800000, 0x7fc12345} {
		s := GoActorStatContext{bad, 0, 0, 0}
		if s.Validate() == nil {
			t.Fatal("nonfinite getter")
		}
	}
}

func TestGoActorProtocolRejectsMalformedAndCounterBoundaries(t *testing.T) {
	vectors := goProtocolVectors(t)
	for _, b := range vectors {
		for n := 0; n <= len(b); n++ {
			if n == len(b) {
				continue
			}
			bad := b[:n]
			switch len(b) {
			case 32:
				if v, e := DecodeGoActorHello(bad); !errors.Is(e, ErrGoActorProtocol) || v != (GoActorHello{}) {
					t.Fatal("hello prefix", n)
				}
			case 96:
				if v, e := DecodeGoActorContext(bad); !errors.Is(e, ErrGoActorProtocol) || v != (GoActorContext{}) {
					t.Fatal("context prefix", n)
				}
			case 80:
				if v, e := DecodeGoActorReceipt(bad); !errors.Is(e, ErrGoActorProtocol) || v != (GoActorReceipt{}) {
					t.Fatal("receipt prefix", n)
				}
			}
		}
	}
	base, e := DecodeGoActorContext(vectors[2])
	if e != nil {
		t.Fatal(e)
	}
	for name, mutate := range map[string]func(*GoActorContext){
		"epoch0": func(c *GoActorContext) { c.Epoch = 0 }, "epochHigh": func(c *GoActorContext) { c.Epoch = 1 << 63 }, "token0": func(c *GoActorContext) { c.Token = 0 }, "tokenHigh": func(c *GoActorContext) { c.Token = 1 << 63 },
		"beginRevision": func(c *GoActorContext) { c.Revision = 2 }, "id0": func(c *GoActorContext) { c.ID = 0 }, "idHigh": func(c *GoActorContext) { c.ID = 1 << 24 }, "kind": func(c *GoActorContext) { c.Kind = 2 }, "bothops": func(c *GoActorContext) { c.Operation = 3 },
		"update1": func(c *GoActorContext) { c.Operation = GoActorUpdate; c.Revision = 1 }, "updateLast": func(c *GoActorContext) { c.Operation = GoActorUpdate; c.Revision = GoActorMaxCounter },
		"retire1": func(c *GoActorContext) { c.Operation = GoActorRetire; c.Revision = 1; c.Stats = GoActorStatContext{} }, "retireNegativeZero": func(c *GoActorContext) {
			c.Operation = GoActorRetire
			c.Revision = 2
			c.Stats = GoActorStatContext{AggroGetterBits: 0x80000000}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := base
			mutate(&c)
			b, e := EncodeGoActorContext(c)
			if !errors.Is(e, ErrBody) || b != ([96]byte{}) {
				t.Fatal(e)
			}
		})
	}
	for _, offset := range []int{45, 46, 47} {
		b := append([]byte(nil), vectors[2]...)
		b[offset] = 1
		if _, e := DecodeGoActorContext(b); e == nil {
			t.Fatal("reserved", offset)
		}
	}
	last := base
	last.Operation = GoActorRetire
	last.Revision = GoActorMaxCounter
	last.Stats = GoActorStatContext{}
	if _, e := EncodeGoActorContext(last); e != nil {
		t.Fatal("retirement final revision", e)
	}
	for _, offset := range []int{8, 10, 12} {
		b := append([]byte(nil), vectors[2]...)
		binary.LittleEndian.PutUint16(b[offset:], 0xffff)
		if _, e := DecodeGoActorContext(b); e == nil {
			t.Fatal("header", offset)
		}
	}
}

func TestGoActorProtocolValueAccessAllocations(t *testing.T) {
	v := goProtocolVectors(t)
	h := v[1]
	c := v[2]
	r := v[len(v)-1]
	if n := testing.AllocsPerRun(100, func() {
		hh, e := DecodeGoActorHello(h)
		if e != nil {
			panic(e)
		}
		_, _ = EncodeGoActorHello(hh)
		cc, e := DecodeGoActorContext(c)
		if e != nil {
			panic(e)
		}
		_, _ = EncodeGoActorContext(cc)
		rr, e := DecodeGoActorReceipt(r)
		if e != nil {
			panic(e)
		}
		_, _ = EncodeGoActorReceipt(rr)
	}); n != 0 {
		t.Fatal("allocations", n)
	}
}

func FuzzGoActorProtocol(f *testing.F) {
	for _, b := range goProtocolVectors(f) {
		f.Add(b)
	}
	v2, err := EncodeGoActorHello(GoActorHello{Profile: GoActorProfileWorldDirectV2, Kind: 1, ZoneID: 129, InstanceID: 7, Features: GoActorWorldDirectFeaturesV2})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(v2[:])
	v3, err := EncodeGoActorHello(GoActorHello{Profile: GoActorProfileWorldThreatFactsV3, Kind: 1, ZoneID: 129, InstanceID: 7, Features: GoActorWorldThreatFactsFeaturesV3})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(v3[:])
	v4, err := EncodeGoActorHello(GoActorHello{Profile: GoActorProfileWorldStateV4, Kind: 1, ZoneID: 129, InstanceID: 0, Features: GoActorWorldStateFeaturesV4})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(v4[:])
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 256 {
			return
		}
		before := sha256.Sum256(b)
		if v, e := DecodeGoActorHello(b); e == nil {
			out, e := EncodeGoActorHello(v)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("hello canonical")
			}
		}
		if v, e := DecodeGoActorContext(b); e == nil {
			out, e := EncodeGoActorContext(v)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("context canonical")
			}
		}
		if v, e := DecodeGoActorReceipt(b); e == nil {
			out, e := EncodeGoActorReceipt(v)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("receipt canonical")
			}
		}
		if sha256.Sum256(b) != before {
			t.Fatal("mutation")
		}
	})
}
