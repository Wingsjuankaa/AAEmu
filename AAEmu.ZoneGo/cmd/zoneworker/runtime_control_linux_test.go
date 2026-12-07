package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("ZONEGO_TEST_INHERITED_CONTROL_PIPE") == "1" {
		control, err := runtimeControlInput()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		done := make(chan error, 1)
		go func() { time.Sleep(30 * time.Millisecond); done <- control.Close() }()
		scanner := bufio.NewScanner(control)
		if scanner.Scan() || !errors.Is(scanner.Err(), os.ErrClosed) {
			fmt.Fprintln(os.Stderr, "inherited pipe read did not wake on close", scanner.Err())
			os.Exit(1)
		}
		if err = <-done; err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("closed inherited control pipe while writer remained open")
		return
	}
	os.Exit(m.Run())
}

func TestRuntimeControlClosesBlockingInheritedPipe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0])
	command.Env = append(os.Environ(), "ZONEGO_TEST_INHERITED_CONTROL_PIPE=1")
	writer, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close() // Intentionally remains OPEN until the child has exited.
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err = command.Run(); err != nil {
		t.Fatalf("real inherited fd0 shutdown: %v: %s", err, output.String())
	}
	if !bytes.Contains(output.Bytes(), []byte("closed inherited control pipe while writer remained open")) {
		t.Fatal(output.String())
	}
}
