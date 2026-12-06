package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type result struct {
	Language          string    `json:"language"`
	Runtime           string    `json:"runtime"`
	Baseline          uint64    `json:"baseline_heap_bytes"`
	Retained          uint64    `json:"retained_heap_bytes"`
	Delta             int64     `json:"retained_delta_bytes"`
	Allocated         uint64    `json:"allocated_bytes"`
	InputBytes        int       `json:"input_bytes"`
	Readers           int       `json:"held_readers"`
	Records           int       `json:"records"`
	Points            int       `json:"points"`
	Modifiers         int       `json:"modifiers"`
	Hashes            [2]string `json:"input_sha256"`
	IncludesInputs    bool      `json:"includes_input_arrays"`
	LogicalIndexBytes int       `json:"logical_index_bytes"`
	RSSOrZone         bool      `json:"rss_or_zone_memory"`
}

func main() {
	if runtime.GOOS != "linux" || len(os.Args) != 5 {
		panic("Linux: path0 SHA0 path1 SHA1")
	}
	paths := [2]string{os.Args[1], os.Args[3]}
	hashes := [2]string{os.Args[2], os.Args[4]}
	warmup(paths, hashes)
	runtime.GC()
	runtime.GC()
	value := measure(paths, hashes)
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		panic(err)
	}
}

//go:noinline
func warmup(paths, hashes [2]string) {
	held := load(paths, hashes)
	counts(held)
	runtime.KeepAlive(held)
}

//go:noinline
func load(paths, hashes [2]string) [2]*geometry.AreaBlock {
	var held [2]*geometry.AreaBlock
	for i := 0; i < 2; i++ {
		value, err := geometry.LoadAreaBlock(paths[i], hashes[i])
		if err != nil {
			panic(err)
		}
		if value.SHA256() != hashes[i] {
			panic("input SHA")
		}
		held[i] = value
	}
	counts(held)
	return held
}

func counts(held [2]*geometry.AreaBlock) (int, int, int) {
	records, points, modifiers := 0, 0, 0
	for _, value := range held {
		records += value.RecordCount()
		points += value.TotalPoints()
		n, err := value.SectionCount(geometry.AreaNavigationModifiers)
		if err != nil {
			panic(err)
		}
		modifiers += n
	}
	if records != 349 || points != 9404 || modifiers != 13 {
		panic(fmt.Sprintf("counts %d/%d/%d", records, points, modifiers))
	}
	return records, points, modifiers
}

//go:noinline
func measure(paths, hashes [2]string) result {
	runtime.GC()
	runtime.GC()
	var before, after, allocation runtime.MemStats
	runtime.ReadMemStats(&before)
	held := load(paths, hashes)
	runtime.ReadMemStats(&allocation)
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&after)
	records, points, modifiers := counts(held)
	value := result{Language: "Go", Runtime: runtime.Version(), Baseline: before.HeapAlloc, Retained: after.HeapAlloc,
		Delta: int64(after.HeapAlloc) - int64(before.HeapAlloc), Allocated: allocation.TotalAlloc - before.TotalAlloc,
		InputBytes: held[0].Bytes() + held[1].Bytes(), Readers: 2, Records: records, Points: points, Modifiers: modifiers,
		Hashes: hashes, IncludesInputs: true, LogicalIndexBytes: held[0].IndexBytes() + held[1].IndexBytes()}
	runtime.KeepAlive(held)
	return value
}
