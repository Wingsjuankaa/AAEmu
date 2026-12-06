package entity

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// LabMotion is explicit scripted input for a movement-contract proof. It is not
// patrol AI, a collision-approved route, or an inferred native velocity scale.
type LabMotion struct {
	StartDelayMS int               `json:"start_delay_ms"`
	IntervalMS   int               `json:"interval_ms"`
	Steps        int               `json:"steps"`
	Delta        [3]float32        `json:"delta_metres"`
	WireVelocity [3]int16          `json:"wire_velocity"`
	StartFile    string            `json:"start_file,omitempty"`
	StartNonce   string            `json:"start_nonce,omitempty"`
	Navigation   *NavigationConfig `json:"navigation,omitempty"`
}

func (m LabMotion) Validate(retireAfter time.Duration) error {
	if m.StartFile != "" {
		decoded, err := hex.DecodeString(m.StartNonce)
		if m.StartFile != "/control/start.json" || err != nil || len(decoded) != 16 {
			return wire.ErrBody
		}
	} else if m.StartNonce != "" {
		return wire.ErrBody
	}
	if m.StartDelayMS < 0 || m.StartDelayMS > 60000 || m.IntervalMS < 10 || m.IntervalMS > 1000 || m.Steps < 1 || m.Steps > 10000 {
		return wire.ErrBody
	}
	if time.Duration(m.StartDelayMS+(m.Steps+1)*m.IntervalMS)*time.Millisecond >= retireAfter {
		return wire.ErrBody
	}
	var distance float64
	for _, v := range m.Delta {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return wire.ErrBody
		}
		distance += float64(v) * float64(v)
	}
	if m.Navigation != nil {
		if distance != 0 || m.WireVelocity != [3]int16{4000, 0, 0} {
			return wire.ErrBody
		}
		return m.Navigation.validate()
	}
	if distance == 0 || math.Sqrt(distance)*float64(m.Steps) > 100 || m.WireVelocity == [3]int16{} {
		return wire.ErrBody
	}
	return nil
}

// StartReady accepts only the current proof's nonce. An old control file cannot
// start a new run before independent World snapshots have been captured.
func (m LabMotion) StartReady() (bool, error) {
	if m.StartFile == "" {
		return true, nil
	}
	f, err := os.Open(m.StartFile)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 257))
	if err != nil {
		return false, err
	}
	if len(b) > 256 {
		return false, wire.ErrBody
	}
	var signal struct {
		Nonce string `json:"nonce"`
	}
	if err := json.Unmarshal(b, &signal); err != nil {
		return false, err
	}
	return signal.Nonce == m.StartNonce, nil
}

// StepLabMotion uses one logical step for all live actors, in stable spawn order.
// Snapshot resources remain authoritative World data. Only the local pose moves.
func (r *Registry) StepLabMotion(m LabMotion) ([]wire.Frame, error) {
	if !r.started || r.retired || len(r.pending) != 0 || r.stats.Rejected != 0 || r.stats.MotionComplete {
		return nil, wire.ErrBody
	}
	if m.Navigation != nil {
		return r.stepNavigation(m)
	}
	step := r.labMotionStep + 1
	stop := step > m.Steps
	r.moveScratch = r.moveScratch[:0]
	for _, a := range r.ordered {
		if a == nil {
			continue
		}
		if a.flying {
			return nil, wire.ErrBody
		} // Ground contract only in this bounded proof.
		poseStep := min(step, m.Steps)
		x := a.snapshot.Position.X + m.Delta[0]*float32(poseStep)
		y := a.snapshot.Position.Y + m.Delta[1]*float32(poseStep)
		z := a.snapshot.Position.Z + m.Delta[2]*float32(poseStep)
		move := wire.UnitMove{ID: a.snapshot.ID, Time: uint32(step * m.IntervalMS), X: x, Y: y, Z: z, Rotation: a.snapshot.Heading, Stance: 1, ActorFlags: 4}
		if stop {
			move.Flags = 4
		} else {
			move.Flags = 2
			move.Velocity = m.WireVelocity
			move.Delta = [3]int8{0, 127, 0}
		}
		r.moveScratch = append(r.moveScratch, move)
	}
	var frames []wire.Frame
	for start := 0; start < len(r.moveScratch); start += 400 {
		f, err := wire.EncodeUnitMoves(r.moveScratch[start:min(start+400, len(r.moveScratch))])
		if err != nil {
			return nil, err
		}
		frames = append(frames, f)
	}
	// Publish the step only after every record has passed wire validation.
	for _, move := range r.moveScratch {
		a := r.actors[move.ID]
		a.x, a.y, a.z = move.X, move.Y, move.Z
	}
	r.labMotionStep = step
	if stop {
		r.stats.StopSamples += len(r.moveScratch)
		r.stats.MotionComplete = true
	} else {
		r.stats.MovementSamples += len(r.moveScratch)
	}
	return frames, nil
}
