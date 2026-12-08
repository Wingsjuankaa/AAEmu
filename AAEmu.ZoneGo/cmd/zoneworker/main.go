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
	actorConfig := flag.String("lab-actor-config", "", "explicit private actor frontend profile on loopback; no ZoneLoaded")
	runtimeConfig := flag.String("lab-runtime-config", "", "paired loopback transports, one semantic owner, trusted stdin controller; no ZoneLoaded")
	runSeconds := flag.Int("run-seconds", 15, "isolated World test duration; 0 waits for cancellation only with --lab-runtime-config")
	flag.Parse()
	modes := 0
	if *selfTest {
		modes++
	}
	if *worldConfig != "" {
		modes++
	}
	if *actorConfig != "" {
		modes++
	}
	if *runtimeConfig != "" {
		modes++
	}
	if modes != 1 || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Select --lab-self-test, --lab-world-config, --lab-actor-config or --lab-runtime-config; gameplay is unavailable.")
		flag.PrintDefaults()
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *runtimeConfig != "" {
		if *runSeconds < 0 || *runSeconds > 3600 {
			fmt.Fprintln(os.Stderr, "--run-seconds must be 0..3600 for --lab-runtime-config")
			os.Exit(2)
		}
		var output sync.Mutex
		var outputError error
		encoder := json.NewEncoder(os.Stdout)
		runtimeCtx, stopRuntimes := context.WithCancel(ctx)
		defer stopRuntimes()
		control, err := runtimeControlInput()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		err = lab.ConnectZoneRuntimes(runtimeCtx, *runtimeConfig, time.Duration(*runSeconds)*time.Second, control, func(event lab.RuntimeEvent) {
			output.Lock()
			defer output.Unlock()
			if outputError == nil {
				outputError = encoder.Encode(event)
				if outputError != nil {
					stopRuntimes()
				}
			}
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
	if *actorConfig != "" {
		if *runSeconds < 1 || *runSeconds > 3600 {
			fmt.Fprintln(os.Stderr, "--run-seconds must be 1..3600")
			os.Exit(2)
		}
		var output sync.Mutex
		var outputError error
		encoder := json.NewEncoder(os.Stdout)
		actorCtx, stopActors := context.WithCancel(ctx)
		defer stopActors()
		err := lab.ConnectActorPeers(actorCtx, *actorConfig, time.Duration(*runSeconds)*time.Second, func(event lab.ActorPeerEvent) {
			output.Lock()
			defer output.Unlock()
			if outputError == nil {
				outputError = encoder.Encode(event)
				if outputError != nil {
					stopActors()
				}
			}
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
			}{event.Profile, event, false})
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
