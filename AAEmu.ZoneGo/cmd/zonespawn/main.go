// zonespawn replays source spawner scheduling offline. It opens no World
// connection and does not claim live respawn/AI/geometry or game-hour integration.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

type action struct {
	Op             string
	NowMS, RetryMS int64
	WindowOpen     bool
	Key            int
	Uniform        float32
	Result         spawn.Result
}
type sample struct {
	SpawnerType uint32
	Uniforms    []float32
	Actions     []action
}
type step struct {
	Action  action
	Attempt *spawn.Attempt `json:",omitempty"`
	Ready   bool
	State   spawn.State
	Front   *spawn.Job `json:",omitempty"`
}
type output struct {
	Sample        sample
	Rules         spawn.Rules
	DelaysMS      []int64
	Steps         []step `json:",omitempty"`
	GameplayReady bool
}

func replay(r spawn.Rules, actions []action) ([]step, error) {
	s, err := spawn.NewController(r)
	if err != nil {
		return nil, err
	}
	result := make([]step, 0, len(actions))
	for _, a := range actions {
		v := step{Action: a}
		switch a.Op {
		case "activate":
			err = s.Activate(a.NowMS, a.RetryMS)
		case "deactivate":
			err = s.Deactivate(a.NowMS)
		case "release":
			err = s.Release(a.Key, a.NowMS, a.Uniform)
		case "attempt":
			if a.Result > spawn.RetryPlacement {
				return nil, spawn.ErrSchedule
			}
			var attempt spawn.Attempt
			attempt, v.Ready, err = s.Begin(a.NowMS, a.WindowOpen)
			if err == nil && v.Ready {
				v.Attempt = &attempt
				err = s.Finish(attempt, a.Result)
			}
		default:
			return nil, errors.New("unknown scheduling action")
		}
		if err != nil {
			return nil, err
		}
		v.State = s.State()
		if front, ok := s.NextJob(); ok {
			v.Front = &front
		}
		result = append(result, v)
	}
	return result, nil
}

func evaluate(content *entity.Content, source io.Reader, target io.Writer) error {
	input := &io.LimitedReader{R: source, N: 16*1024*1024 + 1}
	d := json.NewDecoder(input)
	d.DisallowUnknownFields()
	e := json.NewEncoder(target)
	for n := 0; ; n++ {
		var s sample
		err := d.Decode(&s)
		if input.N == 0 {
			return errors.New("spawn replay exceeds 16 MiB")
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if n >= 50000 || len(s.Uniforms) < 1 || len(s.Uniforms) > 16 || len(s.Actions) > 128 {
			return errors.New("spawn replay exceeds sample/action budget")
		}
		r, err := content.SpawnerRules(s.SpawnerType)
		if err != nil {
			return err
		}
		o := output{Sample: s, Rules: r, DelaysMS: make([]int64, len(s.Uniforms))}
		for i, u := range s.Uniforms {
			o.DelaysMS[i], err = r.DelayMS(u)
			if err != nil {
				return err
			}
		}
		if len(s.Actions) > 0 {
			o.Steps, err = replay(r, s.Actions)
			if err != nil {
				return err
			}
		}
		if err = e.Encode(o); err != nil {
			return err
		}
	}
}
func run() error {
	path := flag.String("catalog", "", "read-only catalog path")
	sha := flag.String("catalog-sha256", "", "expected catalog SHA256")
	flag.Parse()
	if flag.NArg() != 0 || *path == "" || *sha == "" {
		return errors.New("pass catalog path and SHA256")
	}
	pack, err := catalog.Load(*path, *sha)
	if err != nil {
		return err
	}
	c, err := entity.NewContent(pack)
	if err != nil {
		return err
	}
	return evaluate(c, os.Stdin, os.Stdout)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
