package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func main() {
	input := flag.String("input", "", "read-only heightmap v24/node5 file")
	sha := flag.String("sha256", "", "required expected SHA-256")
	flag.Parse()
	if flag.NArg() != 0 || *input == "" || *sha == "" {
		fmt.Fprintln(os.Stderr, "Pass --input and --sha256")
		os.Exit(2)
	}
	h, err := geometry.LoadHeightmap(*input, *sha)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	s, err := geometry.NewTerrainSurface(h)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sizes := map[int]int{}
	samples := 0
	for i := 0; i < h.NodeCount(); i++ {
		n, _ := h.Node(i)
		sizes[n.Size]++
		samples += n.Size * n.Size
	}
	type query struct {
		X, Y   float32
		Sample geometry.SurfaceSample
		Found  bool
	}
	queries := []query{}
	for _, xy := range [][2]float32{{0, 0}, {305, 67}, {511.5, 511.5}, {1023.9, 1023.9}} {
		v, ok := s.At(xy[0], xy[1])
		queries = append(queries, query{xy[0], xy[1], v, ok})
	}
	// Multiple instance contexts reference the same immutable surface/heightmap.
	type context struct {
		instanceID uint32
		surface    *geometry.TerrainSurface
	}
	contexts := make([]context, 16)
	for i := range contexts {
		contexts[i] = context{uint32(i), s}
	}
	var checksum float64
	for i := 0; i < 100000; i++ {
		c := contexts[i%len(contexts)]
		v, ok := c.surface.At(float32(i%1024), float32((i*7)%1024))
		if ok {
			checksum += float64(v.Height)
		}
	}
	var mem runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&mem)
	result := struct {
		Profile     string      `json:"profile"`
		Canonical   string      `json:"canonical_sha256"`
		Nodes       int         `json:"node_count"`
		Samples     int         `json:"sample_count"`
		Sizes       map[int]int `json:"node_sizes"`
		Retained    int         `json:"heightmap_buffer_and_index_bytes"`
		Heap        uint64      `json:"diagnostic_heap_alloc_bytes"`
		Contexts    int         `json:"logical_contexts"`
		Copies      int         `json:"shared_heightmap_instances"`
		Coordinates string      `json:"query_coordinates"`
		Queries     []query     `json:"queries"`
		Checksum    float64     `json:"query_checksum"`
		Gameplay    bool        `json:"gameplay_ready"`
	}{"heightmap-v24-node5-source-surface-lab", h.CanonicalSHA256(), h.NodeCount(), samples, sizes, h.RetainedBytes(), mem.HeapAlloc, len(contexts), 1, "cell-local metres, source float scale; no world placement or collision", queries, checksum, false}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	runtime.KeepAlive(contexts)
	runtime.KeepAlive(h)
}
