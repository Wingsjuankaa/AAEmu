package lab

import (
	"errors"
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestSceneRouteFailureClassificationAndRetiredLifeCleanup(t *testing.T) {
	for _, c := range []struct {
		err    error
		reason string
	}{{geometry.ErrNoRoute, "no_route"}, {fmt.Errorf("context: %w", geometry.ErrSearchLimit), "search_limit"}, {errSceneRouteClearance, "static_clearance"}, {errors.New("malformed source"), ""}, {nil, ""}} {
		if sceneRouteUnavailableReason(c.err) != c.reason {
			t.Fatal("route error classified incorrectly", c)
		}
	}
	owner, observations, actors := sceneControllerFixture(t)
	s, err := owner.bindObservation(observations[0], actors[0])
	if err != nil {
		t.Fatal(err)
	}
	target := entity.GoActorRef{ID: 300, Kind: wire.GoActorCharacter, Epoch: 77, WorldToken: 9, Generation: 3}
	s.routeKey = runtimeSceneRouteKey{target: target}
	s.routeKeyKnown = true
	s.routeBlockReason = "no_route"
	first := s.event(1)
	if first == nil || first.RouteBlock == nil {
		t.Fatal("missing first blocked event")
	}
	// Reused ID/different life may not invalidate the current failure entry.
	other := target
	other.Generation++
	owner.forget(other)
	if !s.routeKeyKnown || s.routeKey.target != target {
		t.Fatal("unrelated life reset route metadata")
	}
	owner.forget(entity.GoActorRef{})
	if !s.routeKeyKnown {
		t.Fatal("unassigned slot reset another life")
	}
	s.routeKey.goal[0]++
	if event := s.event(2); event == nil || event.RouteBlock == nil || event.RouteBlock.Goal == first.RouteBlock.Goal {
		t.Fatal("new blocked goal lost correlation or mutated prior detached event")
	}
	owner.forget(target)
	if s.routeKeyKnown || s.routeBlockReason != "" || s.route != nil {
		t.Fatal("exact retired target retained planning state")
	}
	s.routeKeyKnown = true
	s.routeBlockReason = "no_route"
	s.routeKey.target = target
	owner.close()
	if s.routeKeyKnown || s.routeBlockReason != "" || len(owner.states) != 0 {
		t.Fatal("closed owner retained route state")
	}
}
