// Package lab contains a synthetic local peer for container smoke tests.
// It never contacts the user's World and is not a simulation backend.
package lab

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worker"
)

type Report struct {
	Profile                  string `json:"profile"`
	Synthetic                bool   `json:"synthetic"`
	TransportSessions        int    `json:"transport_sessions"`
	ObservedJoins            int    `json:"observed_joins"`
	ObservedHeartbeats       int    `json:"observed_heartbeats"`
	SimulatedZones           int    `json:"simulated_zones"`
	ExternalWorldConnections int    `json:"external_world_connections"`
	SendsZoneLoaded          bool   `json:"sends_zone_loaded"`
}

// acceptedBody is a synthetic accepted response with one feature byte, as allowed
// by the current C# sender. Golden tests cover the full production feature set.
func acceptedBody() []byte {
	b, _ := hex.DecodeString("0000010031000000000000000000000000000000")
	return b
}

func SelfTest(ctx context.Context, count, beats int) (Report, error) {
	report := Report{Profile: "transport-lab-v1", Synthetic: true, TransportSessions: count}
	if count < 1 || count > 32 || beats < 1 || beats > 100 {
		return report, errors.New("lab bounds: 1..32 sessions and 1..100 heartbeats")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return report, err
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// The context closes the listener so a failed client cannot leave Accept stuck.
	stopListen := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stopListen()
	var mu sync.Mutex
	seen := map[int32]bool{}
	errorsFromPeers := make(chan error, count)
	releasePeers := make(chan struct{})
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		var peers sync.WaitGroup
		defer peers.Wait()
		for range count {
			conn, err := listener.Accept()
			if err != nil {
				errorsFromPeers <- err
				return
			}
			peers.Add(1)
			go func(conn net.Conn) {
				defer peers.Done()
				defer conn.Close()
				stopConn := context.AfterFunc(ctx, func() { _ = conn.Close() })
				defer stopConn()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				errorsFromPeers <- servePeer(conn, beats, func(zone int32) error {
					mu.Lock()
					defer mu.Unlock()
					if seen[zone] {
						return errors.New("duplicate joined identity")
					}
					seen[zone] = true
					report.ObservedJoins++
					return nil
				}, func() { mu.Lock(); report.ObservedHeartbeats++; mu.Unlock() })
				select {
				case <-releasePeers:
				case <-ctx.Done():
				}
			}(conn)
		}
	}()
	options := make([]worker.Options, count)
	for i := range options {
		options[i] = worker.Options{
			Join:        wire.Join{ZoneID: int32(700001 + i), InstanceID: 0},
			JoinTimeout: time.Second, WriteTimeout: time.Second, HeartbeatInterval: 10 * time.Millisecond,
		}
	}
	workerDone := make(chan error, 1)
	go func() {
		workerDone <- worker.RunMany(ctx, options, func(ctx context.Context, _ wire.Join) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", listener.Addr().String())
		})
	}()
	// Peers stop reading after the requested heartbeat count. Keep connections open
	// until the whole group reaches that boundary, then cancel all sessions together.
	var peerErr error
	for i := 0; i < count; i++ {
		select {
		case err := <-errorsFromPeers:
			if err != nil && peerErr == nil {
				peerErr = err
			}
		case <-ctx.Done():
			peerErr = ctx.Err()
			i = count
		}
	}
	cancel()
	close(releasePeers)
	workerErr := <-workerDone
	<-serverDone
	mu.Lock()
	snapshot := report
	mu.Unlock()
	if peerErr != nil {
		return snapshot, peerErr
	}
	if workerErr != nil && !errors.Is(workerErr, context.Canceled) {
		return snapshot, workerErr
	}
	if snapshot.ObservedJoins != count || snapshot.ObservedHeartbeats != count*beats {
		return snapshot, fmt.Errorf("incomplete transport smoke: %+v", snapshot)
	}
	return snapshot, nil
}

func servePeer(conn net.Conn, beats int, joined func(int32) error, heartbeat func()) error {
	frame, err := wire.ReadFrame(conn)
	if err != nil {
		return err
	}
	if frame.Opcode != wire.ZWJoin {
		return errors.New("first frame is not Join")
	}
	join, err := wire.DecodeJoin(frame.Body)
	if err != nil {
		return err
	}
	if err := joined(join.ZoneID); err != nil {
		return err
	}
	if err := wire.WriteFrame(conn, wire.Frame{Opcode: wire.WZJoinResponse, Body: acceptedBody()}); err != nil {
		return err
	}
	for range beats {
		frame, err := wire.ReadFrame(conn)
		if err != nil {
			return err
		}
		if frame.Opcode != wire.ZWHeartbeat || !bytes.Equal(frame.Body, []byte{}) {
			return fmt.Errorf("unexpected packet 0x%04X (ZoneLoaded is forbidden)", frame.Opcode)
		}
		heartbeat()
	}
	return nil
}
