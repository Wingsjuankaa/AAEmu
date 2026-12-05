package wire

import (
	"bytes"
	"testing"
)

func TestJoinMatchesProductionCSharpReader(t *testing.T) {
	fixture := referenceFixtures(t)["join-signed-and-wide"]
	frame, err := ReadFrame(bytes.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeJoin(frame.Body)
	want := Join{PFrom: 0x11223344, PTo: 0x55667788, ZoneID: -17, IP: 0x01020304,
		Port: 0x1234, AccountID: 0xfedcba9876543210, InstanceID: 0x89abcdef, Dev: true}
	if err != nil || got != want {
		t.Fatalf("join = %#v, %v", got, err)
	}
	var out bytes.Buffer
	if err := WriteFrame(&out, want.Encode()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), fixture) {
		t.Fatal("Go differs from C#")
	}
	for n := 0; n <= JoinBodyBytes+1; n++ {
		if n == JoinBodyBytes {
			continue
		}
		if _, err := DecodeJoin(make([]byte, n)); err == nil {
			t.Fatalf("accepted length %d", n)
		}
	}
	frame.Body[30] = 255
	if decoded, err := DecodeJoin(frame.Body); err != nil || !decoded.Dev {
		t.Fatal("C# nonzero boolean contract lost")
	}
}

func TestJoinResponseProductionFeaturesAndMalformedBodies(t *testing.T) {
	frame, err := ReadFrame(bytes.NewReader(referenceFixtures(t)["join-response-production"]))
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeJoinResponse(frame.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reason != 0 || len(got.Features) != 31 || got.Features[0] != 0x31 ||
		got.Features[60/8]&(1<<(60%8)) == 0 || got.Features[177/8]&(1<<(177%8)) == 0 {
		t.Fatalf("features changed: %+v", got)
	}
	for n := 0; n < len(frame.Body); n++ {
		if _, err := DecodeJoinResponse(frame.Body[:n]); err == nil {
			t.Fatalf("accepted truncated %d", n)
		}
	}
	bad := append(append([]byte{}, frame.Body...), 1)
	if _, err := DecodeJoinResponse(bad); err == nil {
		t.Fatal("accepted surplus")
	}
	for _, size := range []byte{0, 32, 255} {
		bad = append([]byte{}, frame.Body...)
		bad[2] = size
		if _, err := DecodeJoinResponse(bad); err == nil {
			t.Fatal("accepted invalid fset")
		}
	}
	// No alias to the decoder's mutable receive buffer.
	frame.Body[4] = 0
	if got.Features[0] != 0x31 {
		t.Fatal("feature data aliases receive storage")
	}
}

func FuzzDecodeJoinResponse(f *testing.F) {
	valid := make([]byte, 20)
	valid[2], valid[4] = 1, 0x31
	f.Add(valid)
	f.Add(make([]byte, 50))
	f.Add([]byte{0, 0, 31, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := DecodeJoinResponse(b)
		if err == nil && (len(got.Features) < 1 || len(got.Features) > 31) {
			t.Fatal("invalid feature length")
		}
	})
}
