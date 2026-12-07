package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestOriginalMoveFacingMatchesOriginalSDKWriter(t *testing.T) {
	// Produced by the unmodified Game primitives in SDK Guard2 before DATA
	// initialization. That aggregate run later failed in ItemManager; this
	// independent pure oracle is not acceptance of NPC/World/AI execution.
	raw, err := os.ReadFile("testdata/original-move-facing-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != "03fc0c4e495b997928a57a9ec32ee4a78549f80455ec6aba6c75410e221ce3ea" {
		t.Fatal("original SDK oracle identity changed")
	}
	var input struct {
		Rows []struct {
			Name     string
			Start    [3]int32 `json:"start_bits"`
			Goal     [3]int32 `json:"goal_bits"`
			Radians  [3]int32 `json:"rotation_radian_bits"`
			Velocity [2]int16 `json:"velocity_shorts"`
			Movement [3]int8  `json:"movement_sbytes"`
		}
		NoMutation bool `json:"no_Unit_mutation"`
		NoMovement bool `json:"no_World_movement_accepted"`
	}
	if err := json.Unmarshal(raw, &input); err != nil || len(input.Rows) != 10 || !input.NoMutation || !input.NoMovement {
		t.Fatal("original oracle scope", err)
	}
	for _, row := range input.Rows {
		t.Run(row.Name, func(t *testing.T) {
			var from, toward, radians [3]float32
			for i := range from {
				from[i], toward[i], radians[i] = math.Float32frombits(uint32(row.Start[i])), math.Float32frombits(uint32(row.Goal[i])), math.Float32frombits(uint32(row.Radians[i]))
			}
			rotation, velocity, err := OriginalMoveFacingLab(from, toward)
			if err != nil || rotation != row.Movement || velocity != [3]int16{row.Velocity[0], row.Velocity[1], 0} {
				t.Fatalf("original writer: rotation=%v want=%v velocity=%v want=%v err=%v", rotation, row.Movement, velocity, row.Velocity, err)
			}
			if got := OriginalMovementRotationLab(radians); got != row.Movement {
				t.Fatalf("original pose conversion %v want%v", got, row.Movement)
			}
		})
	}
	if _, _, err := OriginalMoveFacingLab([3]float32{float32(math.NaN()), 0, 0}, [3]float32{1, 0, 0}); err == nil {
		t.Fatal("nonfinite facing admitted")
	}
}
