// zonecontrol classifies shipped scenes using one shared immutable control
// projection. It neither connects to World nor starts population/simulation.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/control"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

type asset struct{ Path, SHA256 string }
type input struct {
	Profile          string
	Ambient, Control asset
	Scenes           []struct {
		ZoneID int32
		asset
	}
}
type zone struct {
	ZoneID       int32
	SourceSHA256 string
	Summary      control.Summary
	Policies     []control.Policy
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	path := flag.String("manifest", "", "bounded source-control inspector manifest")
	flag.Parse()
	if *path == "" || flag.NArg() != 0 {
		return fmt.Errorf("pass --manifest")
	}
	f, err := os.Open(*path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 512*1024 {
		return fmt.Errorf("control inspector manifest exceeds 512 KiB")
	}
	d := json.NewDecoder(io.LimitReader(f, 512*1024+1))
	d.DisallowUnknownFields()
	var in input
	if err = d.Decode(&in); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("surplus manifest")
	}
	if in.Profile != "source-control-inspector-v1" || len(in.Scenes) == 0 || len(in.Scenes) > 512 {
		return fmt.Errorf("unsupported control inspector profile/count")
	}
	amb, err := catalog.Load(in.Ambient.Path, in.Ambient.SHA256)
	if err != nil {
		return err
	}
	scenes := make([]*placement.Scene, len(in.Scenes))
	seen := map[int32]bool{}
	for i, s := range in.Scenes {
		if s.ZoneID <= 0 || seen[s.ZoneID] {
			return fmt.Errorf("invalid or repeated Zone ID")
		}
		seen[s.ZoneID] = true
		scenes[i], err = placement.Load(s.Path, s.SHA256)
		if err != nil {
			return fmt.Errorf("Zone %d: %w", s.ZoneID, err)
		}
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	pack, err := catalog.Load(in.Control.Path, in.Control.SHA256)
	if err != nil {
		return err
	}
	bindings, err := control.New(pack, amb)
	if err != nil {
		return err
	}
	plans := make([]*control.Plan, len(scenes))
	for i, s := range scenes {
		plans[i], err = bindings.Classify(s)
		if err != nil {
			return fmt.Errorf("Zone %d: %w", in.Scenes[i].ZoneID, err)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	// Count control's additional heap with ambient data/scenes already resident.
	// This is not a functional Zone benchmark: there are no actors/AI/physics.
	heapDelta := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	runtime.KeepAlive(amb)
	runtime.KeepAlive(scenes)
	runtime.KeepAlive(bindings)
	runtime.KeepAlive(plans)
	zones := make([]zone, len(plans))
	totalFlags := 0
	for i, p := range plans {
		zones[i] = zone{ZoneID: in.Scenes[i].ZoneID, SourceSHA256: in.Scenes[i].SHA256, Summary: p.Summary(), Policies: make([]control.Policy, p.Summary().Placements)}
		totalFlags += p.Summary().FlagBytes
		for row := range zones[i].Policies {
			zones[i].Policies[row], _ = p.At(row)
		}
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Profile                                   string
		GameplayReady                             bool
		Shared                                    control.Coverage
		TotalFlagBytes                            int
		AdditionalControlHeapBytes                int64
		AmbientAndSceneBytesExcludedFromHeapDelta bool
		Zones                                     []zone
	}{in.Profile, false, bindings.Coverage(), totalFlags, heapDelta, true, zones})
}
