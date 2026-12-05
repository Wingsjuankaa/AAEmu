// Package asset reads bounded, immutable inputs with explicit provenance hashes.
package asset

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
)

var ErrAsset = errors.New("invalid verified asset")

// Read makes a single allocation after checking the file size. The caller owns
// the returned bytes and must not expose them through a mutable shared API.
func Read(path, expectedSHA256 string, maxBytes int64) ([]byte, error) {
	expected, err := hex.DecodeString(expectedSHA256)
	if err != nil || len(expected) != sha256.Size {
		return nil, fmt.Errorf("%w: expected SHA-256 required", ErrAsset)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if maxBytes < 0 || info.Size() < 0 || info.Size() > maxBytes {
		return nil, fmt.Errorf("%w: file exceeds budget", ErrAsset)
	}
	b := make([]byte, int(info.Size()))
	if _, err := io.ReadFull(f, b); err != nil {
		return nil, err
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("%w: input changed during load", ErrAsset)
	}
	actual := sha256.Sum256(b)
	if !bytes.Equal(actual[:], expected) {
		return nil, fmt.Errorf("%w: SHA-256 mismatch", ErrAsset)
	}
	return b, nil
}
