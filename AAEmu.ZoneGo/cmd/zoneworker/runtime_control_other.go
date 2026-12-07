//go:build !linux

package main

import (
	"errors"
	"os"
)

func runtimeControlInput() (*os.File, error) {
	return nil, errors.New("the paired laboratory controller currently requires Linux pipe stdin")
}
