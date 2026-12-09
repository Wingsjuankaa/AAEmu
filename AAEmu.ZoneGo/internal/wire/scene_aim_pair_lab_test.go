package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func aimWireGoldenLab(t *testing.T) ([]byte, []byte, []byte) {
	t.Helper()
	data, err := os.ReadFile("testdata/scene-aim-pair-lab.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Request     string `json:"request_hex"`
		Available   string `json:"available_hex"`
		Unavailable string `json:"unavailable_hex"`
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	decode := func(s string) []byte {
		b, e := hex.DecodeString(s)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	return decode(fixture.Request), decode(fixture.Available), decode(fixture.Unavailable)
}

func TestSceneAimWireIndependentCrossLanguageGoldenLab(t *testing.T) {
	qb, available, unavailable := aimWireGoldenLab(t)
	q, err := DecodeAimPairRequestLab(qb)
	if err != nil {
		t.Fatal(err)
	}
	b, err := EncodeAimPairRequestLab(q)
	if err != nil || string(b[:]) != string(qb) {
		t.Fatal("request words", err)
	}
	if q.Sequence <= 1<<43 || q.Ticket.ActorEpoch <= 1<<42 || q.TargetRevision <= 1<<47 {
		t.Fatal("wide identity truncated", q)
	}
	for _, raw := range [][]byte{available, unavailable} {
		r, err := DecodeAimPairResponseLab(raw)
		if err != nil || r.Request != q || r.RequestSHA256 != sha256.Sum256(qb) {
			t.Fatal(r, err)
		}
		got, err := EncodeAimPairResponseLab(r)
		if err != nil || string(got[:]) != string(raw) {
			t.Fatal("response words", err)
		}
	}
}

func TestSceneAimWireRejectsMalformedAtomicLab(t *testing.T) {
	qb, available, unavailable := aimWireGoldenLab(t)
	for n := 0; n < len(qb); n++ {
		if q, e := DecodeAimPairRequestLab(qb[:n]); e == nil || q != (AimPairRequestLab{}) {
			t.Fatal("request truncation", n)
		}
	}
	for n := 0; n < len(available); n++ {
		if r, e := DecodeAimPairResponseLab(available[:n]); e == nil || r != (AimPairResponseLab{}) {
			t.Fatal("response truncation", n)
		}
	}
	for _, at := range []int{0, 8, 10, 12, 36, 48, 72, 92, 93, 140, 141, 176, 184, 192} {
		raw := append([]byte(nil), qb...)
		switch at {
		case 48, 72, 176, 184:
			clear(raw[at : at+8])
		case 192:
			clear(raw[192:224])
		case 92:
			raw[at] = 0
		case 140:
			raw[at] = 1
		case 36:
			raw[at]++
		default:
			raw[at] ^= 0xff
		}
		if q, e := DecodeAimPairRequestLab(raw); e == nil || q != (AimPairRequestLab{}) {
			t.Fatal("request malformed", at, q, e)
		}
	}
	for _, change := range []func([]byte){
		func(b []byte) { b[10] = 0 }, func(b []byte) { clear(b[224:256]) }, func(b []byte) { b[224] ^= 1 }, func(b []byte) { b[288] = 0 }, func(b []byte) { b[290] = 1 }, func(b []byte) { b[329] = 4 },
		func(b []byte) { binary.LittleEndian.PutUint32(b[280:], 0x7fc00000) }, func(b []byte) { binary.LittleEndian.PutUint32(b[284:], 0) }, func(b []byte) { clear(b[292:296]) },
	} {
		raw := append([]byte(nil), available...)
		change(raw)
		if r, e := DecodeAimPairResponseLab(raw); e == nil || r != (AimPairResponseLab{}) {
			t.Fatal("response malformed", r, e)
		}
	}
	unavailable[256] = 1
	if _, e := DecodeAimPairResponseLab(unavailable); e == nil {
		t.Fatal("unavailable union retained shapes")
	}
}
