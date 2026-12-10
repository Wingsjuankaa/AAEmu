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

func main() { os.Exit(run()) }

func run() (exitCode int) {
	selfTest := flag.Bool("lab-self-test", false, "run synthetic TCP peers inside this container; no external World")
	zones := flag.Int("zones", 2, "laboratory transport sessions (1..32), not simulated Zones")
	beats := flag.Int("heartbeats", 2, "heartbeats per laboratory session (1..100)")
	worldConfig := flag.String("lab-world-config", "", "explicit isolated World bootstrap profile; no players or ZoneLoaded")
	actorConfig := flag.String("lab-actor-config", "", "explicit private actor frontend profile on loopback; no ZoneLoaded")
	runtimeConfig := flag.String("lab-runtime-config", "", "paired loopback transports, one semantic owner, trusted stdin controller; no ZoneLoaded")
	preflightConfig := flag.String("lab-preflight-runtime", "", "validate the same runtime sources without transports, owners or gameplay")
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
	if *preflightConfig != "" {
		modes++
	}
	if modes != 1 || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Select --lab-self-test, --lab-world-config, --lab-actor-config, --lab-runtime-config or --lab-preflight-runtime; gameplay is unavailable.")
		flag.PrintDefaults()
		return 2
	}
	profileDir := os.Getenv("AAEMU_ZONEGO_PROFILE_DIR")
	if profileDir != "" && *runtimeConfig == "" {
		fmt.Fprintln(os.Stderr, "AAEMU_ZONEGO_PROFILE_DIR requires --lab-runtime-config")
		return 2
	}
	if *preflightConfig != "" {
		result, err := lab.PreflightZoneRuntime(*preflightConfig)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if err = json.NewEncoder(os.Stdout).Encode(result); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	diagnostics, err := startRuntimeDiagnostics(profileDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := diagnostics.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			exitCode = 1
		}
	}()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *runtimeConfig != "" {
		if *runSeconds < 0 || *runSeconds > 3600 {
			fmt.Fprintln(os.Stderr, "--run-seconds must be 0..3600 for --lab-runtime-config")
			return 2
		}
		var output sync.Mutex
		var outputError error
		encoder := json.NewEncoder(os.Stdout)
		runtimeCtx, stopRuntimes := context.WithCancel(ctx)
		defer stopRuntimes()
		control, err := runtimeControlInput()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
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
			return 1
		}
		return 0
	}
	if *actorConfig != "" {
		if *runSeconds < 1 || *runSeconds > 3600 {
			fmt.Fprintln(os.Stderr, "--run-seconds must be 1..3600")
			return 2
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
			return 1
		}
		return 0
	}
	if *worldConfig != "" {
		if *runSeconds < 1 || *runSeconds > 3600 {
			fmt.Fprintln(os.Stderr, "--run-seconds must be 1..3600")
			return 2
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
			return 1
		}
		return 0
	}
	report, err := lab.SelfTest(ctx, *zones, *beats)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
