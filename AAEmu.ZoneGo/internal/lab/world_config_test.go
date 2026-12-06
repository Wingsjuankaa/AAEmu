package lab

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNavigationRequiresItsExplicitWorldProfile(t *testing.T) {
	for _, input := range []string{
		`{"profile":"world-npc-motion-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}],"lab_motion":{"navigation":{}}}`,
		`{"profile":"world-npc-path-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}],"lab_motion":{}}`,
	} {
		path := filepath.Join(t.TempDir(), "profile.json")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		err := ConnectWorld(context.Background(), path, 30*time.Second, nil)
		if err == nil || !strings.Contains(err.Error(), "navigation requires its explicit path profile") {
			t.Fatalf("profile guard did not reject before loading/dialing World: %v", err)
		}
	}
}

func TestWorldDefinitionCannotEscapeItsExplicitBootstrapProfile(t *testing.T) {
	for _, input := range []string{
		`{"profile":"world-persistent-bootstrap-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":241}]}`,
		`{"profile":"world-bootstrap-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":241,"world_definition":{"path":"must-not-read","sha256":"bad"}}]}`,
	} {
		path := filepath.Join(t.TempDir(), "profile.json")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := ConnectWorld(context.Background(), path, 30*time.Second, nil); err == nil || !strings.Contains(err.Error(), "source world definition requires") {
			t.Fatal("definition/profile guard did not reject before reading/dialing", err)
		}
	}
}

func TestRearmRequiresItsExplicitWorldProfile(t *testing.T) {
	for _, input := range []string{
		`{"profile":"world-npc-birth-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}],"lab_rearm":{}}`,
		`{"profile":"world-npc-rearm-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}]}`,
	} {
		path := filepath.Join(t.TempDir(), "profile.json")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		err := ConnectWorld(context.Background(), path, 30*time.Second, nil)
		if err == nil || !strings.Contains(err.Error(), "explicit rearm replay profile") {
			t.Fatal(err)
		}
	}
}

func TestContextCannotEscapeItsExplicitTransportProfile(t *testing.T) {
	for _, input := range []string{
		`{"profile":"world-npc-context-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}]}`,
		`{"profile":"world-npc-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}],"spawn_context":{}}`,
	} {
		path := filepath.Join(t.TempDir(), "profile.json")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := ConnectWorld(context.Background(), path, 30*time.Second, nil); err == nil || !strings.Contains(err.Error(), "spawn context requires its exact lab profile") {
			t.Fatal(err)
		}
	}
}

func TestSourceBindingsCannotEscapeTheirExactColdControlProfile(t *testing.T) {
	for _, input := range []string{
		`{"profile":"world-controlled-source-lifecycle-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}]}`,
		`{"profile":"world-scheduled-lifecycle-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":179}],"source_control":{}}`,
	} {
		path := filepath.Join(t.TempDir(), "profile.json")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := ConnectWorld(context.Background(), path, 30*time.Second, nil); err == nil || !strings.Contains(err.Error(), "source bindings require their exact controlled profile") {
			t.Fatal(err)
		}
	}
}
