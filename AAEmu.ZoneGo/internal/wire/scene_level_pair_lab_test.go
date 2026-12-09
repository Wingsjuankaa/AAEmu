package wire

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func levelWireGoldenLab(t *testing.T) ([]byte, []byte, []byte) {
	t.Helper()
	data, err := os.ReadFile("testdata/scene-level-pair-lab.json")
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

func TestSceneLevelWireIndependentCrossLanguageGoldenLab(t *testing.T) {
	qb, available, unavailable := levelWireGoldenLab(t)
	q, err := DecodeLevelPairRequestLab(qb)
	if err != nil {
		t.Fatal(err)
	}
	b, err := EncodeLevelPairRequestLab(q)
	if err != nil || string(b[:]) != string(qb) {
		t.Fatal("request words", err)
	}
	if q.Sequence <= 1<<43 || q.Ticket.ActorEpoch <= 1<<42 || q.TargetRevision <= 1<<47 {
		t.Fatal("wide identity truncated", q)
	}
	for _, raw := range [][]byte{available, unavailable} {
		r, err := DecodeLevelPairResponseLab(raw)
		if err != nil || r.Request != q || r.RequestSHA256 != sha256.Sum256(qb) {
			t.Fatal(r, err)
		}
		got, err := EncodeLevelPairResponseLab(r)
		if err != nil || string(got[:]) != string(raw) {
			t.Fatal("response words", err)
		}
	}
}

func TestSceneLevelWireRejectsInvalidAtomicAndPreservesZeroLab(t *testing.T) {
	q, a, u := levelWireGoldenLab(t)
	for _, raw := range [][]byte{q, a, u} {
		for n := 0; n < len(raw); n++ {
			if len(raw) == LevelPairRequestBytesLab {
				if v, e := DecodeLevelPairRequestLab(raw[:n]); e == nil || v != (LevelPairRequestLab{}) {
					t.Fatal("request truncation", n, v, e)
				}
			} else if v, e := DecodeLevelPairResponseLab(raw[:n]); e == nil || v != (LevelPairResponseLab{}) {
				t.Fatal("response truncation", n, v, e)
			}
		}
	}
	for _, at := range []int{0, 8, 10, 12, 224, 256, 257, 258, 259, 263} {
		raw := append([]byte(nil), a...)
		raw[at] ^= 0xff
		if v, e := DecodeLevelPairResponseLab(raw); e == nil || v != (LevelPairResponseLab{}) {
			t.Fatal("malformed/partial", at, v, e)
		}
	}
	leaked := append([]byte(nil), u...)
	leaked[257] = 1
	if v, e := DecodeLevelPairResponseLab(leaked); e == nil || v != (LevelPairResponseLab{}) {
		t.Fatal("unavailable leaked value", v, e)
	}
	v, e := DecodeLevelPairResponseLab(a)
	if e != nil {
		t.Fatal(e)
	}
	v.Value = LevelPairValueLab{Domain: 1}
	raw, e := EncodeLevelPairResponseLab(v)
	if e != nil {
		t.Fatal(e)
	}
	back, e := DecodeLevelPairResponseLab(raw[:])
	if e != nil || !back.Available || back.Value.Caster != 0 || back.Value.Target != 0 {
		t.Fatal("zero is available", back, e)
	}
	if _, e := DecodeAimPairRequestLab(q); e == nil {
		t.Fatal("level request aliased Aim")
	}
	if _, e := DecodeLevelPairRequestLab(append(q, 0)); e == nil {
		t.Fatal("oversized request")
	}
}
