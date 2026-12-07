package main

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

// A descriptor inherited as fd0 may be blocking and outside Go's poller.
// Closing that os.Stdin does not interrupt an already blocked pipe read.
// Hand a nonblocking duplicate to NewFile so Close can wake the control reader.
// This function transfers ownership of the duplicate, never of the original.
func runtimeControlInput() (*os.File, error) {
	fd, err := syscall.Dup(int(os.Stdin.Fd()))
	if err != nil {
		return nil, fmt.Errorf("duplicate runtime control pipe: %w", err)
	}
	syscall.CloseOnExec(fd)
	if err = syscall.SetNonblock(fd, true); err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("make runtime control pipe pollable: %w", err)
	}
	f := os.NewFile(uintptr(fd), "zone-runtime-control")
	if f == nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("open runtime control pipe")
	}
	// Explicitly reject nonpollable input (for example a regular file), rather
	// than promising bounded shutdown while a reader cannot be interrupted.
	if err = f.SetReadDeadline(time.Time{}); err != nil {
		f.Close()
		return nil, fmt.Errorf("runtime controller requires a pollable pipe: %w", err)
	}
	return f, nil
}
