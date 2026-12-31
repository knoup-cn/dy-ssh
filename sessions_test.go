package main

import (
	"bytes"
	"context"
	"runtime"
	"testing"
	"time"
)

func readUntil(t *testing.T, s *terminalSession, token []byte) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var data []byte
	for !bytes.Contains(data, token) {
		r, err := s.read(ctx)
		if err != nil {
			t.Fatalf("read: %v (%q)", err, data)
		}
		data = append(data, r.Data...)
		if r.Exited {
			t.Fatalf("exited before %q (%q)", token, data)
		}
	}
	return data
}

func TestTerminalInteractiveBytesAndResize(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixture")
	}
	m := newSessionManager()
	defer m.closeAll()
	s, err := m.start("/bin/sh", []string{"-c", "stty -echo; printf 'READY\\n'; read line; stty size; printf 'ANSWER:%s\\n' \"$line\"; exit 7"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	readUntil(t, s, []byte("READY"))
	if err := s.terminal.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := s.terminal.Write([]byte("中文 'literal'\n")); err != nil {
		t.Fatal(err)
	}
	data := readUntil(t, s, []byte("ANSWER:"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		r, err := s.read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, r.Data...)
		if r.Exited {
			if r.ExitCode != 7 {
				t.Fatalf("%+v", r)
			}
			break
		}
	}
	if !bytes.Contains(data, []byte("30 100")) || !bytes.Contains(data, []byte("ANSWER:中文 'literal'")) {
		t.Fatalf("%q", data)
	}
	m.closeSession(s.id)
	m.closeSession(s.id)
	if _, err := m.find(s.id); err == nil {
		t.Fatal("closed session retained")
	}
}

func TestTerminalOutputBackpressureAndCleanup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixture")
	}
	m := newSessionManager()
	defer m.closeAll()
	// Raw mode keeps bytes unchanged; produce more than the bounded queue.
	s, err := m.start("/bin/sh", []string{"-c", "stty raw -echo; head -c 1048576 /dev/zero"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	count := 0
	for {
		r, err := s.read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Data) > 64*1024 {
			t.Fatalf("oversized output: %d", len(r.Data))
		}
		if bytes.Count(r.Data, []byte{0}) != len(r.Data) {
			t.Fatal("output bytes changed")
		}
		count += len(r.Data)
		if r.Exited {
			break
		}
	}
	if count != 1048576 {
		t.Fatalf("lost output: %d", count)
	}
	m.closeSession(s.id)
	// Closing a process blocked behind a full output queue must complete.
	s, err = m.start("/bin/sh", []string{"-c", "stty raw -echo; cat /dev/zero"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	m.closeAll()
	select {
	case <-s.waited:
	case <-time.After(5 * time.Second):
		t.Fatal("process survived cleanup")
	}
}

func TestTerminalValidationAndReadCancellation(t *testing.T) {
	m := newSessionManager()
	defer m.closeAll()
	if _, err := m.start("nonexistent", nil, 0, 24); err == nil {
		t.Fatal("invalid size accepted")
	}
	if _, err := m.find("missing"); err == nil {
		t.Fatal("unknown session accepted")
	}
	if runtime.GOOS == "windows" {
		return
	}
	s, err := m.start("/bin/sh", []string{"-c", "sleep 10"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.read(ctx); err == nil {
		t.Fatal("canceled read accepted")
	}
	m.closeSession(s.id)
	select {
	case <-s.waited:
	case <-time.After(5 * time.Second):
		t.Fatal("process not reaped")
	}
}
