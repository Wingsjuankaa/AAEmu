package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func main() {
	path := flag.String("netmission", "", "read-only NetMission v55 file")
	sha := flag.String("sha256", "", "required expected input hash")
	rowsFlag := flag.String("sample-node-rows", "", "up to16 explicit source rows for a topology rejection diagnosis")
	vertexPath := flag.String("vertices", "", "optional read-only source vertices")
	vertexSHA := flag.String("vertices-sha256", "", "required hash when vertices are supplied")
	flag.Parse()
	if *path == "" || *sha == "" || flag.NArg() != 0 || (*vertexPath == "") != (*vertexSHA == "") {
		fmt.Fprintln(os.Stderr, "Pass --netmission PATH --sha256 HASH")
		os.Exit(2)
	}
	g, err := geometry.LoadNetMission(*path, *sha)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	canonical, err := g.CanonicalSHA256()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	nodes := map[int]geometry.Node{}
	links := map[int]geometry.Link{}
	rows := []int{0, g.NodeCount() / 2, g.NodeCount() - 1}
	if *rowsFlag != "" {
		parts := strings.Split(*rowsFlag, ",")
		if len(parts) > 16 {
			fmt.Fprintln(os.Stderr, "bounded source node samples required")
			os.Exit(2)
		}
		rows = nil
		for _, part := range parts {
			row, e := strconv.Atoi(part)
			if e != nil || row < 0 || row >= g.NodeCount() {
				fmt.Fprintln(os.Stderr, "invalid source node row")
				os.Exit(2)
			}
			rows = append(rows, row)
		}
	}
	for _, row := range rows {
		if row >= 0 && row < g.NodeCount() {
			nodes[row], _ = g.Node(row)
		}
	}
	var vertexSamples map[int32]geometry.Vertex
	var profile *geometry.TriangleProfile
	if *vertexPath != "" {
		v, e := geometry.LoadVertices(*vertexPath, *vertexSHA)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		vertexSamples = map[int32]geometry.Vertex{}
		for _, n := range nodes {
			for _, ref := range n.Obstacles {
				if ref >= 0 && int(ref) < v.Count() {
					vertexSamples[ref], _ = v.Vertex(int(ref))
				}
			}
		}
		_, coverage, _ := geometry.NewTriangleProfile(g, v)
		profile = &coverage
	}
	for _, row := range []int{0, g.LinkCount() / 2, g.LinkCount() - 1} {
		if row >= 0 && row < g.LinkCount() {
			links[row], _ = g.Link(row)
		}
	}
	report := struct {
		Profile         string                    `json:"profile"`
		Bytes           int                       `json:"bytes"`
		Nodes           int                       `json:"nodes"`
		Links           int                       `json:"links"`
		Bounds          geometry.Bounds           `json:"bounds"`
		NodeSamples     map[int]geometry.Node     `json:"node_samples"`
		LinkSamples     map[int]geometry.Link     `json:"link_samples"`
		GameplayReady   bool                      `json:"gameplay_ready"`
		CanonicalSHA256 string                    `json:"canonical_sha256"`
		VertexSamples   map[int32]geometry.Vertex `json:"vertex_samples,omitempty"`
		TriangleProfile *geometry.TriangleProfile `json:"triangle_profile,omitempty"`
	}{"geometry-format-spike", g.Bytes(), g.NodeCount(), g.LinkCount(), g.Bounds(), nodes, links, false, canonical, vertexSamples, profile}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
