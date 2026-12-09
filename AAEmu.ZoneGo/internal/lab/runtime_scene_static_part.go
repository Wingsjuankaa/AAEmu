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

type runtimeSceneAimStaticCandidate struct {
	Aim                    runtimeowner.SceneAimPairSnapshotLab
	Geometry               entity.AISphereGeometryResultLab
	Outcome                entity.AISkillRayOutcomeLab
	Query                  entity.AISkillRayQueryLab
	Static                 runtimeScenePairStaticCandidate
	HasQuery, HasCandidate bool
}

// Consume only a World read accepted by this exact Go owner. The existing AI
// geometry component constructs the surface endpoint; caller-supplied shapes
// are overwritten. Effective range/angle/definition still require qualification.
// A positive is limited to the CURRENT Go-owned fresh static source: original
// geometry/pose/material, native local BV route, opaque contact and exact lives.
// That source alone can block this ray; missing other World shapes cannot make
// an opaque positive clear. Absence/error stays Unknown, NEVER global Clear.
// This does not prove arbitrary retail entity flags, native closest-hit/order,
// full skill eligibility or permission to mutate World/Game.
func (p *runtimeSceneStaticPart) aimGeometryCandidate(owner *runtimeowner.Owner, ticket runtimeowner.Ticket, binding runtimeowner.SceneAimPairBindingLab, input entity.AISphereGeometryInputLab, retainedDistance float32, budget int) (runtimeSceneAimStaticCandidate, error) {
	var out runtimeSceneAimStaticCandidate
	aim, err := owner.CurrentSceneAimPairLab(ticket, binding)
	if err != nil {
		return out, err
	}
	pair, err := owner.BindScenePairWitnessLab(ticket, aim.Pair.Witness)
	if err != nil {
		return out, err
	}
	out.Aim = aim
	input.ShapesKnown = true
	input.Source = aim.Source
	input.Target = aim.Target
	out.Geometry, err = entity.EvaluateAISphereGeometryLab(input, func(q entity.AISkillRayQueryLab) (entity.AISkillRayOutcomeLab, error) {
		out.Query = q
		out.HasQuery = true
		out.Static, out.HasCandidate, out.Outcome, err = p.pairRayCandidate(owner, ticket, pair, q, retainedDistance, budget)
		return out.Outcome, err
	})
	if _, e := owner.CurrentSceneAimPairLab(ticket, binding); e != nil {
		return runtimeSceneAimStaticCandidate{}, e
	}
	return out, err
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

// aimSurfaceCandidate consumes the original surface ray independently of skill
// modifiers. It supplies only a source-scoped veto; a miss is still Unknown.
func (p *runtimeSceneStaticPart) aimSurfaceCandidate(owner *runtimeowner.Owner, ticket runtimeowner.Ticket, binding runtimeowner.SceneAimPairBindingLab) (runtimeSceneAimStaticCandidate, error) {
	var out runtimeSceneAimStaticCandidate
	aim, err := owner.CurrentSceneAimPairLab(ticket, binding)
	if err != nil {
		return out, err
	}
	pair, err := owner.BindScenePairWitnessLab(ticket, aim.Pair.Witness)
	if err != nil {
		return out, err
	}
	out.Aim = aim
	out.Query, out.HasQuery, err = entity.BuildAIAimSurfaceRayLab(aim.Source, aim.Target, false)
	if err != nil {
		return out, err
	}
	if out.HasQuery {
		// Exact admitted source137 has1724 triangles. This bounds source work,
		// not native World coverage. Retained distance is the native fresh value.
		out.Static, out.HasCandidate, out.Outcome, err = p.pairRayCandidate(owner, ticket, pair, out.Query, geometry.InitialSkillRayRetainedDistanceIEEELab(), 1724)
	}
	if _, e := owner.CurrentSceneAimPairLab(ticket, binding); e != nil {
		return runtimeSceneAimStaticCandidate{}, e
	}
	return out, err
}

func (p *runtimeSceneStaticPart) pairRayCandidate(owner *runtimeowner.Owner, ticket runtimeowner.Ticket, pair runtimeowner.ScenePairBindingLab, q entity.AISkillRayQueryLab, retainedDistance float32, budget int) (runtimeScenePairStaticCandidate, bool, entity.AISkillRayOutcomeLab, error) {
	query := geometry.FreshStaticMeshPartQueryLab{Ray: geometry.PhysicalRayIEEE{Origin: geometry.Vec3{X: q.Origin[0], Y: q.Origin[1], Z: q.Origin[2]}, Delta: geometry.Vec3{X: q.Delta[0], Y: q.Delta[1], Z: q.Delta[2]}}, RayFlags: q.RayFlags, RetainedDistance32: retainedDistance, TriangleBudget: budget}
	result, found, err := p.pairCandidate(owner, ticket, pair, query)
	outcome := entity.AISkillRayUnknownLab
	if err == nil && found && result.Candidate.Selection.Opaque && result.Candidate.Route.Length > 0 && q.EntityMask&1 != 0 && q.MaxHits == 1 && q.ExcludeSourceAndTarget {
		outcome = entity.AISkillRayBlockedLab
	}
	return result, found, outcome, err
}
