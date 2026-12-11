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

// Verify authenticates a new alias before reusing an already-decoded immutable
// asset. A bounded streaming buffer avoids allocating another complete payload.
func Verify(path, expectedSHA256 string, maxBytes int64) error {
	expected, err := hex.DecodeString(expectedSHA256)
	if err != nil || len(expected) != sha256.Size {
		return fmt.Errorf("%w: expected SHA-256 required", ErrAsset)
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
	if maxBytes < 0 || info.Size() < 0 || info.Size() > maxBytes {
		return fmt.Errorf("%w: file exceeds budget", ErrAsset)
	}
	hash := sha256.New()
	n, err := io.CopyBuffer(hash, io.LimitReader(f, info.Size()), make([]byte, 32<<10))
	if err != nil {
		return err
	}
	if n != info.Size() {
		return fmt.Errorf("%w: input changed during verification", ErrAsset)
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return fmt.Errorf("%w: input changed during verification", ErrAsset)
	}
	if !bytes.Equal(hash.Sum(nil), expected) {
		return fmt.Errorf("%w: SHA-256 mismatch", ErrAsset)
	}
	return nil
}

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
