package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProbeUsesDraftAndReportsAuthentication(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake SSH")
	}
	dir := t.TempDir()
	record := filepath.Join(dir, "args")
	t.Setenv("PATH", dir)
	t.Setenv("PROBE_RECORD", record)
	program := filepath.Join(dir, "ssh")
	for _, tc := range []struct {
		body    string
		success bool
		message string
	}{
		{"exit 0", true, "连接和认证成功"},
		{"echo 'Permission denied' >&2; exit 255", false, "密码登录"},
		{"echo 'Host key verification failed' >&2; exit 255", false, "主机指纹"},
	} {
		if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$PROBE_RECORD\"\n"+tc.body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		result, err := probeConnection(context.Background(), Connection{Host: "draft.example", Port: 2222, User: "root", Identity: "/tmp/key with spaces"})
		if err != nil || result.Success != tc.success || !strings.Contains(result.Message, tc.message) {
			t.Fatalf("%+v %v", result, err)
		}
		args, _ := os.ReadFile(record)
		for _, expected := range []string{"BatchMode=yes", "StrictHostKeyChecking=yes", "2222", "/tmp/key with spaces", "draft.example", "exit 0"} {
			if !strings.Contains(string(args), expected) {
				t.Fatalf("%q", args)
			}
		}
	}
	if _, err := probeConnection(context.Background(), Connection{Host: "-bad"}); err == nil {
		t.Fatal("invalid host accepted")
	}
}
