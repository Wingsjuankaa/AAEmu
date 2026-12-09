package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
)

func staticPartTestTicketLab() runtimeowner.Ticket {
	return runtimeowner.Ticket{ZoneID: 61, NormalInstanceID: 5, ActorInstanceID: 7, Generation: 1, ControlSerial: 2, ActorEpoch: 1<<40 | 3, RuntimeWorldID: 7, TransformInstanceID: 8, SpatialZoneID: 61, WorldSpawnRouteInstanceID: 9, NormalSessionID: 10}
}

func TestRuntimeStaticPartScopeIncludesEveryTicketFieldLab(t *testing.T) {
	scene := [32]byte{1}
	ticket := staticPartTestTicketLab()
	base, err := staticPartScopeForTicket(scene, ticket)
	if err != nil || base == ([32]byte{}) {
		t.Fatal(base, err)
	}
	for _, change := range []func(*runtimeowner.Ticket){
		func(t *runtimeowner.Ticket) { t.ZoneID++ }, func(t *runtimeowner.Ticket) { t.NormalInstanceID++ }, func(t *runtimeowner.Ticket) { t.ActorInstanceID++ },
		func(t *runtimeowner.Ticket) { t.Generation++ }, func(t *runtimeowner.Ticket) { t.ControlSerial++ }, func(t *runtimeowner.Ticket) { t.ActorEpoch += 1 << 32 },
		func(t *runtimeowner.Ticket) { t.RuntimeWorldID++ }, func(t *runtimeowner.Ticket) { t.TransformInstanceID++ }, func(t *runtimeowner.Ticket) { t.SpatialZoneID++ },
		func(t *runtimeowner.Ticket) { t.WorldSpawnRouteInstanceID++ }, func(t *runtimeowner.Ticket) { t.NormalSessionID++ },
	} {
		other := ticket
		change(&other)
		got, err := staticPartScopeForTicket(scene, other)
		if err != nil || got == base {
			t.Fatal("ticket alias", other, got, err)
		}
	}
	if other, err := staticPartScopeForTicket([32]byte{2}, ticket); err != nil || other == base {
		t.Fatal(other, err)
	}
	if _, err := staticPartScopeForTicket([32]byte{}, ticket); err == nil {
		t.Fatal("empty scene accepted")
	}
	if _, err := staticPartScopeForTicket(scene, runtimeowner.Ticket{}); err == nil {
		t.Fatal("unqualified owner accepted")
	}
}

func staticPartTestSourceSetLab(t *testing.T) *geometry.CompiledStaticSceneLab {
	t.Helper()
	//Small synthetic SOURCE-SET identity fixture, not a native geometry oracle.
	//Actual geometry/placement/material below are read from original files.
	text := fmt.Sprintf(`{"schema":"aa10-cell015014-route-static-enclosure-admission-v1","source_records":1,"model_errors":{},"conditional_terrain_records":0,"unknown_records":0,"radius_RNE32_bits":%d,"additional_XY_margin_m":0.01,"records":[{"record_row":137,"kind":1,"key":"scope-only-fixture","status":"Bounded_CompiledArchive_RNE_Profile","all_helpers_and_slots_retained":true,"parts":[{"physical_id":33,"node_id":35,"mesh_id":34,"slot":0,"enclosure":[0,0,0,1,1,1],"interval_bits":[[0,%d],[0,%d],[0,%d]]}]}]}`, math.Float32bits(1), math.Float32bits(1), math.Float32bits(1), math.Float32bits(1))
	path := filepath.Join(t.TempDir(), "scope.json")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	sha := sha256.Sum256([]byte(text))
	scene, err := geometry.LoadCompiledStaticSceneLab(path, geometry.StaticSceneSpecLab{SHA256: hex.EncodeToString(sha[:]), Records: 1, Parts: 1, WorldMin: geometry.Vec2{X: -2, Y: -2}, WorldMax: geometry.Vec2{X: 2, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	return scene
}

func TestRuntimeStaticPartOriginalSourceCurrentLeaseAndCloseLab(t *testing.T) {
	if os.Getenv("ZONEGO_STATIC_PART_CELL") == "" || os.Getenv("ZONEGO_OBSTACLE_CGF") == "" {
		t.Skip("optional original source fixture not supplied")
	}
	source, err := geometry.LoadFreshStaticMeshPart137Lab(geometry.FreshStaticMeshPartFilesLab{Cell: os.Getenv("ZONEGO_STATIC_PART_CELL"), CGF: os.Getenv("ZONEGO_OBSTACLE_CGF"), Material: "../geometry/testdata/aa10-obstacle-material-source.mtl", Surfaces: "../geometry/testdata/aa10-obstacle-surface-source.xml"})
	if err != nil {
		t.Fatal(err)
	}
	env := &runtimeSceneEnvironment{scene: staticPartTestSourceSetLab(t), staticRaySource: source}
	owner := &runtimeSceneOwner{environment: env}
	ticket := staticPartTestTicketLab()
	if err := owner.installStaticPart(ticket); err != nil {
		t.Fatal(err)
	}
	if err := owner.installStaticPart(ticket); err == nil {
		t.Fatal("live lease overwritten")
	}
	info, _ := source.Info()
	center := info.Frame.Position
	q := geometry.FreshStaticMeshPartQueryLab{Ray: geometry.PhysicalRayIEEE{Origin: geometry.Vec3{X: float32(center.X + 40), Y: center.Y, Z: center.Z}, Delta: geometry.Vec3{X: -80}}, RayFlags: 0x2048f, RetainedDistance32: 80, TriangleBudget: 1724}
	if _, found, err := owner.staticPart.candidate(ticket, q); err != nil || !found {
		t.Fatal("current installed candidate", found, err)
	}
	stale := ticket
	stale.Generation++
	if _, found, err := owner.staticPart.candidate(stale, q); err == nil || found {
		t.Fatal("stale ticket admitted", found, err)
	}
	retired := owner.staticPart
	owner.close()
	if retired.lease != nil || retired.scope != ([32]byte{}) || owner.staticPart != nil {
		t.Fatal("owner close retains part lease")
	}
	if _, found, err := retired.candidate(ticket, q); err == nil || found {
		t.Fatal("retired owner still queries", found, err)
	}
	restarted := &runtimeSceneOwner{environment: env}
	if err := restarted.installStaticPart(stale); err != nil {
		t.Fatal(err)
	}
	defer restarted.close()
	if _, found, err := restarted.staticPart.candidate(ticket, q); err == nil || found {
		t.Fatal("old ticket crossed restart", found, err)
	}
	if _, found, err := restarted.staticPart.candidate(stale, q); err != nil || !found {
		t.Fatal("shared source lost on restart", found, err)
	}
}

func TestRuntimeStaticPartAbsentOrInvalidInstallationDoesNotPublishLab(t *testing.T) {
	var absent *runtimeSceneOwner
	if err := absent.installStaticPart(staticPartTestTicketLab()); err != nil {
		t.Fatal(err)
	}
	s := &runtimeSceneOwner{environment: &runtimeSceneEnvironment{staticRaySource: &geometry.FreshStaticMeshPartSourceLab{}}}
	if err := s.installStaticPart(staticPartTestTicketLab()); err == nil || s.staticPart != nil {
		t.Fatal("partial invalid lease published", s.staticPart, err)
	}
	p := &runtimeSceneStaticPart{}
	if _, found, err := p.candidate(staticPartTestTicketLab(), geometry.FreshStaticMeshPartQueryLab{}); err == nil || found {
		t.Fatal(found, err)
	}
	p.close()
	p.close()
}
