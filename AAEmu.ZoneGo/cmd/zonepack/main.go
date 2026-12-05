package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

func main() {
	path := flag.String("inspect", "", "read-only partial catalog path")
	sha := flag.String("sha256", "", "required expected hash from the compiler manifest")
	contexts := flag.Int("logical-contexts", 16, "reference-sharing demonstration; no simulated Zones")
	flag.Parse()
	if *path == "" || *sha == "" || *contexts < 1 || *contexts > 1024 || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Pass --inspect PATH --sha256 HASH and 1..1024 --logical-contexts")
		os.Exit(2)
	}
	c, err := catalog.Load(*path, *sha)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	shared := make([]*catalog.Catalog, *contexts)
	for i := range shared {
		shared[i] = c
	}
	counts := make(map[string]int)
	type sample struct {
		ID     int64                    `json:"id"`
		Values map[string]catalog.Value `json:"values"`
	}
	samples := make(map[string][]sample)
	for _, name := range c.Tables() {
		table, _ := c.Table(name)
		counts[name] = table.Rows()
		selected := map[int]bool{}
		for _, row := range []int{0, table.Rows() / 2, table.Rows() - 1} {
			if row < 0 || row >= table.Rows() || selected[row] {
				continue
			}
			selected[row] = true
			id, err := table.Get(row, "id")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if found, ok := table.FindID(id.Integer); !ok || found != row {
				fmt.Fprintln(os.Stderr, "index mismatch")
				os.Exit(1)
			}
			values := make(map[string]catalog.Value)
			for _, column := range table.Columns() {
				value, err := table.Get(row, column)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				values[column] = value
			}
			samples[name] = append(samples[name], sample{id.Integer, values})
		}
	}
	report := struct {
		Profile        string              `json:"profile"`
		Bytes          int                 `json:"catalog_bytes"`
		Tables         map[string]int      `json:"table_rows"`
		Contexts       int                 `json:"logical_contexts"`
		CatalogCopies  int                 `json:"catalog_copies"`
		GameplayReady  bool                `json:"gameplay_ready"`
		SimulatedZones int                 `json:"simulated_zones"`
		Samples        map[string][]sample `json:"samples"`
	}{"partial-catalog-experiment", c.Bytes(), counts, len(shared), 1, false, 0, samples}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
