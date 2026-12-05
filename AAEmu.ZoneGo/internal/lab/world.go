package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worker"
)

type WorldConfig struct {
	Profile  string `json:"profile"`
	Endpoint string `json:"world_endpoint"`
	Zones    []struct {
		ZoneID     int32  `json:"zone_id"`
		InstanceID uint32 `json:"instance_id"`
	} `json:"zones"`
}

// ConnectWorld is deliberately restricted to the isolated Compose service name.
// It parses real World bootstrap but never sends ZoneLoaded or player state.
func ConnectWorld(ctx context.Context, path string, runFor time.Duration, observe func(worker.Event)) error {
	if runFor < time.Second || runFor > time.Hour {
		return errors.New("lab duration must be 1 second..1 hour")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 65536 {
		return errors.New("lab config exceeds 64 KiB")
	}
	decoder := json.NewDecoder(io.LimitReader(f, 65537))
	decoder.DisallowUnknownFields()
	var config WorldConfig
	if err := decoder.Decode(&config); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("surplus config JSON")
	}
	if config.Profile != "world-bootstrap-lab-v1" || config.Endpoint != "world:1240" || len(config.Zones) < 1 || len(config.Zones) > 32 {
		return errors.New("only the isolated world-bootstrap-lab-v1 profile with world:1240 is supported")
	}
	options := make([]worker.Options, len(config.Zones))
	var counters sync.Mutex
	complete := map[[2]uint32]bool{}
	beats := map[[2]uint32]int{}
	observer := func(event worker.Event) {
		key := [2]uint32{uint32(event.ZoneID), event.InstanceID}
		counters.Lock()
		if event.Kind == "world_bootstrap_complete" && event.Bootstrap.Complete {
			complete[key] = true
		}
		if event.Kind == "heartbeat_sent" && complete[key] {
			beats[key]++
		}
		counters.Unlock()
		if observe != nil {
			observe(event)
		}
	}
	for i, zone := range config.Zones {
		options[i] = worker.Options{
			// These fields are unused by the current C# receiver. Zero is an
			// explicit Go lab identity, not an inferred retail-native default.
			Join:        wire.Join{ZoneID: zone.ZoneID, InstanceID: zone.InstanceID},
			JoinTimeout: 10 * time.Second, WriteTimeout: 3 * time.Second, HeartbeatInterval: time.Second,
			WorldBootstrap: true, Observe: observer,
		}
	}
	deadline, cancel := context.WithTimeout(ctx, runFor)
	defer cancel()
	err = worker.RunMany(deadline, options, func(ctx context.Context, _ wire.Join) (net.Conn, error) {
		return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", config.Endpoint)
	})
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		counters.Lock()
		defer counters.Unlock()
		if len(complete) != len(options) {
			return errors.New("World bootstrap incomplete at test deadline")
		}
		for key := range complete {
			if beats[key] < 1 {
				return errors.New("no post-bootstrap heartbeat observed")
			}
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("isolated World session: %w", err)
	}
	return nil
}
