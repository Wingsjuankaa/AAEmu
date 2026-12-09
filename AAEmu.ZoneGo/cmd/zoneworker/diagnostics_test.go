package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRuntimeDiagnosticsOptInAndCollision(t *testing.T) {
	d, err := startRuntimeDiagnostics("")
	if err != nil || d != nil || d.Close() != nil {
		t.Fatal("disabled diagnostics must be a no-op", err)
	}
	if _, err = startRuntimeDiagnostics("relative-path"); err == nil {
		t.Fatal("accepted relative output")
	}
	dir := t.TempDir()
	sentinel := filepath.Join(dir, "memory.jsonl")
	if err = os.WriteFile(sentinel, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = startRuntimeDiagnostics(dir); err == nil {
		t.Fatal("accepted prior directory")
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "preserve" {
		t.Fatal("prior output changed", err)
	}
}

func TestRuntimeDiagnosticsJoinAndProfiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profiles")
	d, err := startRuntimeDiagnostics(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	// Exercise a periodic sample as well as initial/final samples and the writer
	// join. No GC trigger: production diagnostics must not alter heap retention.
	time.Sleep(1100 * time.Millisecond)
	if err = d.Close(); err != nil {
		t.Fatal(err)
	}
	if err = d.Close(); err != nil {
		t.Fatal("second close", err)
	}
	select {
	case <-d.done:
	default:
		t.Fatal("writer did not join")
	}
	f, err := os.Open(filepath.Join(dir, "memory.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	count := 0
	last := ""
	periodic := false
	for scanner.Scan() {
		var row struct {
			Kind, Phase string
			Memory      struct{ HeapAlloc, HeapSys, Sys uint64 }
		}
		if err = json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if count == 0 && row.Kind != "metadata" {
			t.Fatal("missing metadata")
		}
		if row.Kind == "memory" && (row.Memory.Sys == 0 || row.Memory.HeapSys < row.Memory.HeapAlloc) {
			t.Fatal("invalid memory sample")
		}
		if row.Phase == "periodic" {
			periodic = true
		}
		last = row.Phase
		count++
	}
	if err = scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count < 4 || !periodic || last != "final" {
		t.Fatalf("missing samples: %d %v %s", count, periodic, last)
	}
	for _, name := range []string{"cpu.pb.gz", "heap.pb.gz"} {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		z, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			t.Fatal(name, err)
		}
		payload, err := io.ReadAll(z)
		z.Close()
		f.Close()
		if err != nil || len(payload) == 0 {
			t.Fatal(name, "invalid compressed profile", err)
		}
	}
}
