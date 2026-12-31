package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func captureTerminal(t *testing.T) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake executable")
	}
	dir := t.TempDir()
	record := filepath.Join(dir, "args")
	program := filepath.Join(dir, "terminal")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$SSH_TEST_RECORD\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSH_TEST_RECORD", record)
	return program, record
}

func readTerminalArgs(t *testing.T, record string) string {
	t.Helper()
	for i := 0; i < 100; i++ {
		if b, err := os.ReadFile(record); err == nil && len(b) > 0 {
			return string(b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("terminal arguments not recorded")
	return ""
}

func TestWindowsTerminalArguments(t *testing.T) {
	for _, tc := range []struct {
		name, program string
		args          []string
		want          string
	}{
		{"windows", "wsl.exe", []string{"--distribution", "My Distro"}, "new-tab\n--\nwsl.exe\n--distribution\nMy Distro\n"},
		{"wsl-ssh", "wsl.exe", []string{"--distribution", "Ubuntu", "--exec", "ssh", "-i", "/home/me/key with spaces", "--", "localhost"}, "new-tab\n--\nwsl.exe\n--distribution\nUbuntu\n--exec\nssh\n-i\n/home/me/key with spaces\n--\nlocalhost\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terminal, record := captureTerminal(t)
			lookup := func(name string) (string, error) {
				if name == "wt.exe" {
					return terminal, nil
				}
				return "", exec.ErrNotFound
			}
			if err := openWindowsTerminal(tc.program, tc.args, lookup); err != nil {
				t.Fatal(err)
			}
			if got := readTerminalArgs(t, record); got != tc.want {
				t.Fatalf("%q", got)
			}
		})
	}
}

func TestPowerShellFallback(t *testing.T) {
	terminal, record := captureTerminal(t)
	lookup := func(name string) (string, error) {
		if name == "powershell.exe" {
			return terminal, nil
		}
		return "", exec.ErrNotFound
	}
	args := []string{"--distribution", "My Distro", "--exec", "ssh", "-i", "/tmp/key 'with' ; $(touch bad)"}
	if err := openWindowsTerminal("wsl.exe", args, lookup); err != nil {
		t.Fatal(err)
	}
	got := readTerminalArgs(t, record)
	if !strings.Contains(got, "Start-Process") || !strings.Contains(got, encodedPowerShell("wsl.exe", args)) {
		t.Fatalf("%q", got)
	}
	b, err := base64.StdEncoding.DecodeString(encodedPowerShell("wsl.exe", args))
	if err != nil {
		t.Fatal(err)
	}
	// Reuse the UTF-16 decoder with a BOM, including non-ASCII and quotes.
	command := decodeWSL(append([]byte{0xff, 0xfe}, b...))
	if !strings.Contains(command, "'/tmp/key ''with'' ; $(touch bad)'") {
		t.Fatalf("%q", command)
	}
	if err := openWindowsTerminal("wsl.exe", nil, func(string) (string, error) { return "", exec.ErrNotFound }); err == nil {
		t.Fatal("missing terminals accepted")
	}
}
