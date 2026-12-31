package main

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

type Distribution struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Version int    `json:"version"`
	Default bool   `json:"default"`
}
type Environment struct {
	OS            string         `json:"os"`
	WSLVersion    int            `json:"wslVersion"`
	Distribution  string         `json:"distribution"`
	Distributions []Distribution `json:"distributions"`
	Warning       string         `json:"warning"`
}

func wslVersion(kernel string) int {
	k := strings.ToLower(kernel)
	if strings.Contains(k, "microsoft-standard") || strings.Contains(k, "wsl2") {
		return 2
	}
	if strings.Contains(k, "microsoft") {
		return 1
	}
	return 0
}
func decodeWSL(b []byte) string {
	if len(b) > 1 && (b[0] == 0xff && b[1] == 0xfe || b[1] == 0) {
		if b[0] == 0xff && b[1] == 0xfe {
			b = b[2:]
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			u = append(u, binary.LittleEndian.Uint16(b[i:]))
		}
		return string(utf16.Decode(u))
	}
	return string(b)
}
func parseWSL(s string) []Distribution {
	out := []Distribution{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		isDefault := strings.HasPrefix(line, "*")
		line = strings.TrimSpace(strings.TrimPrefix(line, "*"))
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		v, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil || v != 1 && v != 2 {
			continue
		}
		out = append(out, Distribution{Name: strings.Join(parts[:len(parts)-2], " "), State: parts[len(parts)-2], Version: v, Default: isDefault})
	}
	return out
}
func detectEnvironment(ctx context.Context) Environment {
	env := Environment{OS: runtime.GOOS, Distributions: []Distribution{}}
	if runtime.GOOS == "linux" {
		b, err := os.ReadFile("/proc/sys/kernel/osrelease")
		if err != nil {
			env.Warning = "无法读取本机 WSL 环境"
			return env
		}
		env.WSLVersion = wslVersion(string(b))
		env.Distribution = os.Getenv("WSL_DISTRO_NAME")
	}
	if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		b, err := exec.CommandContext(ctx, "wsl.exe", "--list", "--verbose").Output()
		if err != nil {
			env.Warning = "无法读取 WSL 发行版，请检查是否已安装 WSL"
		} else {
			env.Distributions = parseWSL(decodeWSL(b))
		}
	}
	return env
}
