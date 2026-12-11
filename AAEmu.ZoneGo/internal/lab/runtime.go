package lab

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/actorpeer"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Bounded detached read evidence. A failed/stale read has no shape snapshot.
// It is not collision/AI/action authority or an observer-owned actor cache.
type RuntimeAimReadEvent struct {
	Witness   runtimeowner.ScenePairWitnessLab
	Available bool
	Snapshot  *runtimeowner.SceneAimPairSnapshotLab `json:"snapshot,omitempty"`
}

// Detached read, never a target grant or a current-World freshness lease.
type RuntimeLevelReadEvent struct {
	Sequence  uint64
	Witness   runtimeowner.ScenePairWitnessLab
	Available bool
	Snapshot  *runtimeowner.SceneLevelPairSnapshotLab `json:"snapshot,omitempty"`
}

type RuntimeEvent struct {
	LevelRead        *RuntimeLevelReadEvent           `json:"level_read,omitempty"`
	AimRead          *RuntimeAimReadEvent             `json:"aim_read,omitempty"`
	Profile          string                           `json:"profile"`
	Kind             string                           `json:"kind"`
	ZoneID           int32                            `json:"owner_zone_id"`
	NormalInstanceID uint32                           `json:"normal_instance_id"`
	ActorInstanceID  uint32                           `json:"actor_instance_id"`
	ActorEpoch       uint64                           `json:"actor_epoch"`
	Ticket           *RuntimeTicket                   `json:"ticket,omitempty"`
	Summary          *runtimeowner.Summary            `json:"summary,omitempty"`
	Actor            *actorpeer.Event                 `json:"actor,omitempty"`
	WorldNotice      *runtimeowner.WorldFactionNotice `json:"world_notice,omitempty"`
	ActionAck        *wire.ZoneActionAck              `json:"action_ack,omitempty"`
	ActionTiming     *RuntimeActionTiming             `json:"action_timing,omitempty"`
	Error            string                           `json:"error,omitempty"`
	GameplayReady    bool                             `json:"gameplay_ready"`
	Scene            *RuntimeSceneEvent               `json:"scene,omitempty"`
	Birth            *runtimeowner.BirthCommitReceipt `json:"birth,omitempty"`
	Population       *RuntimeScenePopulationEvent     `json:"population,omitempty"`
}

// Observers run synchronously and must return promptly, as in actorpeer.Run.
// A panic is a local failure; it must still close and join both peer readers.
func observeRuntime(observer func(RuntimeEvent), event RuntimeEvent) (err error) {
	defer func() {
		if recover() != nil {
			err = actorpeer.ErrObserver
		}
	}()
	observer(event)
	return nil
}

func closeRuntimeOnCancel(ctx context.Context, conn net.Conn) func() {
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { defer close(done); conn.Close() })
	return func() {
		if !stop() {
			<-done
		}
	}
}

func writeRuntimeFrame(ctx context.Context, conn net.Conn, frame wire.Frame, limit time.Duration, upper time.Time) error {
	end := time.Now().Add(limit)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(end) {
		end = deadline
	}
	if !upper.IsZero() && upper.Before(end) {
		end = upper
	}
	if err := conn.SetWriteDeadline(end); err != nil {
		return err
	}
	return wire.WriteFrame(conn, frame)
}

// The semantic loop cannot run Expire while blocked in a socket write. Every
// post-activation write, including RETIRE receipts/normal heartbeats, therefore
// obeys the SAME pending action deadline; no second timer or actor store.
func writeRuntimeOwnerFrame(ctx context.Context, conn net.Conn, frame wire.Frame, limit time.Duration, started time.Time, owner *runtimeowner.Owner) error {
	var upper time.Time
	if owner != nil {
		if deadline, pending := owner.ActionDeadline(); pending {
			upper = started.Add(deadline)
		}
	}
	return writeRuntimeFrame(ctx, conn, frame, limit, upper)
}

// prepareZoneRuntime is shared by preflight and the connected owner startup.
// It performs only the existing bounded decode/catalog/scene/source checks.
func prepareZoneRuntime(path string) (RuntimeConfig, *entity.Content, error) {
	f, err := os.Open(path)
	if err != nil {
		return RuntimeConfig{}, nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxRuntimeConfigBytes+1))
	closeErr := f.Close()
	if err != nil {
		return RuntimeConfig{}, nil, err
	}
	if closeErr != nil {
		return RuntimeConfig{}, nil, closeErr
	}
	c, err := decodeRuntimeConfig(data)
	if err != nil {
		return RuntimeConfig{}, nil, err
	}
	shared, err := catalog.Load(c.Catalog.Path, c.Catalog.SHA256)
	if err != nil {
		return RuntimeConfig{}, nil, err
	}
	content, err := entity.NewContent(shared)
	if err != nil {
		return RuntimeConfig{}, nil, err
	}
	if err = prepareRuntimeScene(&c, content); err != nil {
		return RuntimeConfig{}, nil, err
	}
	for _, z := range c.Zones {
		for _, spawn := range z.Spawns {
			if err = content.ValidateSpawn(spawn); err != nil {
				return RuntimeConfig{}, nil, err
			}
			if _, err = spawn.FrameWithContext(entity.SpawnContext{}); err != nil {
				return RuntimeConfig{}, nil, err
			}
		}
	}
	return c, content, nil
}

// RuntimePreflight describes prepared input, not simulated population/readiness.
type RuntimePreflight struct {
	Profile            string                   `json:"profile"`
	Owners             int                      `json:"owners"`
	Placements         int                      `json:"placements"`
	PreflightOnly      bool                     `json:"preflight_only"`
	NetworkConnections int                      `json:"network_connections"`
	SimulatedActors    int                      `json:"simulated_actors"`
	Sources            []RuntimePreflightSource `json:"sources"`
}

type RuntimePreflightSource struct {
	OwnerZoneID   int32   `json:"owner_zone_id"`
	SpawnerID     uint32  `json:"spawner_id"`
	TemplateID    uint32  `json:"template_id"`
	Policy        string  `json:"policy"`
	BasicSkillID  uint32  `json:"basic_skill_id"`
	BasicMaxRange float32 `json:"basic_max_range"`
}

func PreflightZoneRuntime(path string) (RuntimePreflight, error) {
	c, _, err := prepareZoneRuntime(path)
	if err != nil {
		return RuntimePreflight{}, err
	}
	result := RuntimePreflight{Profile: c.Profile, Owners: len(c.Zones), PreflightOnly: true}
	for _, z := range c.Zones {
		result.Placements += len(z.Spawns)
		for _, d := range z.Spawns {
			source := RuntimePreflightSource{OwnerZoneID: z.ZoneID, SpawnerID: d.SpawnerID, TemplateID: d.TemplateID}
			env := z.sceneEnvironment
			if bound := z.spawnEnvironments[d.SpawnerID]; bound != nil {
				env = bound
			}
			if env != nil {
				source.Policy, source.BasicSkillID, source.BasicMaxRange = env.config.Policy, env.config.BasicSkillID, env.config.BasicMaxRange
			}
			result.Sources = append(result.Sources, source)
		}
	}
	return result, nil
}

// ConnectZoneRuntimes takes ownership of control, including on failure. The
// private controller must hold this trusted JSONL pipe open, bind the actual
// World peers, then activate that exact ticket. EOF revokes the whole lab run.
// Closing control must interrupt a pending Read. The Linux CLI supplies a
// pollable duplicate of inherited stdin; a blocking raw fd0 does not suffice.
// Each assignment has ONE semantic loop and one actor store; reader goroutines
// only deliver bounded frames. No worker.Run or actorpeer.Run is started here.
func ConnectZoneRuntimes(ctx context.Context, path string, runFor time.Duration, control io.ReadCloser, observe func(RuntimeEvent)) error {
	if control == nil {
		return errors.New("Zone runtime requires its trusted control pipe")
	}
	defer control.Close()
	if ctx == nil || (runFor != 0 && runFor < time.Second) || runFor > time.Hour {
		return errors.New("Zone runtime duration must be 0 (until cancellation) or 1 second..1 hour")
	}
	c, content, err := prepareZoneRuntime(path)
	if err != nil {
		return err
	}
	var runCtx context.Context
	var cancel context.CancelFunc
	if runFor == 0 {
		runCtx, cancel = context.WithCancel(ctx)
	} else {
		runCtx, cancel = context.WithTimeout(ctx, runFor)
	}
	defer cancel()
	commands := make(map[[2]uint32]chan RuntimeControl, len(c.Zones))
	for _, z := range c.Zones {
		commands[[2]uint32{uint32(z.ZoneID), z.NormalInstanceID}] = make(chan RuntimeControl, 4)
	}
	var wg sync.WaitGroup
	var first sync.Once
	var firstErr error
	fail := func(err error) {
		ended := runCtx.Err() != nil
		if end, ok := runCtx.Deadline(); ok && !time.Now().Before(end) {
			ended = true
		}
		// A socket deadline can wake before the context timer's goroutine.
		// Crossing our own absolute limit is still bounded normal shutdown;
		// observer failures must be preserved even during that shutdown.
		if err != nil && (!ended || errors.Is(err, actorpeer.ErrObserver)) {
			first.Do(func() { firstErr = err; cancel() })
		}
	}
	controlDone := make(chan struct{})
	go func() {
		defer close(controlDone)
		scanner := bufio.NewScanner(control)
		scanner.Buffer(make([]byte, maxRuntimeControlBytes+1), maxRuntimeControlBytes+1)
		for scanner.Scan() {
			command, err := decodeRuntimeControl(scanner.Bytes())
			if err != nil {
				fail(err)
				return
			}
			inbox, exists := commands[[2]uint32{uint32(command.ZoneID), command.NormalInstanceID}]
			if !exists {
				fail(errors.New("Zone runtime control targets an unprovisioned assignment"))
				return
			}
			select {
			case inbox <- command:
			case <-runCtx.Done():
				return
			default:
				fail(errors.New("Zone runtime control mailbox exhausted"))
				return
			}
		}
		if err := scanner.Err(); err != nil {
			fail(fmt.Errorf("Zone runtime control read: %w", err))
		} else {
			fail(errors.New("Zone runtime control EOF before run completion"))
		}
	}()
	defer func() { cancel(); control.Close(); <-controlDone }()
	for _, zone := range c.Zones {
		z := zone
		wg.Add(1)
		go func() {
			defer wg.Done()
			fail(runZoneRuntime(runCtx, c, z, content, commands[[2]uint32{uint32(z.ZoneID), z.NormalInstanceID}], observe))
		}()
	}
	wg.Wait()
	// Joining the reader also orders firstErr writes before its final read.
	cancel()
	control.Close()
	<-controlDone
	return firstErr
}

type runtimeInput struct {
	side       runtimeowner.Side
	frame      wire.Frame
	err        error
	receivedAt time.Time
}

func runZoneRuntime(ctx context.Context, c RuntimeConfig, z RuntimeAssignment, content *entity.Content, commands <-chan RuntimeControl, observe func(RuntimeEvent)) (result error) {
	peerCtx, cancel := context.WithCancel(ctx)
	var readers sync.WaitGroup
	var normal, actor net.Conn
	var owner *runtimeowner.Owner
	var sceneRun *runtimeSceneOwner
	var ticket RuntimeTicket
	var epoch uint64
	var started time.Time
	observerBroken := false
	emit := func(kind string, actorEvent *actorpeer.Event, notice *runtimeowner.WorldFactionNotice, actionAck *wire.ZoneActionAck, birth *runtimeowner.BirthCommitReceipt, timing *RuntimeActionTiming, e error) error {
		if observe == nil {
			return nil
		}
		if observerBroken {
			return actorpeer.ErrObserver
		}
		event := RuntimeEvent{Profile: c.Profile, Kind: kind, ZoneID: z.ZoneID,
			NormalInstanceID: z.NormalInstanceID, ActorInstanceID: z.ActorInstanceID, ActorEpoch: epoch, Actor: actorEvent, WorldNotice: notice, ActionAck: actionAck, Birth: birth, ActionTiming: timing}
		if owner != nil {
			summary := owner.Summary()
			event.Summary = &summary
			copyTicket := ticket
			event.Ticket = &copyTicket
		}
		if e != nil {
			event.Error = e.Error()
		}
		err := observeRuntime(observe, event)
		observerBroken = err != nil
		return err
	}
	emitAimRead := func(detail RuntimeAimReadEvent, e error) error {
		if observe == nil {
			return nil
		}
		if observerBroken {
			return actorpeer.ErrObserver
		}
		event := RuntimeEvent{Profile: c.Profile, Kind: "aim_read_result", ZoneID: z.ZoneID, NormalInstanceID: z.NormalInstanceID, ActorInstanceID: z.ActorInstanceID, ActorEpoch: epoch, Ticket: &ticket, AimRead: &detail}
		if e != nil {
			event.Error = e.Error()
		}
		err := observeRuntime(observe, event)
		observerBroken = err != nil
		return err
	}
	emitLevelRead := func(detail RuntimeLevelReadEvent, e error) error {
		if observe == nil {
			return nil
		}
		if observerBroken {
			return actorpeer.ErrObserver
		}
		event := RuntimeEvent{Profile: c.Profile, Kind: "level_read_result", ZoneID: z.ZoneID, NormalInstanceID: z.NormalInstanceID, ActorInstanceID: z.ActorInstanceID, ActorEpoch: epoch, Ticket: &ticket, LevelRead: &detail}
		if e != nil {
			event.Error = e.Error()
		}
		err := observeRuntime(observe, event)
		observerBroken = err != nil
		return err
	}
	defer func() {
		cancel()
		if normal != nil {
			normal.Close()
		}
		if actor != nil {
			actor.Close()
		}
		readers.Wait()
		if sceneRun != nil {
			sceneRun.close()
		}
		if owner != nil {
			owner.Close()
		}
		if err := emit("runtime_closed", nil, nil, nil, nil, nil, result); result == nil {
			result = err
		}
	}()
	timeout := func(ms int) time.Time {
		// Only post-handshake inactivity reads may be unbounded. Context
		// cancellation still closes both sockets and joins their readers.
		if ms == 0 {
			return time.Time{}
		}
		end := time.Now().Add(time.Duration(ms) * time.Millisecond)
		if deadline, ok := ctx.Deadline(); ok && deadline.Before(end) {
			end = deadline
		}
		return end
	}
	write := func(conn net.Conn, frame wire.Frame) error {
		return writeRuntimeOwnerFrame(ctx, conn, frame, time.Duration(c.WriteTimeoutMS)*time.Millisecond, started, owner)
	}
	input := make(chan runtimeInput, 8)
	startReader := func(conn net.Conn, side runtimeowner.Side) {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				err := conn.SetReadDeadline(timeout(c.ReadTimeoutMS))
				var frame wire.Frame
				if err == nil {
					frame, err = wire.ReadFrame(conn)
				}
				receivedAt := time.Now()
				select {
				case input <- runtimeInput{side: side, frame: frame, err: err, receivedAt: receivedAt}:
				case <-peerCtx.Done():
					return
				}
				if err != nil {
					return
				}
			}
		}()
	}
	dialer := net.Dialer{Timeout: time.Duration(c.HandshakeTimeoutMS) * time.Millisecond}
	var err error
	normal, err = dialer.DialContext(peerCtx, "tcp", c.NormalEndpoint)
	if err != nil {
		return err
	}
	stopNormal := closeRuntimeOnCancel(peerCtx, normal)
	defer stopNormal()
	normalHandshakeEnd := timeout(c.HandshakeTimeoutMS)
	if err = normal.SetDeadline(normalHandshakeEnd); err != nil {
		return err
	}
	if err = writeRuntimeFrame(ctx, normal, (wire.Join{ZoneID: z.ZoneID, InstanceID: z.NormalInstanceID, Dev: true}).Encode(), time.Duration(c.WriteTimeoutMS)*time.Millisecond, normalHandshakeEnd); err != nil {
		return err
	}
	response, err := wire.ReadFrame(normal)
	if err != nil {
		return err
	}
	join, err := wire.DecodeJoinResponse(response.Body)
	if response.Opcode != wire.WZJoinResponse || err != nil || join.Reason != 0 {
		return errors.New("Zone runtime native Join rejected or malformed")
	}
	if err = normal.SetDeadline(time.Time{}); err != nil {
		return err
	}
	startReader(normal, runtimeowner.SideNormal)
	actor, err = dialer.DialContext(peerCtx, "tcp", c.ActorEndpoint)
	if err != nil {
		return err
	}
	stopActor := closeRuntimeOnCancel(peerCtx, actor)
	defer stopActor()
	actorHandshakeEnd := timeout(c.HandshakeTimeoutMS)
	if err = actor.SetDeadline(actorHandshakeEnd); err != nil {
		return err
	}
	request := wire.GoActorHello{Kind: 1, Profile: wire.GoActorProfileWorldStateV4, ZoneID: z.ZoneID, InstanceID: z.ActorInstanceID, Features: wire.GoActorWorldStateFeaturesV4}
	if c.Profile == ZoneActionsProfile {
		request.Profile = wire.GoActorProfileWorldActionsV5
		request.Features = wire.GoActorWorldActionsFeaturesV5
	}
	if c.Profile == ZoneSceneProfile {
		request.Profile = wire.GoActorProfileWorldSceneV6
		request.Features = wire.GoActorWorldSceneFeaturesV6
	}
	hello, err := wire.EncodeGoActorHello(request)
	if err != nil {
		return err
	}
	if err = writeRuntimeFrame(ctx, actor, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: hello[:]}, time.Duration(c.WriteTimeoutMS)*time.Millisecond, actorHandshakeEnd); err != nil {
		return err
	}
	frame, err := wire.ReadFrame(actor)
	if err != nil {
		return err
	}
	ack, err := wire.DecodeGoActorHello(frame.Body)
	if frame.Opcode != wire.GoActorHelloOpcode || err != nil || ack.Kind != 2 || ack.Profile != request.Profile || ack.Features != request.Features || ack.ZoneID != request.ZoneID || ack.InstanceID != request.InstanceID {
		return errors.New("Zone runtime private ACK assignment mismatch")
	}
	epoch = ack.Epoch
	if err = actor.SetDeadline(time.Time{}); err != nil {
		return err
	}
	startReader(actor, runtimeowner.SideActor)
	if err = emit("runtime_transports_ready", nil, nil, nil, nil, nil, nil); err != nil {
		return err
	}
	bindDeadline := time.NewTimer(time.Duration(c.HandshakeTimeoutMS) * time.Millisecond)
	defer bindDeadline.Stop()
	var activation RuntimeControl
	select {
	case <-ctx.Done():
		return nil
	case <-bindDeadline.C:
		return errors.New("Zone runtime controller did not bind peers before deadline")
	case activation = <-commands:
	}
	if activation.Command != "activate" || activation.RuntimeMapping != z.RuntimeMapping || activation.ActorEpoch != epoch {
		return errors.New("Zone runtime activation does not match the provisioned peers")
	}
	ticket = activation.RuntimeTicket
	owner, err = runtimeowner.New(runtimeowner.Options{Ticket: ticket.ownerTicket(), Request: request, Ack: ack, Capacity: z.Capacity, Content: content, Spawns: z.Spawns,
		WorldFacts:   aggro.WorldThreatFactsLimitsLab{MaxOwners: c.WorldFacts.MaxOwners, MaxRowsPerOwner: c.WorldFacts.MaxRowsPerOwner, MaxRelations: c.WorldFacts.MaxRelations},
		BirthTimeout: time.Duration(c.BirthTimeoutMS) * time.Millisecond, ActionTimeout: time.Duration(c.ActionTimeoutMS) * time.Millisecond,
		MaxHeldBytes: c.MaxHeldBytes, Diagnostics: observe != nil})
	if err != nil {
		return err
	}
	if err = emit("owner_activated", nil, nil, nil, nil, nil, nil); err != nil {
		return err
	}
	sceneEnvironment := z.sceneEnvironment
	if sceneEnvironment == nil && z.Scene == nil {
		sceneEnvironment = c.sceneEnvironment
	}
	if sceneEnvironment == nil && z.Scene != nil {
		return errors.New("Zone scene was not prepared")
	}
	sceneRun, err = newRuntimeSceneOwner(sceneEnvironment, z)
	if err != nil {
		return err
	}
	if err = sceneRun.installStaticPart(ticket.ownerTicket()); err != nil {
		return err
	}
	emitScene := func(detail *RuntimeSceneEvent) error {
		if detail == nil || observe == nil {
			return nil
		}
		return observeRuntime(observe, RuntimeEvent{Profile: c.Profile, Kind: "scene", ZoneID: z.ZoneID, NormalInstanceID: z.NormalInstanceID, ActorInstanceID: z.ActorInstanceID, ActorEpoch: epoch, Ticket: &ticket, Scene: detail})
	}
	emitPopulation := func(detail *RuntimeScenePopulationEvent) error {
		if detail == nil || observe == nil {
			return nil
		}
		return observeRuntime(observe, RuntimeEvent{Profile: c.Profile, Kind: "population", ZoneID: z.ZoneID, NormalInstanceID: z.NormalInstanceID, ActorInstanceID: z.ActorInstanceID, ActorEpoch: epoch, Ticket: &ticket, Population: detail})
	}
	// A decision may need bounded asynchronous World reads before proposing an
	// action. Keep this ONE producer fence until those reads are consumed under
	// the same H4; releasing it after the query would invalidate every response.
	var fenceObservation runtimeowner.NPCObservation
	var fenceAck wire.Frame
	var fenceWaiting uint16
	fenceActive := false
	advanceFence := func() error {
		current, present := owner.SceneObservation(fenceObservation.Ref)
		if !present || current != fenceObservation.Observation {
			return errors.New("scene mobility fence lost its exact current H4")
		}
		frame, out, detail, e := sceneRun.stepCaptured(owner, ticket.ownerTicket(), fenceObservation, time.Since(started))
		if e != nil {
			return e
		}
		if out {
			if e = write(actor, frame); e != nil {
				return e
			}
		}
		if e = emitScene(detail); e != nil {
			return e
		}
		if out && frame.Opcode == wire.AimPairRequestOpcodeLab {
			fenceWaiting = wire.AimPairResponseOpcodeLab
			return nil
		}
		if out && frame.Opcode == wire.LevelPairRequestOpcodeLab {
			fenceWaiting = wire.LevelPairResponseOpcodeLab
			return nil
		}
		// Action admission must precede the echo. Never await its result here:
		// that action runs AFTER this capture leaves World's owner FIFO.
		if e = write(actor, fenceAck); e != nil {
			return e
		}
		fenceActive, fenceWaiting = false, 0
		fenceObservation, fenceAck = runtimeowner.NPCObservation{}, wire.Frame{}
		return nil
	}
	started = time.Now()
	heartbeat := time.NewTicker(time.Second)
	defer heartbeat.Stop()
	interval := time.Duration(c.BirthTimeoutMS) * time.Millisecond / 2
	if c.ActionTimeoutMS > 0 && time.Duration(c.ActionTimeoutMS)*time.Millisecond/2 < interval {
		interval = time.Duration(c.ActionTimeoutMS) * time.Millisecond / 2
	}
	if interval < time.Millisecond {
		interval = time.Millisecond
	}
	if interval > 100*time.Millisecond {
		interval = 100 * time.Millisecond
	}
	if sceneRun != nil && interval > 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	expiry := time.NewTicker(interval)
	defer expiry.Stop()
	for {
		if sceneRun != nil {
			birthFrame, birthOut, population, e := sceneRun.nextPopulationBirth(owner, ticket.ownerTicket(), time.Since(started))
			if e != nil {
				return e
			}
			if birthOut {
				if e = write(normal, birthFrame); e != nil {
					return e
				}
			}
			if e = emitPopulation(population); e != nil {
				return e
			}
			// Scene decisions run at the exact mobility fence below. A free
			// decision here can race the producer's already-started next H4.
		}
		select {
		case <-ctx.Done():
			return nil
		case command := <-commands:
			if command.RuntimeTicket != ticket || command.Command == "activate" ||
				((command.Command == "request_aim_pair" || command.Command == "request_level_pair") && c.Profile != ZoneSceneProfile) ||
				(!runtimeActionProfile(c.Profile) && command.Command != "request_birth" && command.Command != "request_aim_pair" && command.Command != "request_level_pair") || (sceneRun != nil && command.Command != "request_birth" && command.Command != "request_aim_pair" && command.Command != "request_level_pair") {
				if err = emit("control_rejected", nil, nil, nil, nil, nil, runtimeowner.ErrStaleTicket); err != nil {
					return err
				}
				continue
			}
			var frame wire.Frame
			var population *RuntimeScenePopulationEvent
			destination, kind := normal, "birth_requested"
			switch command.Command {
			case "request_birth":
				frame, population, err = sceneRun.requestBirth(owner, ticket.ownerTicket(), *command.Slot, time.Since(started))
			case "request_aim_pair":
				var pair runtimeowner.ScenePairBindingLab
				pair, err = owner.BindScenePairWitnessLab(ticket.ownerTicket(), *command.PairWitness)
				if err == nil {
					frame, err = owner.RequestSceneAimPairLab(ticket.ownerTicket(), pair, time.Since(started))
				}
				destination, kind = actor, "aim_read_requested"
			case "request_level_pair":
				var pair runtimeowner.ScenePairBindingLab
				pair, err = owner.BindScenePairWitnessLab(ticket.ownerTicket(), *command.PairWitness)
				if err == nil {
					frame, err = owner.RequestSceneLevelPairLab(ticket.ownerTicket(), pair, time.Since(started))
				}
				destination, kind = actor, "level_read_requested"
			case "request_move":
				var move wire.UnitMove
				move, err = command.unitMove()
				if err == nil {
					frame, err = owner.RequestMove(ticket.ownerTicket(), *command.ActorRef, move, time.Since(started))
				}
				destination, kind = actor, "action_requested"
			case "request_remove":
				frame, err = owner.RequestRemove(ticket.ownerTicket(), *command.ActorRef, *command.RemoveDelayMS, time.Since(started))
				destination, kind = actor, "action_requested"
			default:
				err = errors.New("unsupported Zone runtime control command")
			}
			if err != nil {
				if owner.Summary().Closed {
					return err
				}
				if command.Command == "request_aim_pair" {
					if err = emitAimRead(RuntimeAimReadEvent{Witness: *command.PairWitness}, err); err != nil {
						return err
					}
					continue
				}
				if command.Command == "request_level_pair" {
					if err = emitLevelRead(RuntimeLevelReadEvent{Witness: *command.PairWitness}, err); err != nil {
						return err
					}
					continue
				}
				if err = emit("control_rejected", nil, nil, nil, nil, nil, err); err != nil {
					return err
				}
				continue
			}
			if err = write(destination, frame); err != nil {
				return err
			}
			if err = emit(kind, nil, nil, nil, nil, nil, nil); err != nil {
				return err
			}
			if err = emitPopulation(population); err != nil {
				return err
			}
		case next := <-input:
			if next.err != nil {
				return fmt.Errorf("Zone runtime side %d read: %w", next.side, next.err)
			}
			handledAt := time.Since(started)
			step, err := owner.Handle(ticket.ownerTicket(), next.side, next.frame, handledAt)
			if err != nil {
				return err
			}
			var timing *RuntimeActionTiming
			if observe != nil && step.HasActionAck && !step.ActionReplayed {
				value := makeRuntimeActionTiming(started, step.ActionRequestedAt, next.receivedAt, handledAt, time.Since(started))
				timing = &value // Never take an address into the large Step.
			}
			// Consume the exact committed H4 before any ACK write or later
			// RETIRE can remove this life. No diagnostics/observer dependency.
			if err = sceneRun.acceptBirthSourceLab(owner, ticket.ownerTicket(), step); err != nil {
				return err
			}
			population, err := sceneRun.populationStep(owner, step, handledAt)
			if err != nil {
				return err
			}
			if step.MobilityObservation.HasObservation {
				if fenceActive || !step.HasOutbound || step.Outbound.Side != runtimeowner.SideActor {
					return errors.New("overlapping or missing scene mobility fence")
				}
				fenceObservation, fenceAck, fenceActive = step.MobilityObservation, step.Outbound.Frame, true
				step.HasOutbound = false // Emitted only after this decision completes.
			}
			if step.HasOutbound {
				var destination net.Conn
				switch step.Outbound.Side {
				case runtimeowner.SideNormal:
					destination = normal
				case runtimeowner.SideActor:
					destination = actor
				default:
					return errors.New("Zone runtime engine returned an invalid outbound side")
				}
				if err = write(destination, step.Outbound.Frame); err != nil {
					return err
				}
			}
			var actorEvent *actorpeer.Event
			if step.Actor.HasEvent {
				// Observers may retain these values. Copy only the emitted field:
				// taking its address inside step moves the entire large Step to
				// the heap on every input, even inputs without an observer event.
				value := step.Actor.Event
				actorEvent = &value
			}
			var notice *runtimeowner.WorldFactionNotice
			if step.HasWorldNotice {
				value := step.WorldNotice
				notice = &value
			}
			if sceneRun != nil && step.HasRetiredRef {
				sceneRun.forget(step.RetiredRef)
			}
			var actionAck *wire.ZoneActionAck
			var sceneDetail *RuntimeSceneEvent
			if step.HasActionAck {
				value := step.ActionAck
				actionAck = &value
				if sceneRun != nil && !step.ActionReplayed {
					current, _ := owner.SceneObservation(step.ActionActorRef)
					sceneDetail = sceneRun.acknowledge(step.ActionActorRef, step.ActionAck, current, time.Since(started))
				}
			}
			var birth *runtimeowner.BirthCommitReceipt
			if step.HasBirth {
				value := step.Birth
				birth = &value
			}
			if step.HasAimPairRead {
				sceneRun.acceptAimRead(step.AimPairRead)
				read := RuntimeAimReadEvent{Witness: step.AimPairRead.Witness, Available: step.AimPairRead.Available}
				if read.Available {
					snapshot, e := owner.CurrentSceneAimPairLab(ticket.ownerTicket(), step.AimPairRead.Binding)
					if e != nil {
						return e
					}
					read.Snapshot = &snapshot
				}
				if err = emitAimRead(read, nil); err != nil {
					return err
				}
			}
			if step.HasLevelPairRead {
				sceneRun.acceptLevelRead(step.LevelPairRead)
				read := RuntimeLevelReadEvent{Sequence: step.LevelPairRead.Sequence, Witness: step.LevelPairRead.Witness, Available: step.LevelPairRead.Available}
				if read.Available {
					snapshot, e := owner.CurrentSceneLevelPairLab(ticket.ownerTicket(), step.LevelPairRead.Binding)
					if e != nil {
						return e
					}
					read.Snapshot = &snapshot
				}
				if err = emitLevelRead(read, nil); err != nil {
					return err
				}
			}
			if fenceActive && (step.MobilityObservation.HasObservation || next.frame.Opcode == fenceWaiting) {
				if err = advanceFence(); err != nil {
					return err
				}
			}
			if err = emit(step.Kind, actorEvent, notice, actionAck, birth, timing, nil); err != nil {
				return err
			}
			if err = emitScene(sceneDetail); err != nil {
				return err
			}
			if err = emitPopulation(population); err != nil {
				return err
			}

		case <-expiry.C:
			if err := owner.Expire(ticket.ownerTicket(), time.Since(started)); err != nil {
				return err
			}
		case <-heartbeat.C:
			if err := write(normal, wire.Frame{Opcode: wire.ZWHeartbeat}); err != nil {
				return err
			}
		}
	}
}
