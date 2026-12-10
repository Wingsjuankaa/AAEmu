package lab

import (
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
)

func TestIncompleteOrMixedHoldPositionPolicyNeverBecomesGuardOrRoamingLab(t *testing.T) {
	for _, policy := range []string{runtimeHoldPosition3484Policy, runtimeHoldPositionBasic4Policy, runtimeRoaming3497Policy, runtimeReactiveRoaming3497Policy, "world-basic2-front-guard8172-lab-v1"} {
		s := &RuntimeSceneConfig{Policy: policy, HoldPosition: &RuntimeSceneHoldPositionConfig{},
			Navigation: &entity.NavigationConfig{}, BasicSkillID: 2, BasicMaxRange: 4, MaxRouteDistance: 100}
		c := &RuntimeConfig{Profile: ZoneSceneProfile, Scene: s}
		if err := prepareRuntimeSceneGroupCached(c, nil, nil); err == nil || c.sceneEnvironment != nil {
			t.Fatal("unqualified/mixed AI15 input acquired a ready scene", policy)
		}
	}
}
