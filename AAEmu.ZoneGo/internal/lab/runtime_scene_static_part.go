package lab

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
)

// One lease per live owner loop; ALL NPC lives share the immutable environment
// source. The full provisioning ticket and scene identity qualify this scope.
// This is Go-owned installation, not a borrowed retail pointer or native ID.
type runtimeSceneStaticPart struct {
	ticket runtimeowner.Ticket
	scope  [32]byte
	lease  *geometry.FreshStaticMeshPartLeaseLab
}

func staticPartScopeForTicket(scene [32]byte, t runtimeowner.Ticket) ([32]byte, error) {
	if scene == ([32]byte{}) || t.ZoneID <= 0 || t.ActorEpoch == 0 || t.Generation == 0 || t.ControlSerial == 0 {
		return [32]byte{}, fmt.Errorf("static part requires current scene and complete owner ticket")
	}
	//Exact integer bits: no formatting, truncated epoch or ID/session alias.
	var raw [88]byte
	copy(raw[:32], scene[:])
	at := 32
	word := func(v uint32) { binary.LittleEndian.PutUint32(raw[at:], v); at += 4 }
	wide := func(v uint64) { binary.LittleEndian.PutUint64(raw[at:], v); at += 8 }
	word(uint32(t.ZoneID))
	word(t.NormalInstanceID)
	word(t.ActorInstanceID)
	wide(t.Generation)
	wide(t.ControlSerial)
	wide(t.ActorEpoch)
	word(t.RuntimeWorldID)
	word(t.TransformInstanceID)
	word(t.SpatialZoneID)
	word(t.WorldSpawnRouteInstanceID)
	word(t.NormalSessionID)
	return sha256.Sum256(raw[:]), nil
}

func (s *runtimeSceneOwner) installStaticPart(ticket runtimeowner.Ticket) error {
	if s == nil || s.environment == nil || s.environment.staticRaySource == nil {
		return nil
	}
	if s.staticPart != nil || s.environment.scene == nil {
		return fmt.Errorf("static part installation cannot overwrite a live owner")
	}
	info, ok := s.environment.staticRaySource.Info()
	if !ok || !s.environment.scene.ContainsSourcePartLab(info.RecordRow, info.PhysicalID, info.NodeID, info.MeshID, info.Slot) {
		return fmt.Errorf("static part is outside the configured source set")
	}
	scope, err := staticPartScopeForTicket(s.environment.scene.Identity(), ticket)
	if err != nil {
		return err
	}
	lease, err := geometry.NewFreshStaticMeshPartLeaseLab(s.environment.staticRaySource, scope)
	if err != nil {
		return err
	}
	s.staticPart = &runtimeSceneStaticPart{ticket: ticket, scope: scope, lease: lease}
	return nil
}

func (p *runtimeSceneStaticPart) close() {
	if p != nil {
		p.lease.Close()
		p.lease = nil
		p.scope = [32]byte{}
		p.ticket = runtimeowner.Ticket{}
	}
}

// No caller may reconstruct a current lease from epoch or actor ID alone. This
// provider returns only a scoped mesh candidate. It does NOT implement the AI
// ray outcome callback, World clear, actor shape qualification or damage rights.
func (p *runtimeSceneStaticPart) candidate(ticket runtimeowner.Ticket, q geometry.FreshStaticMeshPartQueryLab) (geometry.FreshStaticMeshPartCandidateLab, bool, error) {
	if p == nil || p.lease == nil || ticket != p.ticket {
		return geometry.FreshStaticMeshPartCandidateLab{}, false, fmt.Errorf("stale or absent scene part owner")
	}
	return p.lease.Candidate(p.scope, q)
}

type runtimeScenePairStaticCandidate struct {
	Pair      runtimeowner.ScenePairSnapshotLab
	Candidate geometry.FreshStaticMeshPartCandidateLab
	//Exact Go lives to exclude when a complete physics provider is installed.
	//This static-only candidate store contains no actor bodies. These values
	//do NOT prove native entity-pointer exclusion or complete World coverage.
	ExcludedActors [2]entity.GoActorRef
}

// pairCandidate fences both actor lives/H4 baselines before AND after the
// current part query. The caller still owns qualification of the raw ray (for
// example its native Aim-sphere origin/delta); merely binding identity cannot
// make arbitrary supplied ray coordinates an actual Actor Aim query. No AI ray
// outcome, action, target change or damage authority is created by this method.
func (p *runtimeSceneStaticPart) pairCandidate(owner *runtimeowner.Owner, ticket runtimeowner.Ticket, pair runtimeowner.ScenePairBindingLab, q geometry.FreshStaticMeshPartQueryLab) (runtimeScenePairStaticCandidate, bool, error) {
	before, err := owner.CurrentScenePairLab(ticket, pair)
	if err != nil {
		return runtimeScenePairStaticCandidate{}, false, err
	}
	candidate, found, err := p.candidate(ticket, q)
	if err != nil {
		return runtimeScenePairStaticCandidate{}, false, err
	}
	after, err := owner.CurrentScenePairLab(ticket, pair)
	if err != nil || before != after {
		if err == nil {
			err = fmt.Errorf("Scene pair changed during static candidate query")
		}
		return runtimeScenePairStaticCandidate{}, false, err
	}
	return runtimeScenePairStaticCandidate{Pair: after, Candidate: candidate, ExcludedActors: [2]entity.GoActorRef{after.Caster, after.Target}}, found, nil
}
