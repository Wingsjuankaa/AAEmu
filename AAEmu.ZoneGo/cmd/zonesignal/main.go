// zonesignal verifies spawner event envelopes and native control plans offline.
// It opens no network connection and executes no actor or controller actions.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

type sample struct {
	ID      int
	BodyHex string
	Policy  spawn.SignalPolicy
}
type output struct {
	ID      int
	Decoded *entity.SpawnerEvent `json:",omitempty"`
	Plan    *spawn.SignalPlan    `json:",omitempty"`
	Invalid bool                 `json:",omitempty"`
}

func evaluate(source io.Reader, target io.Writer) error {
	in := &io.LimitedReader{R: source, N: 16*1024*1024 + 1}
	d := json.NewDecoder(in)
	d.DisallowUnknownFields()
	e := json.NewEncoder(target)
	for count := 0; ; count++ {
		var s sample
		err := d.Decode(&s)
		if in.N == 0 {
			return errors.New("signal replay exceeds 16 MiB")
		}
		if err == io.EOF {
			return nil
		}
		if err != nil || count >= 32768 || s.ID != count || len(s.BodyHex) > 128 {
			return errors.New("invalid signal replay or sample budget")
		}
		body, err := hex.DecodeString(s.BodyHex)
		if err != nil {
			return err
		}
		p, err := entity.DecodeSpawnerEvent(body)
		o := output{ID: s.ID, Invalid: err != nil}
		if err == nil {
			plan := spawn.PlanSignal(s.Policy, p.Code, p.Reason.Type)
			o.Decoded, o.Plan = &p, &plan
		}
		if err := e.Encode(o); err != nil {
			return err
		}
	}
}

func main() {
	if len(os.Args) != 1 {
		panic("zonesignal accepts NDJSON on stdin only")
	}
	if err := evaluate(os.Stdin, os.Stdout); err != nil {
		panic(err)
	}
}
