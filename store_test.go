package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"github.com/knoup-cn/dockyard/pkg/plugin"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

func TestPersistenceAndConcurrentUpdates(t *testing.T) {
	dir := t.TempDir()
	s := newConnectionStore(dir)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := saveConnection(s, Connection{Name: "server", Host: "::1", User: "root"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	cs, err := newConnectionStore(dir).List()
	if err != nil || len(cs) != 16 {
		t.Fatalf("%v %d", err, len(cs))
	}
	c := cs[0]
	c.Favorite = true
	if _, err = saveConnection(s, c); err != nil {
		t.Fatal(err)
	}
	if err = removeConnection(s, c.ID); err != nil {
		t.Fatal(err)
	}
	cs, _ = s.List()
	if len(cs) != 15 {
		t.Fatal(len(cs))
	}
	stat, err := os.Stat(filepath.Join(dir, "connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	if stat.Mode().Perm() != 0600 {
		t.Fatal(stat.Mode())
	}
}
func TestInvalidConnections(t *testing.T) {
	for _, host := range []string{"-oProxyCommand=evil", "host;touch /tmp/bad", "user@host", "a\nb", "a$(id)", ""} {
		c := Connection{Name: "x", Host: host}
		if validate(&c) == nil {
			t.Errorf("accepted %q", host)
		}
	}
	c := Connection{Name: "x", Host: "localhost", Port: 65536}
	if validate(&c) == nil {
		t.Fatal("invalid port")
	}
}
func TestWSLDetection(t *testing.T) {
	for k, v := range map[string]int{"6.6.87.2-microsoft-standard-WSL2": 2, "4.4.0-19041-Microsoft": 1, "6.8.0-generic": 0} {
		if wslVersion(k) != v {
			t.Fatal(k)
		}
	}
	text := "  NAME STATE VERSION\r\n* Ubuntu Running 2\r\n  Debian Stopped 1\r\n  My Distro 已停止 2\r\n"
	b := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(text)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	ds := parseWSL(decodeWSL(b))
	if len(ds) != 3 || ds[0].Name != "Ubuntu" || !ds[0].Default || ds[2].Name != "My Distro" || ds[2].Version != 2 {
		t.Fatalf("%+v", ds)
	}
}
func TestCommandQuoting(t *testing.T) {
	cmd := shellCommand("ssh", []string{"-i", "/tmp/a'b $(id)", "--", "host"})
	if !strings.Contains(cmd, "'\"'\"'") {
		t.Fatal(cmd)
	}
	args := sshArgs(Connection{Host: "::1", Port: 22, User: "root"})
	if args[len(args)-2] != "--" || args[len(args)-1] != "::1" {
		t.Fatal(args)
	}
}

func TestManifest(t *testing.T) {
	if _, err := plugin.LoadManifest("plugin.json"); err != nil {
		t.Fatal(err)
	}
}

func TestShellCommandKeepsArgumentsLiteral(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell test")
	}
	value := "key 'with' $(printf bad); echo injected"
	output, err := exec.Command("/bin/sh", "-c", shellCommand("printf", []string{"%s", value})).Output()
	if err != nil || string(output) != value {
		t.Fatalf("%q %v", output, err)
	}
}
func TestTerminalReceivesArguments(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux terminal adapter")
	}
	dir := t.TempDir()
	record := filepath.Join(dir, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$SSH_TEST_RECORD\"\n"
	if err := os.WriteFile(filepath.Join(dir, "x-terminal-emulator"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SSH_TEST_RECORD", record)
	if err := openLinuxTerminal("ssh", []string{"-p", "22", "--", "localhost"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		b, err := os.ReadFile(record)
		if err == nil && len(b) > 0 {
			if string(b) != "-e\nssh\n-p\n22\n--\nlocalhost\n" {
				t.Fatalf("%q", b)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("terminal did not receive command")
}

func TestWSLSystemOwnedLifecycle(t *testing.T) {
	dir := t.TempDir()
	store := newConnectionStore(dir)
	env := Environment{OS: "windows", Distributions: []Distribution{{Name: "Ubuntu", Version: 2}, {Name: "Old", Version: 1}}}
	syncWSL := newWSLSynchronizer(store, func(context.Context) Environment { return env })
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := syncWSL(ctx); err != nil {
			t.Fatal(err)
		}
	}
	items, err := store.List()
	if err != nil || len(items) != 1 || items[0].Group != "WSL" {
		t.Fatalf("%+v %v", items, err)
	}
	c := items[0]
	if err := removeConnection(store, c.ID); err == nil {
		t.Fatal("manual WSL deletion accepted")
	}
	c.Favorite, c.Kind, c.Distribution, c.Group = true, "ssh", "changed", "changed"
	if _, err := saveConnection(store, c); err != nil {
		t.Fatal(err)
	}
	saved, _ := store.Find(c.ID)
	if !saved.Favorite || saved.Kind != "wsl" || saved.Distribution != "Ubuntu" || saved.Group != "WSL" {
		t.Fatalf("%+v", saved)
	}
	if _, err := saveConnection(store, Connection{Kind: "wsl", Name: "fake", Distribution: "fake"}); err == nil {
		t.Fatal("manual WSL creation accepted")
	}
	// A restart preserves IDs and favorites.
	syncWSL = newWSLSynchronizer(newConnectionStore(dir), func(context.Context) Environment { return env })
	if err := syncWSL(ctx); err != nil {
		t.Fatal(err)
	}
	saved, _ = store.Find(c.ID)
	if !saved.Favorite {
		t.Fatal("favorite lost")
	}
	if _, err := saveConnection(store, Connection{Name: "server", Host: "localhost"}); err != nil {
		t.Fatal(err)
	}
	env = Environment{OS: "windows", Warning: "enumeration failed"}
	if err := syncWSL(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Find(c.ID); err != nil {
		t.Fatal("failed detection removed WSL entry")
	}
	env = Environment{OS: "windows", Distributions: []Distribution{{Name: "Debian", Version: 2}}}
	if err := syncWSL(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Find(c.ID); err == nil {
		t.Fatal("uninstalled WSL entry retained")
	}
	items, _ = store.List()
	if len(items) != 2 {
		t.Fatalf("%+v", items)
	}
}

func TestWSLCommands(t *testing.T) {
	for _, tc := range []struct {
		env           Environment
		name, program string
		args          []string
	}{
		{Environment{OS: "windows", Distributions: []Distribution{{Name: "My Distro", Version: 2}}}, "My Distro", "wsl.exe", []string{"--distribution", "My Distro", "--cd", "~"}},
		{Environment{OS: "linux", WSLVersion: 2, Distribution: "Ubuntu"}, "Ubuntu", "/bin/bash", []string{"-l"}},
	} {
		program, args, err := wslCommand(tc.env, tc.name)
		if err != nil || program != tc.program || strings.Join(args, "|") != strings.Join(tc.args, "|") {
			t.Fatalf("%s %v %v", program, args, err)
		}
		if _, _, err := wslCommand(tc.env, "missing"); err == nil {
			t.Fatal("unknown distro accepted")
		}
	}
	if _, _, err := wslCommand(Environment{OS: "windows", Distributions: []Distribution{{Name: "Old", Version: 1}}}, "Old"); err == nil {
		t.Fatal("WSL1 accepted")
	}
}

func TestRemoveGroup(t *testing.T) {
	for _, deleteConnections := range []bool{false, true} {
		t.Run(fmt.Sprint(deleteConnections), func(t *testing.T) {
			dir := t.TempDir()
			s := newConnectionStore(dir)
			for _, c := range []Connection{
				{Name: "one", Host: "example.com", Group: "work", Favorite: true, Identity: "/key"},
				{Name: "two", Host: "other.example.com", Group: "work"},
				{Name: "other", Host: "example.com", Group: "other"},
				{Name: "ungrouped", Host: "example.com"},
				{Kind: "wsl", Name: "Ubuntu", Distribution: "Ubuntu", Group: "work"},
			} {
				if _, err := s.Save(c); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := removeGroup(s, "", deleteConnections); err == nil {
				t.Fatal("empty group accepted")
			}
			count, err := removeGroup(s, "work", deleteConnections)
			if err != nil || count != 2 {
				t.Fatalf("count=%d err=%v", count, err)
			}
			items, err := newConnectionStore(dir).List()
			want := 5
			if deleteConnections {
				want = 3
			}
			if err != nil || len(items) != want {
				t.Fatalf("items=%v err=%v", items, err)
			}
			for _, c := range items {
				switch c.Name {
				case "one":
					if deleteConnections || c.Group != "" || !c.Favorite || c.Identity != "/key" {
						t.Fatalf("connection changed: %+v", c)
					}
				case "two":
					if deleteConnections || c.Group != "" {
						t.Fatalf("connection changed: %+v", c)
					}
				case "Ubuntu":
					if c.Group != "work" {
						t.Fatal("system terminal changed")
					}
				case "other":
					if c.Group != "other" {
						t.Fatal("other group changed")
					}
				}
			}
			count, err = removeGroup(s, "work", deleteConnections)
			if err != nil || count != 0 {
				t.Fatalf("repeat count=%d err=%v", count, err)
			}
		})
	}
}
