package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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
		if _, err := exec.LookPath("wt.exe"); err == nil {
			return launch("wt.exe", append([]string{"new-tab", program}, args...)...)
		}
		// OpenSSH 的参数来自校验后的字段，PowerShell 仅作终端启动器。
		command := shellCommand(program, args)
		return launch("powershell.exe", "-NoExit", "-Command", command)
	case "darwin":
		command := shellCommand(program, args)
		script := "tell application \"Terminal\"\nactivate\ndo script " + strconv.Quote(command) + "\nend tell"
		return launch("osascript", "-e", script)
	default:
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
}
