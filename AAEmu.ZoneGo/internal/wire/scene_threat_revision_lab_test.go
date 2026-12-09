package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestSceneThreatFenceVersionedIndependentBytes(t *testing.T) {
	golden, err := hex.DecodeString("414131305a53523201000300d80000008100000000000000070000000700000007000000810000000700000013000000010000000000000009000000000000004d00000000000000010000000000000001000000000000000101000001000000f7a18611f42eff8d5fba80546da0ef7d14b8fabaa96b421081ec5e571057ab7303000000000000008ba8496a2525ae171ffd104d632dede6ef418d9b95962a9d88e2fcdbc8d48d2428000000000000000200000000000000a206000000000000070000000000000000000000000000000807060504030201")
	if err != nil {
		t.Fatal(err)
	}
	r := sceneTargetRequestFixture(SceneActionSetTarget)
	r.Target.ThreatRevision = 0x0102030405060708
	b, err := EncodeSceneActionRequest(r)
	if err != nil || !bytes.Equal(b[:], golden) {
		t.Fatal("independent Python layout", err, hex.EncodeToString(b[:]))
	}
	got, err := DecodeSceneActionRequest(golden)
	if err != nil || got != r {
		t.Fatal(got, err)
	}
	old := r
	old.Target.ThreatRevision = 0
	legacy, err := EncodeSceneActionRequest(old)
	if err != nil || string(legacy[:8]) != "AA10ZSR1" {
		t.Fatal(err)
	}
	if sha256.Sum256(legacy[:]) == sha256.Sum256(b[:]) {
		t.Fatal("request hash does not bind fence")
	}
	for _, mutate := range []func([]byte){
		func(x []byte) { copy(x[:8], "AA10ZSR1") },
		func(x []byte) { clear(x[208:]) },
		func(x []byte) { x[215] = 0x80 },
		func(x []byte) { x[204] = 1 },
		func(x []byte) { x[10] = byte(SceneActionClearTarget) },
		func(x []byte) { x[10] = byte(ZoneActionMove) },
	} {
		bad := append([]byte(nil), golden...)
		mutate(bad)
		if _, e := DecodeSceneActionRequest(bad); e == nil {
			t.Fatal("invalid version/fence/arm accepted")
		}
	}
	r.Kind = SceneActionUseBasicSkill
	r.Target.SkillID = 2
	encoded, e := EncodeSceneActionRequest(r)
	if e != nil {
		t.Fatal(e)
	}
	if decoded, e := DecodeSceneActionRequest(encoded[:]); e != nil || decoded != r {
		t.Fatal(decoded, e)
	}
	r.Target.ThreatRevision = 1 << 63
	if _, e := EncodeSceneActionRequest(r); e == nil {
		t.Fatal("out-of-range fence")
	}
	r.Kind = SceneActionClearTarget
	r.Target.SkillID = 0
	r.Target.ObservationRevision = 0
	r.Target.ThreatRevision = 1
	if _, e := EncodeSceneActionRequest(r); e == nil {
		t.Fatal("Clear must name prior key only")
	}
}
