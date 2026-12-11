package lab

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"

// Both qualified characters enter the SAME original attack behavior. Idle
// families retain separate controllers and source admission; only attack's
// existing bounded per-life metadata is shared, with no new actor store.
type runtimeSceneAttackRun struct {
	backoffDue          bool
	backoff             *runtimeAttackBackoff
	runGoal             entity.OriginalRunGoalLab
	runGoalKnown        bool
	lastAttackMove      RuntimeAttackMoveEvent
	lastAttackMoveKnown bool
	combat              bool
}

func (s *runtimeSceneRun) originalAttack() *runtimeSceneAttackRun {
	if s == nil {
		return nil
	}
	if s.roaming != nil {
		return &s.roaming.runtimeSceneAttackRun
	}
	if s.hold != nil {
		return &s.hold.runtimeSceneAttackRun
	}
	return nil
}

func reactiveOriginalScene(c *RuntimeSceneConfig) bool {
	return reactiveRoaming3497(c) || holdPositionScene(c)
}

// Acquisition rules differ by idle family. Once World accepts a target, these
// qualified families run the same original attack behavior and continuation.
// Keep reactive credit selection separate from this shared combat predicate.
func originalCombatScene(c *RuntimeSceneConfig) bool {
	return reactiveOriginalScene(c) || aggressiveRoaming(c)
}
