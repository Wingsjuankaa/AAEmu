package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestZoneActionsIndependentVectors(t *testing.T) {
	raw, e := os.ReadFile("testdata/zone-actions-vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != "381f86c29874b67ef11106a3fbb0e531535ab2b69b3089a06764476559681ee7" {
		t.Fatal("external corpus changed")
	}
	var corpus struct {
		Cases []struct {
			Name     string
			Kind     uint16
			Request  string `json:"request_hex"`
			Ack      string `json:"ack_hex"`
			Baseline string `json:"baseline_hex"`
			Digest   string `json:"baseline_digest"`
			MoveBody string `json:"move_body_hex"`
			Move     struct {
				Time            uint32
				Flags           byte
				PositionBits    [3]uint32 `json:"position_bits"`
				Velocity        [3]int16
				Rotation, Delta [3]int8
				Stance          int8
				Alertness       byte
				ActorFlags      uint16 `json:"actor_flags"`
			}
			State struct {
				World    uint32 `json:"runtime_world_id"`
				Frame    uint32 `json:"coordinate_frame"`
				Flags    uint32
				HP, MP   int32
				Scale    uint32    `json:"scale_bits"`
				Position [3]uint32 `json:"position_bits"`
			} `json:"baseline_state"`
		}
		Malformed []struct{ Name, Target, Hex string }
	}
	// State rotation has a distinct JSON field; decode baseline state below separately.
	if e = json.Unmarshal(raw, &corpus); e != nil {
		t.Fatal(e)
	}
	var states struct {
		Cases []struct {
			State struct {
				Rotation [3]uint32 `json:"rotation_bits"`
			} `json:"baseline_state"`
		}
	}
	if e = json.Unmarshal(raw, &states); e != nil {
		t.Fatal(e)
	}
	if len(corpus.Cases) != 12 || len(corpus.Malformed) != 40 {
		t.Fatal("vector counts")
	}
	for i, c := range corpus.Cases {
		t.Run(c.Name, func(t *testing.T) {
			b, e := hex.DecodeString(c.Request)
			if e != nil {
				t.Fatal(e)
			}
			r, e := DecodeZoneActionRequest(b)
			if e != nil {
				t.Fatal(e)
			}
			if r.Kind == ZoneActionMove {
				m := c.Move
				r.Move = UnitMove{ID: r.Life.ID, Time: m.Time, Flags: m.Flags, X: math.Float32frombits(m.PositionBits[0]), Y: math.Float32frombits(m.PositionBits[1]), Z: math.Float32frombits(m.PositionBits[2]), Velocity: m.Velocity, Rotation: m.Rotation, Delta: m.Delta, Stance: m.Stance, Alertness: m.Alertness, ActorFlags: m.ActorFlags}
				mb, e := EncodeZoneActionMoveBody(r.Move)
				if e != nil || hex.EncodeToString(mb[:]) != c.MoveBody {
					t.Fatal("independent move", e)
				}
			}
			enc, e := EncodeZoneActionRequest(r)
			if e != nil || !bytes.Equal(enc[:], b) {
				t.Fatal("independent request", e)
			}
			ab, e := hex.DecodeString(c.Ack)
			if e != nil {
				t.Fatal(e)
			}
			a, e := DecodeZoneActionAck(ab)
			if e != nil {
				t.Fatal(e)
			}
			ae, e := EncodeZoneActionAck(a)
			if e != nil || !bytes.Equal(ae[:], ab) {
				t.Fatal("independent ACK", e)
			}
			if c.Baseline != "" {
				s := c.State
				state := ActorObservationState{RuntimeWorldID: s.World, CoordinateFrame: s.Frame, Flags: ActorObservationFlags(s.Flags), HP: s.HP, MP: s.MP, Scale: math.Float32frombits(s.Scale)}
				for j := 0; j < 3; j++ {
					state.WorldPosition[j] = math.Float32frombits(s.Position[j])
					state.WorldRotationRadians[j] = math.Float32frombits(states.Cases[i].State.Rotation[j])
				}
				base, e := EncodeZoneActionBaseline(r.Ticket.ActorEpoch, r.Ticket.ZoneID, r.Ticket.ActorInstanceID, r.Life, r.BaselineRevision, state)
				if e != nil || hex.EncodeToString(base[:]) != c.Baseline {
					t.Fatal("independent baseline", e)
				}
				h := sha256.Sum256(base[:])
				if hex.EncodeToString(h[:]) != c.Digest {
					t.Fatal("independent digest")
				}
			}
		})
	}
	for _, c := range corpus.Malformed {
		t.Run(c.Name, func(t *testing.T) {
			b, e := hex.DecodeString(c.Hex)
			if e != nil {
				t.Fatal(e)
			}
			if c.Target == "request" {
				_, e = DecodeZoneActionRequest(b)
			} else {
				_, e = DecodeZoneActionAck(b)
			}
			if e == nil {
				t.Fatal("malformed accepted")
			}
		})
	}
}
