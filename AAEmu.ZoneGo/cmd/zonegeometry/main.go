package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func main() {
	path := flag.String("netmission", "", "read-only NetMission v55 file")
	sha := flag.String("sha256", "", "required expected input hash")
	flag.Parse()
	if *path == "" || *sha == "" || flag.NArg() != 0 {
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
	for _, row := range []int{0, g.NodeCount() / 2, g.NodeCount() - 1} {
		if row >= 0 && row < g.NodeCount() {
			nodes[row], _ = g.Node(row)
		}
	}
	for _, row := range []int{0, g.LinkCount() / 2, g.LinkCount() - 1} {
		if row >= 0 && row < g.LinkCount() {
			links[row], _ = g.Link(row)
		}
	}
	report := struct {
		Profile         string                `json:"profile"`
		Bytes           int                   `json:"bytes"`
		Nodes           int                   `json:"nodes"`
		Links           int                   `json:"links"`
		Bounds          geometry.Bounds       `json:"bounds"`
		NodeSamples     map[int]geometry.Node `json:"node_samples"`
		LinkSamples     map[int]geometry.Link `json:"link_samples"`
		GameplayReady   bool                  `json:"gameplay_ready"`
		CanonicalSHA256 string                `json:"canonical_sha256"`
	}{"geometry-format-spike", g.Bytes(), g.NodeCount(), g.LinkCount(), g.Bounds(), nodes, links, false, canonical}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
