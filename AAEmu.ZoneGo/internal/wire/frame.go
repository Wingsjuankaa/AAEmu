// Package wire implements the bounded, little-endian World/Zone TCP envelope.
// It contains no gameplay policy. See Docs/ZoneGo/transport-contract.v1.json.
package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const MaxBodyBytes = 65535 - 2 // u16 payload length includes the opcode.

var ErrInvalidLength = errors.New("invalid zone frame length")

type Frame struct {
	Opcode uint16
	Body   []byte
}

// ReadFrame consumes exactly one frame. EOF between frames is clean; a partial
// frame returns an error. Invalid prefixes are fatal for this lab implementation.
func ReadFrame(r io.Reader) (Frame, error) {
	var prefix [2]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return Frame{}, err
	}
	n := int(binary.LittleEndian.Uint16(prefix[:]))
	if n < 2 {
		return Frame{}, fmt.Errorf("%w: %d", ErrInvalidLength, n)
	}
	payload := make([]byte, n) // At most 64 KiB, irrespective of peer input.
	if _, err := io.ReadFull(r, payload); err != nil {
		return Frame{}, fmt.Errorf("zone payload: %w", err)
	}
	return Frame{Opcode: binary.LittleEndian.Uint16(payload), Body: payload[2:]}, nil
}

func WriteFrame(w io.Writer, frame Frame) error {
	if len(frame.Body) > MaxBodyBytes {
		return fmt.Errorf("%w: body %d exceeds %d", ErrInvalidLength, len(frame.Body), MaxBodyBytes)
	}
	var header [4]byte
	binary.LittleEndian.PutUint16(header[:2], uint16(len(frame.Body)+2))
	binary.LittleEndian.PutUint16(header[2:], frame.Opcode)
	if err := writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, frame.Body)
}

func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if n < 0 || n > len(b) {
			return io.ErrShortWrite
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
