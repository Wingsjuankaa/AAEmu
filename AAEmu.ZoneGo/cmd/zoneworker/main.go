package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/lab"
)

func main() {
	selfTest := flag.Bool("lab-self-test", false, "run synthetic TCP peers inside this container; no external World")
	zones := flag.Int("zones", 2, "laboratory transport sessions (1..32), not simulated Zones")
	beats := flag.Int("heartbeats", 2, "heartbeats per laboratory session (1..100)")
	flag.Parse()
	if !*selfTest || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Only --lab-self-test is implemented; gameplay and real World connections are unavailable.")
		flag.PrintDefaults()
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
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
