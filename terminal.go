package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

func sshArgs(c Connection) []string {
	args := []string{"-p", strconv.Itoa(c.Port)}
	if c.Identity != "" {
		p := c.Identity
		if strings.HasPrefix(p, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				p = filepath.Join(home, p[2:])
			}
		}
		args = append(args, "-i", p)
	}
	if c.User != "" {
		args = append(args, "-l", c.User)
	}
	return append(args, "--", c.Host)
}
func quote(s string) string {
	if runtime.GOOS == "windows" {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
func shellCommand(program string, args []string) string {
	parts := []string{quote(program)}
	for _, arg := range args {
		parts = append(parts, quote(arg))
	}
	command := strings.Join(parts, " ")
	if runtime.GOOS == "windows" {
		return "& " + command
	}
	return command
}
func launch(program string, args ...string) error {
	cmd := exec.Command(program, args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
func openTerminal(program string, args []string) error {
	switch runtime.GOOS {
	case "windows":
		return openWindowsTerminal(program, args, exec.LookPath)
	case "darwin":
		command := shellCommand(program, args)
		script := "tell application \"Terminal\"\nactivate\ndo script " + strconv.Quote(command) + "\nend tell"
		return launch("osascript", "-e", script)
	default:
		// Keep Linux commands and paths inside their original WSL distribution.
		if runtime.GOOS == "linux" {
			env := detectEnvironment(context.Background())
			if env.WSLVersion == 2 && env.Distribution != "" {
				wslArgs := []string{"--distribution", env.Distribution, "--cd", "~"}
				if current, err := user.Current(); err == nil {
					wslArgs = append(wslArgs, "--user", current.Username)
				}
				wslArgs = append(wslArgs, "--exec", program)
				if err := openWindowsTerminal("wsl.exe", append(wslArgs, args...), findWindowsTerminal); err == nil {
					return nil
				} else {
					// WSLg terminals remain usable when Windows interop is unavailable.
					if linuxErr := openLinuxTerminal(program, args); linuxErr == nil {
						return nil
					}
					return fmt.Errorf("无法打开 WSL 终端：%w；请检查 Windows 互操作或安装 Linux 图形终端", err)
				}
			}
		}
		return openLinuxTerminal(program, args)
	}
}

func openLinuxTerminal(program string, args []string) error {
	candidates := []struct {
		program string
		prefix  []string
	}{{"x-terminal-emulator", []string{"-e"}}, {"gnome-terminal", []string{"--"}}, {"konsole", []string{"-e"}}, {"xfce4-terminal", []string{"--execute"}}, {"xterm", []string{"-e"}}}
	for _, c := range candidates {
		if _, err := exec.LookPath(c.program); err == nil {
			return launch(c.program, append(append(c.prefix, program), args...)...)
		}
	}
	return fmt.Errorf("未找到系统终端，请使用“复制命令”，或安装 x-terminal-emulator / gnome-terminal / konsole")
}

// Resolve Windows tools even when WSL's appendWindowsPath is disabled.
func findWindowsTerminal(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	var pattern string
	switch name {
	case "wt.exe":
		pattern = "/mnt/*/Users/*/AppData/Local/Microsoft/WindowsApps/wt.exe"
	case "powershell.exe":
		pattern = "/mnt/*/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"
	default:
		return "", exec.ErrNotFound
	}
	paths, _ := filepath.Glob(pattern)
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", exec.ErrNotFound
}

func powershellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func encodedPowerShell(program string, args []string) string {
	parts := []string{"&", powershellQuote(program)}
	for _, arg := range args {
		parts = append(parts, powershellQuote(arg))
	}
	var bytes []byte
	for _, unit := range utf16.Encode([]rune(strings.Join(parts, " "))) {
		bytes = binary.LittleEndian.AppendUint16(bytes, unit)
	}
	return base64.StdEncoding.EncodeToString(bytes)
}

func openWindowsTerminal(program string, args []string, lookup func(string) (string, error)) error {
	if terminal, err := lookup("wt.exe"); err == nil {
		terminalArgs := []string{"new-tab", "--", program}
		for _, arg := range args {
			// Windows Terminal treats semicolons as tab separators, even
			// inside an argument. Escape them before its command parser.
			terminalArgs = append(terminalArgs, strings.ReplaceAll(arg, ";", "\\;"))
		}
		if err := launch(terminal, terminalArgs...); err == nil {
			return nil
		}
	}
	powershell, err := lookup("powershell.exe")
	if err != nil {
		return fmt.Errorf("未找到 Windows Terminal 或 PowerShell")
	}
	// Start a separate visible console, rather than attaching PowerShell to
	// the plugin's stdio pipes. Encoding preserves spaces and shell metacharacters.
	script := "Start-Process -FilePath 'powershell.exe' -ArgumentList '-NoLogo','-NoProfile','-NoExit','-EncodedCommand'," + powershellQuote(encodedPowerShell(program, args)) + " -ErrorAction Stop"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("启动 PowerShell 失败：%w：%s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
