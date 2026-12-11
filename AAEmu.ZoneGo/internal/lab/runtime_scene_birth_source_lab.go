package lab

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
)

// Runs in the existing receive loop immediately after H4 commit, before any
// observer, population decision or mobility fence can consume the birth.
func (s *runtimeSceneOwner) acceptBirthSourceLab(o *runtimeowner.Owner, ticket runtimeowner.Ticket, step runtimeowner.Step) error {
	if s == nil || !step.HasBirth {
		return nil
	}
	r := step.Birth
	if r.Slot < 0 || r.Slot >= len(s.spawns) {
		return fmt.Errorf("scene birth outside configured slots")
	}
	raw, area, sampled, err := o.ResolveSelfAreaBirthLab(ticket, step.BirthRef, r)
	if err != nil {
		return err
	}
	old := s.spawns[r.Slot]
	if !sampled {
		if old != r.Descriptor {
			return fmt.Errorf("fixed scene birth descriptor changed")
		}
		return nil
	}
	env := s.environment
	if binding := s.spawnBindings[old.SpawnerID]; binding != nil {
		env = binding.environment
	}
	if env == nil || area == nil || env.roamingAreas[old.SpawnerID] != area {
		return fmt.Errorf("sampled scene birth lacks its authenticated original self-area")
	}
	// Only pose/table/heading may vary within this already admitted family.
	family := raw
	family.X, family.Y, family.Z, family.Heading, family.Table = old.X, old.Y, old.Z, old.Heading, old.Table
	if family != old {
		return fmt.Errorf("sampled scene birth changed configured source capabilities")
	}
	// Update the existing slot metadata, never introduce another actor store.
	s.spawns[r.Slot] = r.Descriptor
	return nil
}
