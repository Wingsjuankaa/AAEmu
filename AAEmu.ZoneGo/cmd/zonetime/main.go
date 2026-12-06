// zonetime evaluates bounded offline game-hour samples. It never connects to
// World, advances a clock, handles events or announces a gameplay capability.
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
)

type sample struct {
	SpawnerType        uint32
	PreviousHour, Hour float32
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
	content, err := entity.NewContent(pack)
	if err != nil {
		return err
	}
	return evaluate(content, os.Stdin, os.Stdout)
}

func evaluate(content *entity.Content, source io.Reader, output io.Writer) error {
	// Detect an oversized input explicitly; never silently truncate a replay.
	input := &io.LimitedReader{R: source, N: 4*1024*1024 + 1}
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	encoder := json.NewEncoder(output)
	for n := 0; ; n++ {
		var s sample
		err := decoder.Decode(&s)
		if input.N == 0 {
			return errors.New("time replay exceeds 4 MiB")
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if n >= 100000 {
			return errors.New("time replay exceeds sample budget")
		}
		window, err := content.SpawnerTime(s.SpawnerType)
		if err != nil {
			return err
		}
		decision, err := window.Evaluate(s.PreviousHour, s.Hour)
		if err != nil {
			return err
		}
		if err = encoder.Encode(struct {
			Sample        sample
			Window        entity.SpawnerTime
			Decision      entity.TimeDecision
			GameplayReady bool
		}{s, window, decision, false}); err != nil {
			return err
		}
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
