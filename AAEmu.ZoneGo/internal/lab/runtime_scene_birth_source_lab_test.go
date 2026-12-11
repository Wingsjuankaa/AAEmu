package lab

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Original placement/catalog/stream plus the EXISTING synthetic WZ2/H4
// transport fixture. The callback deliberately models only an adjustment;
// this is not a physical-clearance or World gameplay acceptance.
func TestSceneSampledOriginalSelfAreaBirthPreservesProvenanceAndLifeLab(t *testing.T) {
	inputPath, catalogPath, placementPath := os.Getenv("ZONEGO_SPAWN_COHORT_INPUT"), os.Getenv("ZONEGO_GUARD_CATALOG"), os.Getenv("ZONEGO_SPAWN_PLACEMENTS")
	if inputPath == "" || catalogPath == "" || placementPath == "" {
		t.Skip("explicit original179 cohort, placements and catalog required")
	}
	data, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Cohort []entity.Spawn `json:"source_cohort"`
		Origin [2]float32     `json:"zone_origin"`
	}
	if err = json.Unmarshal(data, &input); err != nil || len(input.Cohort) != 5 || input.Cohort[0].SpawnerID != 4904 {
		t.Fatal("original input", err)
	}
	cat, err := catalog.Load(catalogPath, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	asset := entity.NavigationAsset{Path: placementPath, SHA256: entity.Original179SelfRoamingPlacementsSHA256Lab}
	samplers, err := content.PrepareSelfRoamingSamplersLab(asset, input.Cohort, input.Origin, 179)
	if err != nil {
		t.Fatal(err)
	}
	areas, err := content.PrepareSelfRoamingAreaCohortLab(asset, input.Cohort, input.Origin)
	if err != nil {
		t.Fatal(err)
	}
	sampler := samplers[4904]
	var raw entity.Spawn
	calls := 0
	admit := func(v entity.Spawn, _ int64) ([3]float32, bool, error) {
		calls++
		raw = v
		return [3]float32{v.X, v.Y, v.Z + .5}, calls != 1, nil
	}
	hello := wire.GoActorHello{Kind: 1, ZoneID: 179, InstanceID: 7, Profile: wire.GoActorProfileWorldStateV4, Features: wire.GoActorWorldStateFeaturesV4}
	ack := hello
	ack.Kind, ack.Epoch = 2, 77
	ticket := runtimeowner.Ticket{ZoneID: 179, ActorInstanceID: 7, Generation: 1, ControlSerial: 9, ActorEpoch: 77}
	options := runtimeowner.Options{Ticket: ticket, Request: hello, Ack: ack, Content: content, Capacity: 6, Spawns: input.Cohort,
		WorldFacts: aggro.WorldThreatFactsLimitsLab{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}, BirthTimeout: time.Second, MaxHeldBytes: wire.MaxBodyBytes,
		BirthSamplingLab: []runtimeowner.BirthSamplingSlotLab{{Slot: 0, Key: 0, Sampler: sampler, Admit: admit}}}
	// Independent RNGs for a single placement must not evade its source cap.
	other, err := content.PrepareSelfRoamingSamplersLab(asset, input.Cohort, input.Origin, 180)
	if err != nil {
		t.Fatal(err)
	}
	bad := options
	bad.BirthSamplingLab = append(append([]runtimeowner.BirthSamplingSlotLab(nil), options.BirthSamplingLab...), runtimeowner.BirthSamplingSlotLab{Slot: 1, Key: 1, Sampler: other[4904], Admit: admit})
	if o, e := runtimeowner.New(bad); e == nil {
		o.Close()
		t.Fatal("independent samplers share one placement owner")
	}
	o, err := runtimeowner.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(o.Close)
	scene := &runtimeSceneOwner{spawns: append([]entity.Spawn(nil), input.Cohort...), environment: &runtimeSceneEnvironment{roamingAreas: areas}}
	for _, frame := range []wire.Frame{{Opcode: 0x13, Body: make([]byte, 5)}, {Opcode: 0x14, Body: make([]byte, 5)}, {Opcode: 5, Body: []byte{1, 0}}, {Opcode: 0x85, Body: make([]byte, 4)}} {
		if _, err = o.Handle(ticket, runtimeowner.SideNormal, frame, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err = scene.requestBirth(o, ticket, 0, 0); err != entity.ErrSpawnCandidateRejectedLab || sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 || scene.spawns[0] != input.Cohort[0] {
		t.Fatal("rejected sample reached scene or retained occupancy", err)
	}
	f := &populationFixture{owner: o, scene: scene, ticket: ticket, content: content}
	var previous runtimeowner.Step
	for life := 1; life <= 2; life++ {
		now := time.Duration(life) * 10 * time.Millisecond
		request, _, e := scene.requestBirth(o, ticket, 0, now)
		if e != nil {
			t.Fatal(e)
		}
		selected := raw
		selected.Z += .5
		body := runtimeNPCBody(t)
		binary.LittleEndian.PutUint32(body, selected.SpawnerID)
		body[4], body[5] = selected.Member, selected.Part
		binary.LittleEndian.PutUint16(body[6:], selected.Table)
		decoder := wire.NewDecoder(body)
		decoder.Take(32)
		decoder.U24()
		decoder.Text()
		decoder.Take(4)
		decoder.U24()
		binary.LittleEndian.PutUint32(body[decoder.Pos():], selected.TemplateID)
		f.body = body
		a := f.commit(t, uint64(life), now)
		step := runtimeowner.Step{HasBirth: true, BirthRef: a.Ref, Birth: runtimeowner.BirthCommitReceipt{Slot: 0, Descriptor: selected, RequestSHA256: sha256.Sum256(request.Body)}}
		if scene.spawns[0] != selected || sampler.Occupancy() != 1 || scene.population != nil {
			t.Fatal("scene did not consume genuine sampled descriptor")
		}
		resolved, area, sampled, e := o.ResolveSelfAreaBirthLab(ticket, a.Ref, step.Birth)
		if e != nil || !sampled || area != areas[4904] || resolved != raw {
			t.Fatal("raw lease replaced by adjusted descriptor", e)
		}
		for _, mutate := range []func(*runtimeowner.Step){
			func(s *runtimeowner.Step) { s.BirthRef.Generation++ },
			func(s *runtimeowner.Step) { s.Birth.Descriptor.Z++ },
			func(s *runtimeowner.Step) { s.Birth.RequestSHA256[0]++ },
			func(s *runtimeowner.Step) { s.Birth.Slot++ },
		} {
			bad := step
			mutate(&bad)
			if e := scene.acceptBirthSourceLab(o, ticket, bad); e == nil || scene.spawns[0] != selected {
				t.Fatal("forged receipt changed scene")
			}
		}
		if life == 2 && (previous.BirthRef == a.Ref || scene.acceptBirthSourceLab(o, ticket, previous) == nil) {
			t.Fatal("old life source accepted after replacement")
		}
		// A separately loaded boundary with the same name is not this source.
		saved := scene.environment
		scene.environment = &runtimeSceneEnvironment{}
		if e := scene.acceptBirthSourceLab(o, ticket, step); e == nil {
			t.Fatal("unbound area granted source authority")
		}
		scene.environment = saved
		f.retire(t, a, now+time.Millisecond)
		if e := scene.acceptBirthSourceLab(o, ticket, step); e == nil || sampler.Occupancy() != 0 {
			t.Fatal("retired lease accepted or not released")
		}
		previous = step
	}
	o.Close()
	if sampler.Occupancy() != 0 || o.Summary().Actors.NPCs != 0 || o.Summary().PendingBirths != 0 || o.Summary().SamplingCleanupError {
		t.Fatal("sampled scene did not close cleanly", o.Summary())
	}
	t.Log("original4904 stream: rejection, two adjusted H4 lives, forged/stale receipts rejected, exact RETIRE/Close clean; physics callback is synthetic")
}
