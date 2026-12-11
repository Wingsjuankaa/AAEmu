package lab

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// This opt-in cohort uses explicitly provisioned guard8172 lives and observed Characters. World
// guards are explicitly lab integration policy, not native raw flag parity.
// The AI adapter's live mapping remains open: the source server range is an
// explicit World61 proxy here, never presented as a captured native AI getter.
type RuntimeSceneConfig struct {
	HoldPosition       *RuntimeSceneHoldPositionConfig       `json:"hold_position,omitempty"`
	Roaming            *RuntimeSceneRoamingConfig            `json:"roaming,omitempty"`
	Policy             string                                `json:"policy"`
	Navigation         *entity.NavigationConfig              `json:"navigation"`
	StaticSource       entity.NavigationAsset                `json:"static_source"`
	StaticSpec         geometry.StaticSceneSpecLab           `json:"static_spec"`
	MeshProjections    []RuntimeSceneProjectionLab           `json:"static_mesh_projections,omitempty"`
	BasicSkillID       uint32                                `json:"basic_skill_id"`
	BasicMaxRange      float32                               `json:"basic_max_range"`
	MaxRouteDistance   float64                               `json:"max_route_distance"`
	DeathRespawn       bool                                  `json:"death_respawn,omitempty"`
	FreshStaticPart137 *geometry.FreshStaticMeshPartFilesLab `json:"fresh_static_part137,omitempty"`
}

// A projection refines one exact archived physical part of the configured
// static set. It is loaded once and shared; it grants no dynamic/ground authority.
type RuntimeSceneProjectionLab struct {
	CGF    entity.NavigationAsset               `json:"cgf"`
	Frames entity.NavigationAsset               `json:"frames"`
	Spec   geometry.StaticMeshProjectionSpecLab `json:"spec"`
}
type runtimeSceneEnvironment struct {
	roamingAreas    map[uint32]*entity.SelfRoamingWorldAreaLab // Immutable source/frame only, shared across lives.
	config          *RuntimeSceneConfig
	scene           *geometry.CompiledStaticSceneLab
	populationRules map[uint32]*spawn.Rules // Immutable values by original spawner type, shared by owners.
	staticRaySource *geometry.FreshStaticMeshPartSourceLab
}

// Each explicit scene has its own source scope. Shared configuration pointers
// are prepared once for all their assignments; no peer starts until all groups
// have passed. Defaults preserve the existing single-zone JSON contract.
// A source binding selects only this spawn's immutable scene/environment. It
// creates no owner, actor store, ticker or protocol. All sources preflight before
// any peer connects; a binding must identify an actual descriptor exactly once.
type RuntimeSpawnSceneBinding struct {
	SpawnerID uint32              `json:"spawner_id"`
	Scene     *RuntimeSceneConfig `json:"scene"`
}

func partitionRuntimeSceneAssignments(c *RuntimeConfig) (map[*RuntimeSceneConfig][]RuntimeAssignment, []*RuntimeSceneConfig, []map[uint32]*RuntimeSceneConfig, error) {
	groups := map[*RuntimeSceneConfig][]RuntimeAssignment{}
	var order []*RuntimeSceneConfig
	bindings := make([]map[uint32]*RuntimeSceneConfig, len(c.Zones))
	for i, z := range c.Zones {
		base := z.Scene
		if base == nil {
			base = c.Scene
		}
		// These qualified RNG-free profiles share identical immutable environments
		// within one owner. Existing roaming stream identities stay untouched.
		sharedHold := map[string]*RuntimeSceneConfig{}
		internHold := func(scene *RuntimeSceneConfig) (*RuntimeSceneConfig, error) {
			if scene == nil || (scene.Policy != runtimeHoldPositionBasic4Policy && scene.Policy != runtimeHoldDefinedFist3Policy && !holdNoPosture10584(scene)) {
				return scene, nil
			}
			data, err := json.Marshal(scene)
			if err != nil {
				return nil, err
			}
			key := string(data)
			if prior := sharedHold[key]; prior != nil {
				return prior, nil
			}
			sharedHold[key] = scene
			return scene, nil
		}
		if _, err := internHold(base); err != nil {
			return nil, nil, nil, fmt.Errorf("shared hold base configuration: %w", err)
		}
		if len(z.SpawnScenes) > len(z.Spawns) || len(z.SpawnScenes) > 0 && base == nil {
			return nil, nil, nil, fmt.Errorf("spawn scene bindings require bounded descriptors and a default scene")
		}
		if base != nil && len(z.Spawns) == 0 {
			return nil, nil, nil, fmt.Errorf("scene requires an NPC source cohort")
		}
		selected := make(map[uint32]*RuntimeSceneConfig, len(z.SpawnScenes))
		for _, binding := range z.SpawnScenes {
			if binding.SpawnerID == 0 || binding.Scene == nil || selected[binding.SpawnerID] != nil || binding.Scene == base {
				return nil, nil, nil, fmt.Errorf("distinct non-null spawn scene binding required")
			}
			shared, err := internHold(binding.Scene)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("shared hold configuration: %w", err)
			}
			selected[binding.SpawnerID] = shared
		}
		bindings[i] = selected
		partitions := map[*RuntimeSceneConfig][]entity.Spawn{}
		used := map[uint32]bool{}
		var localOrder []*RuntimeSceneConfig
		for _, spawn := range z.Spawns {
			scene := base
			if override := selected[spawn.SpawnerID]; override != nil {
				if used[spawn.SpawnerID] && (override.Roaming == nil || override.Roaming.SelfArea == nil) {
					return nil, nil, nil, fmt.Errorf("ambiguous repeated bound spawner")
				}
				used[spawn.SpawnerID] = true
				scene = override
			}
			if scene == nil {
				continue
			}
			if _, ok := partitions[scene]; !ok {
				localOrder = append(localOrder, scene)
			}
			partitions[scene] = append(partitions[scene], spawn)
		}
		if len(used) != len(selected) || len(selected) > 0 && len(partitions[base]) == 0 {
			return nil, nil, nil, fmt.Errorf("unused spawn scene binding or absent default cohort")
		}
		for _, scene := range localOrder {
			if _, ok := groups[scene]; !ok {
				order = append(order, scene)
			}
			local := z
			local.Spawns = partitions[scene]
			local.Scene = scene
			local.SpawnScenes = nil
			local.spawnEnvironments = nil
			local.qualifiedAggressiveNeighbor = qualifiedAggressiveNeighborOwner(z, base, selected)
			groups[scene] = append(groups[scene], local)
		}
	}
	return groups, order, bindings, nil
}

func prepareRuntimeScene(c *RuntimeConfig, content *entity.Content) error {
	groups, order, bindings, err := partitionRuntimeSceneAssignments(c)
	if err != nil {
		return err
	}
	prepared := map[*RuntimeSceneConfig]*runtimeSceneEnvironment{}
	staticSources := map[runtimeSceneStaticCacheKey]*geometry.CompiledStaticSceneLab{}
	for _, scene := range order {
		local := RuntimeConfig{Profile: c.Profile, Scene: scene, Zones: groups[scene]}
		if err := prepareRuntimeSceneGroupCached(&local, content, staticSources); err != nil {
			return err
		}
		prepared[scene] = local.sceneEnvironment
	}
	// Publish prepared pointers only after EVERY source/cohort passed.
	c.sceneEnvironment = prepared[c.Scene]
	for i := range c.Zones {
		scene := c.Zones[i].Scene
		if scene == nil {
			scene = c.Scene
		}
		c.Zones[i].sceneEnvironment = prepared[scene]
		c.Zones[i].spawnEnvironments = nil
		if len(bindings[i]) > 0 {
			c.Zones[i].spawnEnvironments = make(map[uint32]*runtimeSceneEnvironment, len(bindings[i]))
			for id, source := range bindings[i] {
				c.Zones[i].spawnEnvironments[id] = prepared[source]
			}
		}
	}
	return nil
}

type runtimeSceneStaticCacheKey struct {
	SourceSHA string
	Spec      geometry.StaticSceneSpecLab
}

func prepareRuntimeSceneGroup(c *RuntimeConfig, content *entity.Content) error {
	return prepareRuntimeSceneGroupCached(c, content, nil)
}

// Different nav cells may refer to the same immutable physical cell (3497 and
// scene142). Reuse that exact verified source pointer during this preflight;
// no extra geometry copy, persistent cache or lookup in the owner tick.
func prepareRuntimeSceneGroupCached(c *RuntimeConfig, content *entity.Content, cache map[runtimeSceneStaticCacheKey]*geometry.CompiledStaticSceneLab) error {
	if c.Scene == nil {
		return nil
	}
	s := c.Scene
	roaming := s.Policy == runtimeRoaming3497Policy || reactiveRoaming3497(s) || aggressiveRoaming(s)
	hold := holdPositionScene(s)
	guard := s.Policy == "world-basic2-front-guard8172-lab-v1"
	if c.Profile != ZoneSceneProfile || (!roaming && !guard && !hold) || s.Navigation == nil ||
		math.IsNaN(s.MaxRouteDistance) || s.MaxRouteDistance <= 0 || s.MaxRouteDistance > 100 || s.StaticSource.SHA256 != s.StaticSpec.SHA256 {
		return fmt.Errorf("explicit qualified scene policy and source required")
	}
	if guard && (s.Roaming != nil || s.HoldPosition != nil || s.BasicSkillID != 2 || s.BasicMaxRange != 4) {
		return fmt.Errorf("explicit guard8172 scene required")
	}
	if hold {
		if err := prepareRuntimeHoldPosition3484(s, c.Zones, content); err != nil {
			return err
		}
	}
	if roaming {
		if err := prepareRuntimeRoaming3497(s, c.Zones, content); err != nil {
			return err
		}
	}

	selfAreas, err := prepareRuntimeSelfRoamingAreas(s, c.Zones, content)
	if err != nil {
		return err
	}

	for _, z := range c.Zones {
		if len(z.Spawns) < 1 || len(z.Spawns) >= z.Capacity || z.Capacity > 128 {
			return fmt.Errorf("scene requires bounded guard slots and Player capacity")
		}
		seen := make(map[uint32]bool, len(z.Spawns))
		for _, spawn := range z.Spawns {
			if guard && spawn.TemplateID != 8172 || seen[spawn.SpawnerID] && selfAreas[spawn.SpawnerID] == nil {
				return fmt.Errorf("scene requires distinct original guard8172 spawn descriptors")
			}
			seen[spawn.SpawnerID] = true
		}
	}
	m := entity.LabMotion{Navigation: s.Navigation}
	if err := m.PrepareNavigation(content); err != nil {
		return err
	}
	for _, z := range c.Zones {
		validate := s.Navigation.ValidateSpawns
		if len(selfAreas) > 0 {
			validate = s.Navigation.ValidateSpawnerCohortLab
		}
		if err := validate(z.Spawns); err != nil {
			return err
		}
	}
	var static *geometry.CompiledStaticSceneLab
	var staticRaySource *geometry.FreshStaticMeshPartSourceLab
	key := runtimeSceneStaticCacheKey{SourceSHA: s.StaticSource.SHA256, Spec: s.StaticSpec}
	share := len(s.MeshProjections) == 0 && s.FreshStaticPart137 == nil
	if share {
		static = cache[key]
		if static != nil {
			// Same bytes/spec may have a different mounted path. Authenticate that
			// path before sharing the immutable scene; projections stay separate.
			if err := asset.Verify(s.StaticSource.Path, s.StaticSource.SHA256, geometry.MaxCompiledStaticSceneSourceBytesLab); err != nil {
				return err
			}
		}
	}
	if static == nil {
		var err error
		static, staticRaySource, err = prepareRuntimeSceneStaticSources(s)
		if err != nil {
			return err
		}
		if share && cache != nil {
			cache[key] = static
		}
	}
	populationRules, err := prepareScenePopulationRules(c, content)
	if err != nil {
		return err
	}

	c.sceneEnvironment = &runtimeSceneEnvironment{config: s, scene: static, populationRules: populationRules, staticRaySource: staticRaySource, roamingAreas: selfAreas}
	return nil
}

// One construction path for the production Scene and its original-source test.
// Load the exact installed source BEFORE compiling its matching XY refinement.
// Neither the current lease nor its footprint may silently omit the other.
func prepareRuntimeSceneStaticSources(s *RuntimeSceneConfig) (*geometry.CompiledStaticSceneLab, *geometry.FreshStaticMeshPartSourceLab, error) {
	if s == nil || s.StaticSource.SHA256 != s.StaticSpec.SHA256 || len(s.MeshProjections) > 1 {
		return nil, nil, fmt.Errorf("scene static source scope/count")
	}
	projections := make([]*geometry.StaticMeshProjectionLab, 0, len(s.MeshProjections)+1)
	for _, input := range s.MeshProjections {
		if input.CGF.SHA256 != input.Spec.CGFSHA256 || input.Frames.SHA256 != input.Spec.FrameSourceSHA256 || input.Spec.SceneSHA256 != s.StaticSpec.SHA256 {
			return nil, nil, fmt.Errorf("scene projection source identity disagreement")
		}
		projection, err := geometry.LoadStaticMeshProjectionLab(input.CGF.Path, input.Frames.Path, input.Spec)
		if err != nil {
			return nil, nil, err
		}
		projections = append(projections, projection)
	}
	var source *geometry.FreshStaticMeshPartSourceLab
	if s.FreshStaticPart137 != nil {
		var err error
		source, err = geometry.LoadFreshStaticMeshPart137Lab(*s.FreshStaticPart137)
		if err != nil {
			return nil, nil, err
		}
		projection, err := source.StaticProjectionLab(s.StaticSpec.SHA256)
		if err != nil {
			return nil, nil, err
		}
		projections = append(projections, projection)
	}
	scene, err := geometry.LoadCompiledStaticSceneWithProjectionsLab(s.StaticSource.Path, s.StaticSpec, projections)
	if err != nil {
		return nil, nil, err
	}
	return scene, source, nil
}

type RuntimeSceneEvent struct {
	LastAttackMove *RuntimeAttackMoveEvent    `json:"last_attack_move,omitempty"`
	Backoff        *RuntimeAttackBackoffEvent `json:"attack_backoff,omitempty"`

	Roaming                  *RuntimeSceneRoamingEvent `json:"roaming,omitempty"`
	HoldPosition             *RuntimeSceneHoldEvent    `json:"hold_position,omitempty"`
	Phase                    string                    `json:"phase"`
	Encounter                uint64                    `json:"encounter"`
	CompletedEncounters      uint64                    `json:"completed_encounters"`
	NPC, Target              entity.GoActorRef
	EncounterHome            [3]float32                   `json:"encounter_home"`
	NPCRevision              uint64                       `json:"npc_revision"`
	SkillAttempts            int                          `json:"skill_attempts"`
	DamageObserved           bool                         `json:"damage_observed"`
	DamageObservations       int                          `json:"damage_observations"`
	ConfiguredStaticSegments int                          `json:"configured_static_segments"`
	SourceStaticBlocked      bool                         `json:"source_static_blocked,omitempty"`
	RouteBlock               *RuntimeSceneRouteBlockEvent `json:"route_block,omitempty"`
	// This is not global collision, native flag/AI/clock or gameplay readiness.
}

type runtimeSceneRun struct {
	roaming *runtimeSceneRoamingRun
	hold    *runtimeSceneHoldRun

	env                                    *runtimeSceneEnvironment
	staticPart                             *runtimeSceneStaticPart
	aimTarget                              entity.GoActorRef
	aimRead                                runtimeowner.SceneAimPairReadLab
	aimRequested                           runtimeowner.ScenePairWitnessLab
	aimChecked                             bool
	aimBlocked                             bool
	planner                                *entity.GroundRoutePlannerLab
	spawn                                  entity.Spawn
	slot                                   int
	snapshotSHA                            [32]byte
	npc, target                            entity.GoActorRef
	home, homeRotation                     [3]float32 // Immutable observed spawn anchor, never predicted pose.
	route                                  *entity.GroundRouteCandidateLab
	routeScale                             float32
	routeKey                               runtimeSceneRouteKey
	routeKeyKnown                          bool
	routeBlockReason, lastRouteBlockReason string
	next                                   int
	lastRouteBlockKey                      runtimeSceneRouteKey
	phase, lastEmitted                     string
	issuedRevision, skillTargetRevision    uint64
	beforeHP                               int32
	lastSkillAttempt                       time.Duration
	skillReceiptAt                         time.Duration
	attempts, segments                     int
	acceptedSkills, damageObservations     int
	damage, skillAck                       bool
	encounter, completedEncounters         uint64 // Local correlation, not a native AI state ID.
	clearConfirmed                         bool
	clearFactsFloor, stopObservationFloor  uint64
	pendingRetarget                        entity.GoActorRef // Only a correlated World ACK changes target.
}

func sceneAliveVisible(s wire.ActorObservationState) bool {
	return s.HP > 0 && s.Flags&wire.ActorObservationVisible != 0 && s.Flags&(wire.ActorObservationDead|wire.ActorObservationStealth|wire.ActorObservationNoFight) == 0
}
func sceneDistance(a, b [3]float32) float64 {
	x, y, z := float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2])
	return math.Sqrt(x*x + y*y + z*z)
}

// Diagnostic counters saturate; a long encounter must not overflow or acquire
// an arbitrary lifetime budget. They never authorize a World application.
func incrementSceneCount(value int) int {
	const limit = 1<<31 - 1
	if value >= limit {
		return limit
	}
	return value + 1
}

// This is a lab proposal throttle only. Actual swing speed, bonuses, GCD and
// cooldown remain Skill.Use's World decision; NoChange is not a failed owner.
func (s *runtimeSceneRun) basicProposalReady(now time.Duration) bool {
	return now >= 0 && (s.attempts == 0 || now >= s.lastSkillAttempt && now-s.lastSkillAttempt >= 300*time.Millisecond)
}

func (s *runtimeSceneRun) recordBasicProposal(target entity.GoActorObservationView, now time.Duration) {
	// Capture the current confirmed target for THIS proposal, never an ACK pose
	// or a prior hit's HP. The caller has already checked life/range/pending.
	s.beforeHP, s.skillTargetRevision = target.State.HP, target.WorldStateRevision
	s.skillAck = false
	s.attempts = incrementSceneCount(s.attempts)
	s.lastSkillAttempt = now
}

func (s *runtimeSceneRun) event(revision uint64) *RuntimeSceneEvent {
	if s == nil || s.phase == s.lastEmitted && s.routeBlockReason == s.lastRouteBlockReason && (s.routeBlockReason == "" || s.routeKey == s.lastRouteBlockKey) {
		return nil
	}
	s.lastEmitted, s.lastRouteBlockReason = s.phase, s.routeBlockReason
	s.lastRouteBlockKey = s.routeKey
	var block *RuntimeSceneRouteBlockEvent
	if s.routeBlockReason != "" {
		block = &RuntimeSceneRouteBlockEvent{Reason: s.routeBlockReason, Target: s.routeKey.target, Start: s.routeKey.start, Goal: s.routeKey.goal}
	}
	return &RuntimeSceneEvent{LastAttackMove: s.lastAttackMoveEvent(), Backoff: s.backoffEvent(), Roaming: s.roaming.event(), HoldPosition: s.holdEvent(), Phase: s.phase, Encounter: s.encounter, CompletedEncounters: s.completedEncounters, NPC: s.npc, Target: s.target, EncounterHome: s.home, NPCRevision: revision, SkillAttempts: s.attempts, DamageObserved: s.damage, DamageObservations: s.damageObservations, ConfiguredStaticSegments: s.segments, SourceStaticBlocked: s.aimBlocked, RouteBlock: block}
}
func (s *runtimeSceneRun) acknowledge(a wire.ZoneActionAck, now time.Duration) {
	if s == nil {
		return
	}
	if a.Life.Token != s.npc.WorldToken || a.Life.ID != s.npc.ID || a.Life.Kind != s.npc.Kind || a.Ticket.ActorEpoch != s.npc.Epoch || a.Ticket.ActorInstanceID != s.npc.InstanceID {
		return
	}
	ok := a.Status == wire.ZoneActionApplied || a.Status == wire.ZoneActionNoChange
	if s.hold != nil && s.acknowledgeHold(a, ok, now) {
		return
	}
	if s.roaming != nil && !s.roaming.combat {
		if a.Kind == wire.ZoneActionMove && s.phase == "roaming_stopping" {
			if ok {
				s.stopObservationFloor = a.BaselineRevision
				s.phase = "roaming_confirming_stop"
			} else {
				s.phase = "roaming_stop_retry"
			}
		}
		return
	}
	r := s.originalAttack()
	if r != nil && r.combat && a.Kind == wire.ZoneActionMove && s.phase == "attack_backoff_stopping" {
		if ok {
			s.stopObservationFloor = a.BaselineRevision
			s.phase = "attack_backoff_confirming_stop"
		} else {
			s.phase = "attack_backoff_stop_retry"
		}
		return
	}
	switch a.Kind {
	case wire.SceneActionSetTarget:
		if s.pendingRetarget != (entity.GoActorRef{}) {
			if ok {
				s.target = s.pendingRetarget
				s.clearConfirmed, s.skillAck = false, false
				s.skillTargetRevision, s.beforeHP = 0, 0
				if r != nil {
					r.backoff, r.backoffDue = nil, false
					r.lastAttackMoveKnown = false
				}
			}
			// A stale proposal leaves prior attention and its home intact. Retry
			// from fresh facts instead of restarting roaming or the encounter.
			s.pendingRetarget, s.route, s.phase = entity.GoActorRef{}, nil, "chasing"
			return
		}
		if ok {
			s.phase = "chasing"
		} else {
			s.phase = "idle"
			s.route = nil
			if s.roaming != nil {
				s.roaming.combat = false
				s.home, s.homeRotation = s.roaming.idleHome, s.roaming.idleRotation
				s.phase = "roaming_suspended"
			}
			if s.hold != nil {
				s.hold.combat = false
				s.phase = "hold_enter"
			}
		}
	case wire.SceneActionClearTarget:
		if ok {
			if r != nil {
				r.backoff = nil
				r.backoffDue = false
				r.lastAttackMoveKnown = false
			}
			s.clearConfirmed = true
			s.phase = "returning"
			s.route = nil
		}
	case wire.SceneActionUseBasicSkill:
		if a.Status == wire.ZoneActionApplied && a.Effects == wire.SceneActionSkillAccepted {
			s.skillAck = true
			if r != nil && r.combat {
				r.backoffDue = true
			}
			s.acceptedSkills = incrementSceneCount(s.acceptedSkills)
			s.skillReceiptAt = now
			s.phase = "waiting_damage"
		} else {
			s.skillAck = false
			if a.Status == wire.ZoneActionNoChange {
				// Back off from the actual cooldown reply as well as the send.
				// This creates no permission when the next interval elapses.
				s.lastSkillAttempt = max(s.lastSkillAttempt, now)
			}
			s.phase = "chasing"
		}
	case wire.ZoneActionMove:
		if s.phase == "stopping_home" && ok {
			s.stopObservationFloor = a.BaselineRevision
			s.phase = "confirming_return"
		}
	}
}

// Return Lua re-enables aggro and leaves its return behavior; it does not make
// this life terminal. These are explicit lab admission gates for the same
// World-owned life, not an implementation of native run_command_set internals.
func (s *runtimeSceneRun) readyAfterReturn(obs entity.GoActorObservationView, m wire.NPCMobility, facts aggro.WorldThreatFactsOwnerStateLab, known, hasTarget bool) bool {
	return s != nil && s.clearConfirmed && !hasTarget && known && facts.WorldRevision > 0 && facts.WorldRevision >= s.clearFactsFloor &&
		facts.Owner.ID == s.npc.ID && facts.Owner.Token == s.npc.WorldToken && facts.Owner.Generation == s.npc.Generation && facts.Owner.Kind == uint8(s.npc.Kind) &&
		facts.RowCount == 0 && !facts.OwnerDead && !facts.OperationallyPruned &&
		obs.WorldStateRevision > s.stopObservationFloor && obs.WorldStateRevision > s.issuedRevision &&
		m.ObservationRevision == obs.WorldStateRevision && m.Flags&wire.NPCMobilityInBattle == 0 &&
		sceneAliveVisible(obs.State) && obs.State.Flags&wire.ActorObservationReturning == 0 && sceneDistance(obs.State.WorldPosition, s.home) <= 2
}

func (s *runtimeSceneRun) resetEncounter() {
	// Preserve full life, immutable home/rotation/spawn, global observation
	// revision and last attempt clock. No reset creates World HP, pose or time.
	s.target, s.route, s.routeScale, s.next = entity.GoActorRef{}, nil, 0, 0
	s.pendingRetarget = entity.GoActorRef{}
	s.clearAimRead()
	s.clearRouteState()
	s.skillTargetRevision, s.beforeHP, s.skillReceiptAt = 0, 0, 0
	s.attempts, s.acceptedSkills, s.segments = 0, 0, 0
	s.damageObservations = 0
	s.damage, s.skillAck, s.clearConfirmed = false, false, false
	s.clearFactsFloor, s.stopObservationFloor = 0, 0
	s.phase = "idle"
	if r := s.originalAttack(); r != nil {
		*r = runtimeSceneAttackRun{}
	}
	if s.roaming != nil {
		s.roaming.combat, s.roaming.suspended, s.roaming.active = false, false, false
		s.roaming.backoffDue, s.roaming.backoff = false, nil
		s.roaming.runGoal, s.roaming.runGoalKnown = entity.OriginalRunGoalLab{}, false
		s.roaming.lastAttackMoveKnown = false
		s.home, s.homeRotation = s.roaming.idleHome, s.roaming.idleRotation
		s.phase = "roaming_idle"
	}
	if s.hold != nil {
		s.hold.wait = entity.OriginalGoalTimeoutLab{}
		s.hold.waitActive = false
		s.phase = "hold_enter"
	}
}

// Completion of the original World application precedes SkillAccepted, but a
// capture made before that application may still arrive after the receipt.
// Keep the request-time HP baseline through a bounded observation grace period.
// This timeout is lab policy, not a native skill duration or simulated damage.
func (s *runtimeSceneRun) observeSkillDamage(target entity.GoActorObservationView, now time.Duration) error {
	if r := s.originalAttack(); r != nil && r.combat {
		// Damage is an observation, not the completion gate of attack_Base.
		// The original World application receipt already completed this Use.
		// Retain its bounded HP witness while backoff/branch proceeds.
		if s.skillAck && target.WorldStateRevision > s.skillTargetRevision && target.State.HP < s.beforeHP {
			s.damage = true
			s.damageObservations = incrementSceneCount(s.damageObservations)
			s.skillAck = false
		} else if s.skillAck && now-s.skillReceiptAt >= 2*time.Second {
			s.skillAck = false
		}
		return nil
	}
	if s.phase == "damage_observed" {
		// Preserve one observable damage event, then continue against the same
		// living target. Fatal/invalid targets still follow exact Clear/return.
		if sceneAliveVisible(target.State) {
			s.phase = "chasing"
		}
		return nil
	}
	if s.phase != "waiting_damage" || !s.skillAck {
		return nil
	}
	if target.WorldStateRevision > s.skillTargetRevision && target.State.HP < s.beforeHP {
		s.damage = true
		s.damageObservations = incrementSceneCount(s.damageObservations)
		s.skillAck = false // This accepted attempt can observe at most one delta.
		s.phase = "damage_observed"
		return nil
	}
	if now-s.skillReceiptAt < 2*time.Second {
		return nil
	}
	// Immunity, absorption or a missed observation is not a lifetime limit on
	// combat. Retry through fresh pair validation and the authoritative World
	// cooldown; retain neither a predicted hit nor an unbounded impact wait.
	s.skillAck = false
	s.phase = "chasing"
	return nil
}

func (s *runtimeSceneRun) plan(a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, goal [3]float32) error {
	p, err := s.planner.Plan(entity.GroundRouteRequestLab{UnitID: a.Ref.ID, SpawnerID: s.spawn.SpawnerID, TemplateID: a.NPC.TemplateID, ModelID: m.ModelID, Scale: obs.State.Scale, Stance: byte(m.Stance), WorldStart: obs.State.WorldPosition, WorldGoal: geometry.Vec2{X: goal[0], Y: goal[1]}, MaxDistance: s.env.config.MaxRouteDistance, StaticScene: s.env.scene})
	if err != nil {
		return err
	}
	// Admit every source segment before following it; UNKNOWN never becomes a
	// straight fallback. Per-step quantized segments are checked again below.
	for i := 1; i < p.PointCount(); i++ {
		a, e := p.Point(i - 1)
		if e != nil {
			return e
		}
		b, e := p.Point(i)
		if e != nil {
			return e
		}
		if s.env.scene.SeparateSegmentForQueryLab(s.env.scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]}, geometry.Vec2{X: b[0], Y: b[1]}, p.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
			return errSceneRouteClearance
		}
	}
	s.route, s.next = p, 1
	s.routeScale = obs.State.Scale
	return nil
}

func nativeMoveTime() uint32 {
	n := time.Now().UTC()
	return uint32(n.Hour()*3600000 + n.Minute()*60000 + n.Second()*1000 + n.Nanosecond()/1000000)
}
func (s *runtimeSceneRun) stop(o *runtimeowner.Owner, t runtimeowner.Ticket, obs entity.GoActorObservationView, m wire.NPCMobility, rotation [3]int8, now time.Duration) (wire.Frame, bool, error) {
	if m.Flags&wire.NPCMobilityMovementAllowed == 0 {
		return wire.Frame{}, false, nil
	}
	b, err := wire.EncodePosition(obs.State.WorldPosition[0], obs.State.WorldPosition[1], obs.State.WorldPosition[2])
	if err != nil {
		return wire.Frame{}, false, err
	}
	p := wire.NewDecoder(b[:]).Position()
	flags := uint8(4)
	if m.Flags&wire.NPCMobilityInBattle != 0 {
		flags |= 8
	}
	f, err := o.RequestMove(t, s.npc, wire.UnitMove{ID: s.npc.ID, Time: nativeMoveTime(), Flags: flags, ActorFlags: 4, Stance: m.Stance, Alertness: m.Alertness, X: p.X, Y: p.Y, Z: p.Z, Rotation: rotation}, now)
	if err == nil {
		s.issuedRevision = obs.WorldStateRevision
	}
	return f, err == nil, err
}

// step runs ONLY in the existing Handle/Expire loop. No secondary simulation,
// timer, Registry or NPC position/HP prediction is created.
func (s *runtimeSceneRun) stepObservation(o *runtimeowner.Owner, t runtimeowner.Ticket, v runtimeowner.NPCObservation, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	if s == nil || v.Ref != s.npc || !v.HasObservation {
		return wire.Frame{}, false, nil, nil
	}
	obs := v.Observation
	event := s.event(obs.WorldStateRevision)
	if _, pending := o.ActionDeadline(); pending || obs.WorldStateRevision <= s.issuedRevision {
		return wire.Frame{}, false, event, nil
	}
	m, present := o.Mobility(s.npc)
	if !present || !sceneAliveVisible(obs.State) {
		return wire.Frame{}, false, event, nil
	}
	a, ok := o.Lookup(s.npc.ID)
	if !ok || a.Ref != s.npc {
		return wire.Frame{}, false, event, nil
	}
	if s.roaming != nil && !s.roaming.combat {
		if aggressiveRoaming(s.env.config) {
			frame, sent, detail, handled, err := s.stepAggressiveRoaming(o, t, a, obs, m, now)
			if handled || err != nil {
				return frame, sent, detail, err
			}
		}
		return s.stepRoamingObservation(o, t, a, obs, m, now)
	}
	if s.hold != nil && !s.hold.combat {
		return s.stepHoldObservation(o, t, a, obs, m, now)
	}
	if s.phase == "returned" {
		facts, err := o.SceneThreatState(s.npc)
		_, hasTarget := o.SceneTarget(s.npc)
		if s.readyAfterReturn(obs, m, facts, err == nil, hasTarget) {
			s.resetEncounter()
			return wire.Frame{}, false, s.event(obs.WorldStateRevision), nil
		}
		return wire.Frame{}, false, event, nil
	}
	issue := func(f wire.Frame, e error, phase string) (wire.Frame, bool, *RuntimeSceneEvent, error) {
		if e != nil {
			return wire.Frame{}, false, event, e
		}
		s.issuedRevision = obs.WorldStateRevision
		s.phase = phase
		return f, true, s.event(obs.WorldStateRevision), nil
	}
	if s.phase == "idle" {
		params, e := s.planner.ScenePerceptionLab(a.NPC.TemplateID, m.ModelID, m.AggroRangeGetterInt)
		if e != nil {
			return wire.Frame{}, false, event, e
		}
		ref, target, found, e := o.NearestObservedScenePlayerLab(obs.State.WorldPosition, params)
		if e != nil {
			return wire.Frame{}, false, event, e
		}
		if !found {
			return wire.Frame{}, false, event, nil
		}
		if s.completedEncounters >= wire.GoActorMaxCounter {
			return wire.Frame{}, false, event, fmt.Errorf("scene encounter correlation exhausted")
		}
		if ready, e := s.ensureRoute(a, obs, m, target.State.WorldPosition, ref); e != nil || !ready {
			return wire.Frame{}, false, s.event(obs.WorldStateRevision), e
		}
		if frame, out, ready, _, e := s.prepareAim(o, t, ref, now); e != nil || out || !ready {
			return frame, out, event, e
		}
		s.target = ref
		f, e := o.RequestSceneTarget(t, s.npc, ref, now)
		if e == nil {
			// A World-rejected acquisition can be retried within this encounter.
			// Only a completed return advances the ordinal for the next one.
			s.encounter = s.completedEncounters + 1
		}
		return issue(f, e, "acquiring")
	}
	current, hasTarget := o.SceneTarget(s.npc)
	if hasTarget {
		target, live := o.SceneObservation(current)
		// A fatal original hit is still observed damage. Record the confirmed
		// HP delta before the alive/visibility condition requests exact cleanup.
		if current == s.target && live {
			wasWaiting := s.phase == "waiting_damage"
			if e := s.observeSkillDamage(target, now); e != nil {
				return wire.Frame{}, false, event, e
			}
			if wasWaiting && s.phase == "damage_observed" {
				return wire.Frame{}, false, s.event(obs.WorldStateRevision), nil
			}
		}
		if !live {
			// Retirement ends this HP witness; it must not keep a surviving
			// credit row from acquiring attention after the exact old clear.
			s.skillAck = false
		}
		if f, sent, e, handled, err := s.retargetReactiveOriginal(o, t, a, obs, m, current, true, now); handled || err != nil {
			return f, sent, e, err
		}
		if current != s.target || !live || !sceneAliveVisible(target.State) {
			facts, factsErr := o.SceneThreatState(s.npc)
			if factsErr == nil {
				s.clearFactsFloor = facts.WorldRevision
			}
			f, e := o.RequestSceneClearTarget(t, s.npc, current, now)
			return issue(f, e, "clearing")
		}
		if r := s.originalAttack(); r != nil && r.combat && (r.backoffDue || r.backoff != nil) {
			f, sent, e, handled, err := s.stepAttackBackoff(o, t, a, obs, m, current, now)
			if handled || err != nil {
				return f, sent, e, err
			}
		}
		if s.phase == "waiting_damage" {
			return wire.Frame{}, false, event, nil
		}
		if s.phase == "acquiring" || s.phase == "clearing" {
			return wire.Frame{}, false, event, nil
		}
		p := obs.State.WorldPosition
		goal := target.State.WorldPosition
		clear := s.env.scene.SeparateSegmentForQueryLab(s.env.scene.Identity(), geometry.Vec2{X: p[0], Y: p[1]}, geometry.Vec2{X: goal[0], Y: goal[1]}, 0, geometry.StaticMotionEntityMaskLab) == geometry.StaticEnclosuresSeparatedLab
		near := sceneDistance(p, goal) <= float64(s.env.config.BasicMaxRange)-.01
		if near && clear {
			frame, out, ready, blocked, e := s.prepareAim(o, t, current, now)
			if e != nil || out || !ready {
				return frame, out, event, e
			}
			// A qualified source hit vetoes a proposal; a source miss is not
			// global clearance. World/Game still validates every Skill.Use.
			clear = !blocked
		}
		if near && clear {
			if !s.basicProposalReady(now) {
				return wire.Frame{}, false, event, nil
			}
			angle := math.Atan2(float64(goal[1]-p[1]), float64(goal[0]-p[0])) - math.Pi/2 - float64(obs.State.WorldRotationRadians[2])
			angle = math.Remainder(angle, 2*math.Pi)
			if math.Abs(angle) > math.Pi*80/180 {
				rotation, _, e := entity.OriginalMoveFacingLab(p, goal)
				if e != nil {
					return wire.Frame{}, false, event, e
				}
				f, ok, e := s.stop(o, t, obs, m, rotation, now)
				return f, ok, event, e
			}
			s.recordBasicProposal(target, now)
			f, e := o.RequestSceneBasicSkill(t, s.npc, current, s.env.config.BasicSkillID, now)
			return issue(f, e, "attacking")
		}
		if s.route == nil {
			if ready, e := s.ensureRoute(a, obs, m, goal, current); e != nil || !ready {
				return wire.Frame{}, false, s.event(obs.WorldStateRevision), e
			}
		} else {
			last, e := s.route.Point(s.route.PointCount() - 1)
			if e != nil {
				return wire.Frame{}, false, event, e
			}
			if last[0] != goal[0] || last[1] != goal[1] || s.route.Agent().WireStance != byte(m.Stance) || s.route.Agent().ModelID != m.ModelID || s.routeScale != obs.State.Scale {
				if ready, e := s.ensureRoute(a, obs, m, goal, current); e != nil || !ready {
					return wire.Frame{}, false, s.event(obs.WorldStateRevision), e
				}
			}
		}
	} else {
		if f, sent, e, handled, err := s.retargetReactiveOriginal(o, t, a, obs, m, s.target, false, now); handled || err != nil {
			return f, sent, e, err
		}
		if r := s.originalAttack(); r != nil && r.combat {
			facts, err := o.SceneThreatState(s.npc)
			if err != nil || facts.OperationallyPruned || facts.RowCount != 0 {
				return wire.Frame{}, false, event, nil
			}
		}
		if s.phase == "acquiring" || s.phase == "clearing" {
			return wire.Frame{}, false, event, nil
		}
		if s.phase != "returning" && s.phase != "stopping_home" && s.phase != "confirming_return" {
			return wire.Frame{}, false, event, nil
		}
		if sceneDistance(obs.State.WorldPosition, s.home) <= 2 {
			if s.phase == "confirming_return" {
				facts, err := o.SceneThreatState(s.npc)
				if !s.readyAfterReturn(obs, m, facts, err == nil, false) {
					return wire.Frame{}, false, event, nil
				}
				if s.completedEncounters >= wire.GoActorMaxCounter || s.encounter != s.completedEncounters+1 {
					return wire.Frame{}, false, event, fmt.Errorf("scene completed encounter counter exhausted")
				}
				s.completedEncounters++
				s.phase = "returned"
				return wire.Frame{}, false, s.event(obs.WorldStateRevision), nil
			}
			rotation := s.homeRotation
			if s.roaming != nil {
				// AI13 retains idlePos only; its source return pipe does not
				// restore a saved idleDir. Stop at the current World heading.
				rotation = obs.State.WorldRotationRadians
			}
			f, ok, e := s.stop(o, t, obs, m, entity.OriginalMovementRotationLab(rotation), now)
			if ok && e == nil {
				s.phase = "stopping_home"
			}
			return f, ok, s.event(obs.WorldStateRevision), e
		}
		if s.route == nil || s.route.Agent().WireStance != byte(m.Stance) || s.route.Agent().ModelID != m.ModelID || s.routeScale != obs.State.Scale {
			if ready, e := s.ensureRoute(a, obs, m, s.home, entity.GoActorRef{}); e != nil || !ready {
				return wire.Frame{}, false, s.event(obs.WorldStateRevision), e
			}
		}
	}
	frame, sent, _, err := s.moveAlongRoute(o, t, obs, m, now)
	return frame, sent, event, err
}

// Both existing chase/return and roaming use this exact proposal path: current
// H4 pose, qualified quantized static segment, original facing and World receipt.
// It retains no predicted pose; arrival is derived from the confirmed position.
func (s *runtimeSceneRun) moveAlongRoute(o *runtimeowner.Owner, t runtimeowner.Ticket, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration) (wire.Frame, bool, bool, error) {
	if m.Flags&wire.NPCMobilityMovementAllowed == 0 || s.route == nil {
		return wire.Frame{}, false, false, nil
	}
	travel := float32(math.Float32frombits(m.EffectiveSpeedBits) * float32(.05))
	step, e := s.route.StepFromWorldLab(obs.State.WorldPosition, s.next, travel)
	if e != nil {
		return wire.Frame{}, false, false, e
	}
	s.next = step.NextPoint // Derived from confirmed position only, never from ACK.
	if step.Arrived {
		return wire.Frame{}, false, true, nil
	}
	p, q := obs.State.WorldPosition, step.WorldPosition
	if s.env.scene.SeparateSegmentForQueryLab(s.env.scene.Identity(), geometry.Vec2{X: p[0], Y: p[1]}, geometry.Vec2{X: q[0], Y: q[1]}, s.route.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
		return wire.Frame{}, false, false, fmt.Errorf("quantized scene step not separated from configured static source")
	}
	goal, e := s.route.Point(s.next)
	if e != nil {
		return wire.Frame{}, false, false, e
	}
	rotation, velocity, e := entity.OriginalMoveFacingLab(q, goal)
	if e != nil {
		return wire.Frame{}, false, false, e
	}
	rotation, motion, ready, e := s.attackMoveFacing(o, obs, m, q, rotation, velocity)
	if e != nil || !ready {
		return wire.Frame{}, false, false, e
	}
	flags := uint8(2)
	if m.Flags&wire.NPCMobilityInBattle != 0 {
		flags |= 8
	}
	f, e := o.RequestMove(t, s.npc, wire.UnitMove{ID: s.npc.ID, Time: nativeMoveTime(), Flags: flags, ActorFlags: 4, Stance: m.Stance, Alertness: m.Alertness, X: q[0], Y: q[1], Z: q[2], Rotation: rotation, Velocity: velocity, Delta: [3]int8{0, 127, 0}}, now)
	if e == nil {
		s.issuedRevision = obs.WorldStateRevision
		s.segments = incrementSceneCount(s.segments)
		if r := s.originalAttack(); r != nil && r.combat && !s.clearConfirmed && originalCombatScene(s.env.config) {
			r.lastAttackMove, r.lastAttackMoveKnown = motion, true
		}
	}
	return f, e == nil, false, e

}
