package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/lab"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worker"
)

func main() {
	selfTest := flag.Bool("lab-self-test", false, "run synthetic TCP peers inside this container; no external World")
	zones := flag.Int("zones", 2, "laboratory transport sessions (1..32), not simulated Zones")
	beats := flag.Int("heartbeats", 2, "heartbeats per laboratory session (1..100)")
	worldConfig := flag.String("lab-world-config", "", "explicit isolated World bootstrap profile; no players or ZoneLoaded")
	runSeconds := flag.Int("run-seconds", 15, "bounded isolated World test duration")
	flag.Parse()
	if (*selfTest == (*worldConfig != "")) || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Select --lab-self-test or --lab-world-config; gameplay is unavailable.")
		flag.PrintDefaults()
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *worldConfig != "" {
		if *runSeconds < 1 || *runSeconds > 3600 {
			fmt.Fprintln(os.Stderr, "--run-seconds must be 1..3600")
			os.Exit(2)
		}
		var output sync.Mutex
		var outputError error
		encoder := json.NewEncoder(os.Stdout)
		err := lab.ConnectWorld(ctx, *worldConfig, time.Duration(*runSeconds)*time.Second, func(event worker.Event) {
			output.Lock()
			defer output.Unlock()
			if outputError != nil {
				return
			}
			outputError = encoder.Encode(struct {
				Profile       string       `json:"profile"`
				Event         worker.Event `json:"event"`
				GameplayReady bool         `json:"gameplay_ready"`
			}{"world-bootstrap-lab-v1", event, false})
		})
		if err == nil {
			err = outputError
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	report, err := lab.SelfTest(ctx, *zones, *beats)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
