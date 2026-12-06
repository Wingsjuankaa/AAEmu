package entity

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestScriptedMotionIsDeterministicAndDoesNotRewriteSnapshotResources(t *testing.T) {
	c := syntheticContent(t)
	request := syntheticSpawn()
	motion := LabMotion{IntervalMS: 100, Steps: 8, Delta: [3]float32{0.25, 0, 0}, WireVelocity: [3]int16{4000, 0, 0}}
	if err := motion.Validate(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	var runs [][]byte
	for run := 0; run < 2; run++ {
		r, err := NewRegistry(c, []Spawn{request})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Start(); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: snapshotForAmbient(t)}); err != nil {
			t.Fatal(err)
		}
		original := r.actors[0x112233].snapshot
		var recording []byte
		for step := 1; step <= 9; step++ {
			frames, err := r.StepLabMotion(motion)
			if err != nil || len(frames) != 1 {
				t.Fatalf("step %d: %v", step, err)
			}
			recording = append(recording, frames[0].Body...)
			moves, err := wire.DecodeUnitMoves(frames[0].Body)
			if err != nil || len(moves) != 1 {
				t.Fatal("movement framing")
			}
			m := moves[0]
			if m.X != original.Position.X+float32(min(step, 8))*0.25 || m.Y != original.Position.Y || m.Time != uint32(step*100) {
				t.Fatalf("step pose/time: %+v", m)
			}
			if step == 9 && (m.Flags != 4 || m.Velocity != [3]int16{} || m.Delta != [3]int8{}) {
				t.Fatal("final stop missing")
			}
		}
		a := r.actors[0x112233]
		if a.snapshot.HP != original.HP || a.snapshot.MP != original.MP || a.snapshot.Position != original.Position || a.x != original.Position.X+2 {
			t.Fatal("snapshot authority or pose separation")
		}
		if s := r.Summary(); !s.MotionComplete || s.MovementSamples != 8 || s.StopSamples != 1 {
			t.Fatal("motion accounting")
		}
		if _, err := r.StepLabMotion(motion); err == nil {
			t.Fatal("repeated idle stand after completion")
		}
		if _, err := r.RetireLabActors(); err != nil {
			t.Fatal(err)
		}
		if r.ordered[0] != nil {
			t.Fatal("retired actor retained by ordered index")
		}
		runs = append(runs, recording)
	}
	if !bytes.Equal(runs[0], runs[1]) {
		t.Fatal("movement replay changed")
	}
}

func TestScriptedMotionRequiresBoundedExplicitInputs(t *testing.T) {
	valid := LabMotion{IntervalMS: 100, Steps: 8, Delta: [3]float32{0.25, 0, 0}, WireVelocity: [3]int16{4000, 0, 0}}
	for _, change := range []func(*LabMotion){func(m *LabMotion) { m.Steps = 0 }, func(m *LabMotion) { m.IntervalMS = 0 }, func(m *LabMotion) { m.StartDelayMS = 10000 }, func(m *LabMotion) { m.Delta = [3]float32{} }, func(m *LabMotion) { m.WireVelocity = [3]int16{} }} {
		x := valid
		change(&x)
		if err := x.Validate(10 * time.Second); err == nil {
			t.Fatal("unsafe/implicit proof parameter")
		}
	}
}

func TestMotionBarrierRejectsOldRunAndMalformedSignals(t *testing.T) {
	m := LabMotion{StartFile: filepath.Join(t.TempDir(), "start.json"), StartNonce: "new-run"}
	if ready, err := m.StartReady(); err != nil || ready {
		t.Fatal("missing barrier started movement")
	}
	for _, value := range []struct {
		body  string
		ready bool
		bad   bool
	}{
		{`{"nonce":"old-run"}`, false, false}, {`{"nonce":"new-run"}`, true, false}, {`broken`, false, true},
	} {
		if err := os.WriteFile(m.StartFile, []byte(value.body), 0600); err != nil {
			t.Fatal(err)
		}
		ready, err := m.StartReady()
		if (err != nil) != value.bad || ready != value.ready {
			t.Fatalf("barrier %q: %v %v", value.body, ready, err)
		}
	}
}
