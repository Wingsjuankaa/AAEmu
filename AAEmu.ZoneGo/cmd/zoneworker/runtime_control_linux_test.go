package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRuntimeCLIDiagnosticsFinalizeOnFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "profiles")
	command := exec.CommandContext(ctx, os.Args[0], "--lab-runtime-config", "/zonego-nonexistent-runtime-config", "--run-seconds", "0")
	command.Env = append(os.Environ(), "ZONEGO_TEST_CLI_ARGUMENTS=1", "AAEMU_ZONEGO_PROFILE_DIR="+dir)
	writer, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	output, err := command.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !bytes.Contains(output, []byte("no such file")) {
		t.Fatalf("unexpected startup failure: %v %s", err, output)
	}
	data, err := os.ReadFile(filepath.Join(dir, "memory.jsonl"))
	if err != nil || !bytes.Contains(data, []byte(`"phase":"final"`)) {
		t.Fatal("failure bypassed diagnostic finalization", err)
	}
	for _, name := range []string{"cpu.pb.gz", "heap.pb.gz"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Size() == 0 {
			t.Fatal("missing finalized profile", name, err)
		}
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("ZONEGO_TEST_CLI_ARGUMENTS") == "1" {
		main()
		return
	}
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

func TestRuntimeCLIDurationBounds(t *testing.T) {
	for _, scenario := range []struct {
		mode, seconds string
		exit          int
	}{
		{"--lab-runtime-config", "0", 1}, // accepted duration; missing file is the later failure
		{"--lab-runtime-config", "-1", 2},
		{"--lab-runtime-config", "3601", 2},
		{"--lab-world-config", "0", 2},
		{"--lab-actor-config", "0", 2},
	} {
		t.Run(scenario.mode+"/"+scenario.seconds, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, os.Args[0], scenario.mode, "/zonego-nonexistent-runtime-config", "--run-seconds", scenario.seconds)
			command.Env = append(os.Environ(), "ZONEGO_TEST_CLI_ARGUMENTS=1")
			writer, err := command.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Close() // Supply the same real inherited control pipe as the CLI host.
			output, err := command.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != scenario.exit {
				t.Fatalf("CLI exit %v: %s", err, output)
			}
			if scenario.exit == 1 && !bytes.Contains(output, []byte("no such file")) {
				t.Fatalf("zero duration rejected before opening config: %s", output)
			}
		})
	}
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
