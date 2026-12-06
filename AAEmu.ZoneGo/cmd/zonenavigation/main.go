// zonenavigation checks an explicitly bounded triangle-navigation profile.
// It never connects to World and does not advertise gameplay/physics readiness.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	net := flag.String("netmission", "", "read-only v55 input")
	netSHA := flag.String("net-sha256", "", "required SHA256")
	verts := flag.String("vertices", "", "read-only v2 input")
	vertsSHA := flag.String("vertices-sha256", "", "required SHA256")
	radius := flag.Float64("radius", 0, "explicit probe disk radius, not a guessed NPC dimension")
	flag.Parse()
	if flag.NArg() != 0 || *net == "" || *netSHA == "" || *verts == "" || *vertsSHA == "" || *radius <= 0 {
		return fmt.Errorf("pass both paths/hashes and a positive --radius")
	}
	g, e := geometry.LoadNetMission(*net, *netSHA)
	if e != nil {
		return e
	}
	v, e := geometry.LoadVertices(*verts, *vertsSHA)
	if e != nil {
		return e
	}
	if g.NodeCount() > 128 {
		return fmt.Errorf("all-pairs probe limited to 128 nodes")
	}
	m, e := geometry.NewNavMesh(g, v)
	if e != nil {
		return e
	}
	// Re-encode all accessor values, independently of the original input buffer.
	canonical, e := v.CanonicalSHA256()
	if e != nil {
		return e
	}
	netCanonical, e := g.CanonicalSHA256()
	if e != nil {
		return e
	}
	result := struct {
		Profile                                        string `json:"profile"`
		GameplayReady                                  bool   `json:"gameplay_ready"`
		Nodes, Links, Vertices, InputBytes, IndexBytes int
		VertexCanonicalSHA256                          string `json:"vertex_canonical_sha256"`
		NetCanonicalSHA256                             string `json:"net_canonical_sha256"`
		Radius                                         float64
		Queries, Reachable, Rejected                   int
		ResultSHA256                                   string `json:"result_sha256"`
		Sample                                         *geometry.Route2D
	}{Profile: "triangle-navigation-lab-v1", Nodes: g.NodeCount(), Links: g.LinkCount(), Vertices: v.Count(), InputBytes: g.Bytes() + v.Bytes(), IndexBytes: m.IndexBytes() + g.NodeCount()*8, Radius: *radius, VertexCanonicalSHA256: canonical, NetCanonicalSHA256: netCanonical}
	h := sha256.New()
	for a := 0; a < g.NodeCount(); a++ {
		for b := 0; b < g.NodeCount(); b++ {
			n, _ := g.Node(a)
			target, _ := g.Node(b)
			r, err := m.Route(geometry.Vec2{X: n.Pos.X, Y: n.Pos.Y}, geometry.Vec2{X: target.Pos.X, Y: target.Pos.Y}, geometry.RoutePolicy{Radius: float32(*radius), MaxVisited: g.NodeCount()})
			result.Queries++
			if err != nil {
				if err != geometry.ErrNoRoute {
					return err
				}
				result.Rejected++
				fmt.Fprintf(h, "%d,%d:unreachable\n", n.ID, target.ID)
				continue
			}
			result.Reachable++
			fmt.Fprintf(h, "%d,%d:", n.ID, target.ID)
			if err = json.NewEncoder(h).Encode(r); err != nil {
				return err
			}
			if result.Sample == nil && len(r.LinkRows) > 1 {
				sample := r
				result.Sample = &sample
			}
		}
	}
	result.ResultSHA256 = hex.EncodeToString(h.Sum(nil))
	return json.NewEncoder(os.Stdout).Encode(result)
}
