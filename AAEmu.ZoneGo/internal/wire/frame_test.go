package wire

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"testing"
)

type fixtureFile struct {
	Fixtures []struct {
		Name string `json:"name"`
		Hex  string `json:"frame_hex"`
	} `json:"fixtures"`
}

func referenceFixtures(t *testing.T) map[string][]byte {
	t.Helper()
	b, err := os.ReadFile("testdata/wire-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var file fixtureFile
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	result := make(map[string][]byte)
	for _, f := range file.Fixtures {
		b, err := hex.DecodeString(f.Hex)
		if err != nil {
			t.Fatal(err)
		}
		result[f.Name] = b
	}
	if len(result) != 3 {
		t.Fatalf("expected 3 C# fixtures, got %d", len(result))
	}
	return result
}

func TestCSharpFramesFragmentedAndCoalesced(t *testing.T) {
	for name, fixture := range referenceFixtures(t) {
		t.Run(name, func(t *testing.T) {
			// Every possible byte split, including a one-byte prefix and body tail.
			for split := 0; split <= len(fixture); split++ {
				r := io.MultiReader(bytes.NewReader(fixture[:split]), bytes.NewReader(fixture[split:]), bytes.NewReader(fixture))
				for i := 0; i < 2; i++ {
					f, err := ReadFrame(r)
					if err != nil {
						t.Fatal(err)
					}
					var out bytes.Buffer
					if err := WriteFrame(&out, f); err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(out.Bytes(), fixture) {
						t.Fatalf("split %d differs", split)
					}
				}
				if _, err := ReadFrame(r); !errors.Is(err, io.EOF) {
					t.Fatalf("trailing: %v", err)
				}
			}
		})
	}
}

func TestRejectTruncatedAndInvalidFrames(t *testing.T) {
	fixture := referenceFixtures(t)["join-signed-and-wide"]
	for n := 1; n < len(fixture); n++ {
		if _, err := ReadFrame(bytes.NewReader(fixture[:n])); err == nil {
			t.Fatalf("accepted %d bytes", n)
		}
	}
	for _, b := range [][]byte{{0, 0}, {1, 0, 0}} {
		if _, err := ReadFrame(bytes.NewReader(b)); !errors.Is(err, ErrInvalidLength) {
			t.Fatalf("%v: %v", b, err)
		}
	}
}

type shortWriter struct{ bytes.Buffer }

func (w *shortWriter) Write(b []byte) (int, error) {
	if len(b) > 1 {
		b = b[:1]
	}
	return w.Buffer.Write(b)
}

type stoppedWriter struct{}

func (stoppedWriter) Write([]byte) (int, error) { return 0, nil }

func TestWriteHandlesShortWritesAndBoundary(t *testing.T) {
	frame := Frame{Opcode: 0xffff, Body: bytes.Repeat([]byte{0xa5}, MaxBodyBytes)}
	w := new(shortWriter)
	if err := WriteFrame(w, frame); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFrame(&w.Buffer)
	if err != nil || got.Opcode != frame.Opcode || !bytes.Equal(got.Body, frame.Body) {
		t.Fatalf("max frame: %v", err)
	}
	frame.Body = append(frame.Body, 0)
	var out bytes.Buffer
	if err := WriteFrame(&out, frame); !errors.Is(err, ErrInvalidLength) || out.Len() != 0 {
		t.Fatalf("oversize partially written: %v", err)
	}
	if err := WriteFrame(stoppedWriter{}, Frame{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("no progress: %v", err)
	}
}

func FuzzReadFrame(f *testing.F) {
	f.Add([]byte{2, 0, 60, 0})
	f.Add([]byte{1, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		frame, err := ReadFrame(bytes.NewReader(b))
		if err != nil {
			return
		}
		if len(frame.Body) > MaxBodyBytes {
			t.Fatal("unbounded body")
		}
		var out bytes.Buffer
		if err := WriteFrame(&out, frame); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out.Bytes(), b[:out.Len()]) {
			t.Fatal("decoded frame changed")
		}
	})
}
