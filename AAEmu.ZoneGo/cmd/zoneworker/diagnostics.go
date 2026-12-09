package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"
)

// Explicit file-only diagnostics. No listener, forced GC, sampling-rate change or
// gameplay event is introduced. CPU covers the whole worker lifetime; heap.pb.gz
// is Go's sampled heap profile at the last GC, not a post-GC live-heap census.
type runtimeDiagnostics struct {
	stop, done   chan struct{}
	metrics, cpu *os.File
	dir          string
	started      time.Time
	err          error
	once         sync.Once
}

func startRuntimeDiagnostics(dir string) (*runtimeDiagnostics, error) {
	if dir == "" {
		return nil, nil
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) == string(filepath.Separator) {
		return nil, fmt.Errorf("runtime diagnostics require a new absolute non-root directory")
	}
	// A fresh directory rejects prior output and symlink collisions without
	// truncating them. The caller supplies the writable parent, never a package.
	if err := os.Mkdir(dir, 0750); err != nil {
		return nil, err
	}
	d := &runtimeDiagnostics{dir: dir, started: time.Now(), stop: make(chan struct{}), done: make(chan struct{})}
	var err error
	d.metrics, err = os.OpenFile(filepath.Join(dir, "memory.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	d.cpu, err = os.OpenFile(filepath.Join(dir, "cpu.pb.gz"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, errors.Join(err, d.metrics.Close())
	}
	err = json.NewEncoder(d.metrics).Encode(map[string]any{
		"kind": "metadata", "schema": "aa10-go-runtime-diagnostics-v1", "started_utc": d.started.UTC(),
		"pid": os.Getpid(), "go_version": runtime.Version(), "gomaxprocs": runtime.GOMAXPROCS(0),
		"cpu_count": runtime.NumCPU(), "mem_profile_rate": runtime.MemProfileRate,
		"forced_gc": false, "cpu_scope": "whole worker lifetime including startup and teardown",
		"heap_scope":  "sampled allocation callsites at last GC; no forced GC; not instantaneous live heap",
		"interval_ns": int64(time.Second),
	})
	if err == nil {
		err = d.sample("initial")
	}
	if err == nil {
		err = pprof.StartCPUProfile(d.cpu)
	}
	if err != nil {
		return nil, errors.Join(err, d.cpu.Close(), d.metrics.Close())
	}
	go func() {
		defer close(d.done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-d.stop:
				return
			case <-ticker.C:
				if d.err = d.sample("periodic"); d.err != nil {
					return
				}
			}
		}
	}()
	return d, nil
}

func (d *runtimeDiagnostics) sample(phase string) error {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return json.NewEncoder(d.metrics).Encode(struct {
		Kind      string           `json:"kind"`
		UTC       time.Time        `json:"utc"`
		ElapsedNS int64            `json:"elapsed_ns"`
		Phase     string           `json:"phase"`
		Memory    runtime.MemStats `json:"memory"`
	}{"memory", time.Now().UTC(), time.Since(d.started).Nanoseconds(), phase, m})
}

func (d *runtimeDiagnostics) Close() error {
	if d == nil {
		return nil
	}
	d.once.Do(func() {
		close(d.stop)
		<-d.done // Join the sole writer before the final sample and file closure.
		pprof.StopCPUProfile()
		d.err = errors.Join(d.err, d.cpu.Close(), d.sample("final"))
		heap, err := os.OpenFile(filepath.Join(d.dir, "heap.pb.gz"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			err = errors.Join(pprof.WriteHeapProfile(heap), heap.Close())
		}
		d.err = errors.Join(d.err, err, d.metrics.Close())
	})
	return d.err
}
