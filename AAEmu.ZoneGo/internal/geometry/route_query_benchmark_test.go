package geometry

import "testing"

func BenchmarkRetailReusedQuery(b *testing.B) {
	mesh := retailBenchmarkMesh(b)
	for _, c := range retailBenchmarkCases() {
		b.Run(c.name, func(b *testing.B) { query := mesh.NewQuery(); benchmarkNavigation(b, true, query.Route, c) })
	}
}

func BenchmarkRetailReusedBatch500(b *testing.B) {
	mesh := retailBenchmarkMesh(b)
	b.Run("query", func(b *testing.B) {
		benchmarkRetailBatch(b, mesh, true, func() func(Vec2, Vec2, RoutePolicy) (Route2D, error) { q := mesh.NewQuery(); return q.Route })
	})
}
