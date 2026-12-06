package geometry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

var benchmarkRouteSink Route2D
var benchmarkBatchSink []Route2D

func retailBenchmarkMesh(b *testing.B) *NavMesh {
	b.Helper()
	directory := os.Getenv("ZONEGO_RETAIL_NAV_DIR")
	if directory == "" {
		b.Skip("explicit sparse retail navigation input required")
	}
	g, err := LoadNetMission(filepath.Join(directory, "netmission0.bai"), "a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca")
	if err != nil {
		b.Fatal(err)
	}
	v, err := LoadVertices(filepath.Join(directory, "vertsmission0.bai"), "85fed777559c5481bfb02ac6119dfe3f4cd5f23246325d807305862a73f8e2a6")
	if err != nil {
		b.Fatal(err)
	}
	m, profile, err := NewTriangleProfile(g, v)
	if err != nil || profile.TriangleNodes != 1442 {
		b.Fatalf("retail profile %+v %v", profile, err)
	}
	return m
}

type benchmarkCase struct {
	name          string
	start, end    Vec2
	policy        RoutePolicy
	expectedError error
}

func retailBenchmarkCases() []benchmarkCase {
	return []benchmarkCase{
		{"npc8172", Vec2{float32(15723.93) - 15616, float32(15080.73) - 14848}, Vec2{float32(15727.93) - 15616, float32(15080.73) - 14848}, RoutePolicy{.5775, 1442}, nil},
		{"npc11974", Vec2{float32(15723.879) - 15616, float32(15069.26) - 14848}, Vec2{float32(15727.88) - 15616, float32(15069.26) - 14848}, RoutePolicy{.55, 1442}, nil},
		{"search_limit", Vec2{float32(15723.93) - 15616, float32(15080.73) - 14848}, Vec2{float32(15727.93) - 15616, float32(15080.73) - 14848}, RoutePolicy{.5775, 1}, ErrSearchLimit},
	}
}
func benchmarkNavigation(b *testing.B, reusable bool, route func(Vec2, Vec2, RoutePolicy) (Route2D, error), c benchmarkCase) {
	b.Helper()
	out, err := route(c.start, c.end, c.policy)
	if err != c.expectedError {
		b.Fatalf("unexpected route result: %v", err)
	}
	encoded, e := json.Marshal(struct {
		Route Route2D
		Error string
	}{out, func() string {
		if err != nil {
			return err.Error()
		}
		return ""
	}()})
	if e != nil {
		b.Fatal(e)
	}
	signature := sha256.Sum256(encoded)
	b.Logf("nav_signature case=%s reusable=%t sha256=%s", c.name, reusable, hex.EncodeToString(signature[:]))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := route(c.start, c.end, c.policy)
		if err != c.expectedError {
			b.Fatal(err)
		}
		benchmarkRouteSink = result
	}
}
func BenchmarkRetailRoute(b *testing.B) {
	mesh := retailBenchmarkMesh(b)
	for _, c := range retailBenchmarkCases() {
		b.Run(c.name, func(b *testing.B) { benchmarkNavigation(b, false, mesh.Route, c) })
	}
}

// This is 500 planning jobs using two fixed retail inputs, not 500 simulated
// NPCs or a native-equivalent Zone. Scratch construction and retention of all
// result slices are included so amortization cannot hide the workspace cost.
func benchmarkRetailBatch(b *testing.B, mesh *NavMesh, reusable bool, factory func() func(Vec2, Vec2, RoutePolicy) (Route2D, error)) {
	cases := retailBenchmarkCases()[:2]
	batch := func() []Route2D {
		route := mesh.Route
		if factory != nil {
			route = factory()
		}
		out := make([]Route2D, 500)
		for i := range out {
			c := cases[i%len(cases)]
			var err error
			out[i], err = route(c.start, c.end, c.policy)
			if err != nil {
				b.Fatal(err)
			}
		}
		return out
	}
	probe := batch()
	encoded, err := json.Marshal(probe)
	if err != nil {
		b.Fatal(err)
	}
	signature := sha256.Sum256(encoded)
	b.Logf("nav_signature case=planning_batch_500 reusable=%t sha256=%s", reusable, hex.EncodeToString(signature[:]))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkBatchSink = batch()
	}
}
func BenchmarkRetailPlanningBatch500(b *testing.B) {
	mesh := retailBenchmarkMesh(b)
	b.Run("default", func(b *testing.B) { benchmarkRetailBatch(b, mesh, false, nil) })
}
