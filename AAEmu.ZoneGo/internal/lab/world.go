package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/control"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worker"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worlddef"
)

type WorldConfig struct {
	Profile  string `json:"profile"`
	Endpoint string `json:"world_endpoint"`
	Catalog  *struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"catalog,omitempty"`
	RetireAfterSeconds int                       `json:"retire_after_seconds,omitempty"`
	Motion             *entity.LabMotion         `json:"lab_motion,omitempty"`
	Rearm              *entity.LabRearm          `json:"lab_rearm,omitempty"`
	UnitRetirement     *entity.LabUnitRetirement `json:"lab_unit_retirement,omitempty"`
	SpawnContext       *entity.SpawnContext      `json:"spawn_context,omitempty"`
	SourceControl      *struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"source_control,omitempty"`
	Zones []struct {
		ZoneID          int32          `json:"zone_id"`
		InstanceID      uint32         `json:"instance_id"`
		Spawns          []entity.Spawn `json:"ambient_spawns,omitempty"`
		WorldDefinition *struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"world_definition,omitempty"`
		Scene *struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
			Seed   uint64 `json:"seed"`
		} `json:"placement_scene,omitempty"`
	} `json:"zones"`
}

// ConnectWorld is deliberately restricted to the isolated Compose service name.
// It parses real World bootstrap but never sends ZoneLoaded or player state.
func ConnectWorld(ctx context.Context, path string, runFor time.Duration, observe func(worker.Event)) error {
	if runFor < time.Second || runFor > time.Hour {
		return errors.New("lab duration must be 1 second..1 hour")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 65536 {
		return errors.New("lab config exceeds 64 KiB")
	}
	decoder := json.NewDecoder(io.LimitReader(f, 65537))
	decoder.DisallowUnknownFields()
	var config WorldConfig
	if err := decoder.Decode(&config); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("surplus config JSON")
	}
	pathProfile := config.Profile == "world-npc-path-lab-v1"
	rearmProfile := config.Profile == "world-npc-rearm-lab-v1"
	persistentActors := config.Profile == "world-persistent-lifecycle-lab-v1"
	controlledProfile := config.Profile == "world-controlled-source-lifecycle-lab-v1" || config.Profile == "world-spawner-signal-lab-v1" || persistentActors
	if controlledProfile != (config.SourceControl != nil) {
		return errors.New("source bindings require their exact controlled profile")
	}
	scheduledProfile := config.Profile == "world-scheduled-lifecycle-lab-v1" || controlledProfile
	dynamicProfile := config.Profile == "world-source-lifecycle-lab-v1" || scheduledProfile
	birthProfile := config.Profile == "world-npc-birth-lab-v1" || rearmProfile
	populationProfile := config.Profile == "world-npc-population-lab-v1" || birthProfile || dynamicProfile
	motionProfile := config.Profile == "world-npc-motion-lab-v1" || pathProfile
	npcProfile := config.Profile == "world-npc-lab-v1" || motionProfile || populationProfile
	contextProfile := config.Profile == "world-npc-context-lab-v1"
	persistentProfile := config.Profile == "world-persistent-bootstrap-lab-v1" || persistentActors
	npcProfile = npcProfile || contextProfile
	if contextProfile != (config.SpawnContext != nil) {
		return errors.New("spawn context requires its exact lab profile")
	}
	if (!npcProfile && !persistentProfile && config.Profile != "world-bootstrap-lab-v1" && config.Profile != "world-clock-lab-v1") || config.Endpoint != "world:1240" || len(config.Zones) < 1 || len(config.Zones) > 32 {
		return errors.New("only isolated World lab profiles with world:1240 are supported")
	}
	var content *entity.Content
	var bindings *control.Bindings
	if !dynamicProfile && config.UnitRetirement != nil {
		return errors.New("unit retirement requires source lifecycle profile")
	}
	if rearmProfile != (config.Rearm != nil) {
		return errors.New("explicit rearm replay profile and parameters must agree")
	}
	if motionProfile != (config.Motion != nil) {
		return errors.New("explicit motion profile and parameters must agree")
	}
	if motionProfile && pathProfile != (config.Motion.Navigation != nil) {
		return errors.New("navigation requires its explicit path profile")
	}
	if npcProfile {
		if config.Catalog == nil || config.Catalog.Path != "/data/catalog.zgpack" || config.RetireAfterSeconds < 1 || config.RetireAfterSeconds > 3600 || runFor < time.Duration(config.RetireAfterSeconds+2)*time.Second {
			return errors.New("NPC proof requires shared catalog and bounded retire phase before deadline")
		}
		shared, err := catalog.Load(config.Catalog.Path, config.Catalog.SHA256)
		if err != nil {
			return err
		}
		content, err = entity.NewContent(shared)
		if err != nil {
			return err
		}
		if controlledProfile {
			if config.SourceControl.Path != "/data/control.zgpack" {
				return errors.New("controlled lab requires the exact source-control pack path")
			}
			pack, err := catalog.Load(config.SourceControl.Path, config.SourceControl.SHA256)
			if err != nil {
				return err
			}
			bindings, err = control.New(pack, shared)
			if err != nil {
				return err
			}
		}
		if config.Motion != nil {
			if err := config.Motion.Validate(time.Duration(config.RetireAfterSeconds) * time.Second); err != nil {
				return err
			}
			if err := config.Motion.PrepareNavigation(content); err != nil {
				return err
			}
		}
	} else if config.Catalog != nil || config.RetireAfterSeconds != 0 {
		return errors.New("bootstrap-only profile cannot load NPC content")
	}
	options := make([]worker.Options, len(config.Zones))
	var counters sync.Mutex
	complete := map[[2]uint32]bool{}
	beats := map[[2]uint32]int{}
	retired := map[[2]uint32]entity.Summary{}
	clockReady := map[[2]uint32]bool{}
	observer := func(event worker.Event) {
		key := [2]uint32{uint32(event.ZoneID), event.InstanceID}
		counters.Lock()
		if event.Kind == "world_bootstrap_complete" && event.Bootstrap.Complete {
			complete[key] = true
		}
		if event.Kind == "heartbeat_sent" && complete[key] {
			beats[key]++
			if event.Clock != nil && event.Clock.HourSeeded && event.Clock.SettingsSeeded && event.Clock.WorldSeeded {
				clockReady[key] = true
			}
		}
		if event.Kind == "npc_lab_retired" {
			retired[key] = event.Entities
		}
		counters.Unlock()
		if observe != nil {
			observe(event)
		}
	}
	scenes := map[string]*placement.Scene{}
	worldDefinitions := map[string]*worlddef.Definition{}
	for i, zone := range config.Zones {
		if persistentProfile != (zone.WorldDefinition != nil) {
			return errors.New("source world definition requires the exact persistent-bootstrap profile")
		}
		var sourceWorld *worlddef.Definition
		if zone.WorldDefinition != nil {
			key := zone.WorldDefinition.Path + "\x00" + zone.WorldDefinition.SHA256
			sourceWorld = worldDefinitions[key]
			if sourceWorld == nil {
				var err error
				sourceWorld, err = worlddef.Load(zone.WorldDefinition.Path, zone.WorldDefinition.SHA256)
				if err != nil {
					return err
				}
				worldDefinitions[key] = sourceWorld
			}
		}
		var population *entity.PopulationSummary
		var dynamic *entity.PopulationRuntime
		if populationProfile {
			if zone.Scene == nil || len(zone.Spawns) != 0 {
				return errors.New("population profile requires a source scene instead of hand-picked spawns")
			}
			key := zone.Scene.Path + "\x00" + zone.Scene.SHA256
			scene := scenes[key]
			if scene == nil {
				var err error
				scene, err = placement.Load(zone.Scene.Path, zone.Scene.SHA256)
				if err != nil {
					return err
				}
				scenes[key] = scene
			}
			var plan entity.PopulationPlan
			if dynamicProfile {
				var err error
				if controlledProfile {
					dynamic, err = entity.NewControlledPopulationRuntime(content, scene, bindings, zone.Scene.Seed)
				} else if scheduledProfile {
					dynamic, err = entity.NewScheduledPopulationRuntime(content, scene, zone.Scene.Seed)
				} else {
					dynamic, err = entity.NewPopulationRuntime(content, scene, zone.Scene.Seed)
				}
				if err != nil {
					return err
				}
			} else if birthProfile {
				var err error
				plan, err = content.PlanInitialPopulation(scene, zone.Scene.Seed)
				if err != nil {
					return err
				}
			} else {
				plan = content.PlanOrdinaryPopulation(scene, zone.Scene.Seed)
			}
			zone.Spawns = plan.Spawns
			if !dynamicProfile {
				population = &plan.Summary
			}
		} else if zone.Scene != nil {
			return errors.New("placement scenes require the explicit population profile")
		}
		if npcProfile && !dynamicProfile && len(zone.Spawns) == 0 || !npcProfile && len(zone.Spawns) != 0 {
			return errors.New("ambient spawns must match the explicit NPC profile")
		}
		if len(zone.Spawns) > entity.MaxLabActors {
			return fmt.Errorf("lab population exceeds the bounded registry capacity of %d actors", entity.MaxLabActors)
		}
		options[i] = worker.Options{
			// These fields are unused by the current C# receiver. Zero is an
			// explicit Go lab identity, not an inferred retail-native default.
			Join:        wire.Join{ZoneID: zone.ZoneID, InstanceID: zone.InstanceID},
			JoinTimeout: 10 * time.Second, WriteTimeout: 3 * time.Second, HeartbeatInterval: time.Second,
			WorldBootstrap: true, Observe: observer,
			WorldDefinition: sourceWorld,
			Profile:         config.Profile, EntityContent: content, AmbientSpawns: zone.Spawns, LabRetireAfter: time.Duration(config.RetireAfterSeconds) * time.Second,
			LabMotion:         config.Motion,
			Population:        population,
			LabRearm:          config.Rearm,
			DynamicPopulation: dynamic, LabUnitRetirement: config.UnitRetirement,
			LabSpawnContext: config.SpawnContext,
		}
	}
	deadline, cancel := context.WithTimeout(ctx, runFor)
	defer cancel()
	err = worker.RunMany(deadline, options, func(ctx context.Context, _ wire.Join) (net.Conn, error) {
		return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", config.Endpoint)
	})
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		counters.Lock()
		defer counters.Unlock()
		if len(complete) != len(options) {
			return errors.New("World bootstrap incomplete at test deadline")
		}
		for key := range complete {
			if (config.Profile == "world-clock-lab-v1" || scheduledProfile && !persistentActors) && !clockReady[key] {
				return errors.New("World game clock was not fully seeded and sampled")
			}
			if beats[key] < 1 {
				return errors.New("no post-bootstrap heartbeat observed")
			}
			if npcProfile {
				s, exists := retired[key]
				if !exists || s.Created+s.Rejected != s.Requested || (!populationProfile && s.Rejected != 0) || s.Removed != s.Created || s.Live != 0 || s.Pending != 0 {
					return errors.New("NPC lifecycle proof incomplete at deadline")
				}
				if motionProfile && (!s.MotionComplete || (!pathProfile && s.MovementSamples != s.Requested*config.Motion.Steps) || s.MovementSamples < s.Requested || s.StopSamples != s.Requested) {
					return errors.New("scripted motion proof incomplete at deadline")
				}
			}
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("isolated World session: %w", err)
	}
	return nil
}
