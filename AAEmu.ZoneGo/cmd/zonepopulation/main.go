package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	source := flag.String("scene", "", "read-only npc_spawners.g")
	sourceSHA := flag.String("scene-sha256", "", "expected source SHA256")
	pack := flag.String("catalog", "", "read-only ambient catalog")
	packSHA := flag.String("catalog-sha256", "", "expected catalog SHA256")
	seed := flag.Uint64("seed", 0, "explicit Go replay seed")
	flag.Parse()
	if flag.NArg() != 0 || *source == "" || *sourceSHA == "" || *pack == "" || *packSHA == "" {
		return fmt.Errorf("pass scene/catalog paths and hashes")
	}
	scene, err := placement.Load(*source, *sourceSHA)
	if err != nil {
		return err
	}
	data, err := catalog.Load(*pack, *packSHA)
	if err != nil {
		return err
	}
	content, err := entity.NewContent(data)
	if err != nil {
		return err
	}
	plan := content.PlanOrdinaryPopulation(scene, *seed)
	return json.NewEncoder(os.Stdout).Encode(struct {
		Profile              string
		GameplayReady        bool
		SceneLogicalBytes    int
		SceneCanonicalSHA256 string
		Plan                 entity.PopulationPlan
	}{"ordinary-point-population-lab-v1", false, scene.LogicalBytes(), scene.CanonicalSHA256(), plan})
}
