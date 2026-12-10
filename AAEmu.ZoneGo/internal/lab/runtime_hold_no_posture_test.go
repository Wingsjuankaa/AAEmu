package lab

import (
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
)

// Controller-only negative: no source absence can manufacture a World frame,
// applied flag or NoChange ACK. This is not the3597 World acceptance.
func TestHoldNoPostureEnterAndDestructorDoNotRequestWorldActionLab(t *testing.T) {
	for _, policy := range []string{runtimeHoldNoPosture3597Policy, runtimeHoldNoPosture10584Policy} {
		t.Run(policy, func(t *testing.T) {
			s, obs, _, state := holdControllerFixtureLab(t)
			defer s.close()
			s.environment.config.Policy = policy
			for _, c := range []struct {
				enabled bool
				next    string
			}{{true, "hold_enter"}, {false, "hold_acquire"}, {false, "hold_returning"}, {true, "hold_enter"}} {
				frame, sent, event, err := state.requestHoldPosture(nil, runtimeowner.Ticket{}, obs[0].Observation, c.enabled, c.next, time.Second)
				if err != nil || sent || frame.Opcode != 0 || len(frame.Body) != 0 || state.phase != c.next || !state.hold.postureKnown || state.hold.postureEnabled || state.hold.posturePending {
					t.Fatal("absent posture created an action or pending receipt", err)
				}
				if event.HoldPosition == nil || event.HoldPosition.DefaultPostureDefined || !event.HoldPosition.PostureKnown || event.HoldPosition.PostureEnabled {
					t.Fatal("no-posture telemetry impersonated a defined animation")
				}
			}
		})
	}
}
