package main

import (
	"context"
	"os/exec"
	"runtime"

	"github.com/knoup-cn/dockyard/pkg/plugin"
)

const powershellID = "local-powershell"

func powershellConnection() Connection {
	return Connection{ID: powershellID, Kind: "powershell", Name: "PowerShell", Group: "本地"}
}

func connectionCommand(ctx context.Context, c Connection) (string, []string, error) {
	if c.Kind == "wsl" {
		return wslCommand(detectEnvironment(ctx), c.Distribution)
	}
	if c.Kind == "powershell" {
		if runtime.GOOS != "windows" {
			return "", nil, plugin.InvalidParamsf("PowerShell 仅在 Windows 宿主可用")
		}
		program := "powershell.exe"
		if path, err := exec.LookPath("pwsh.exe"); err == nil {
			program = path
		}
		return program, []string{"-NoLogo", "-NoExit", "-Command", "Set-Location -LiteralPath $HOME"}, nil
	}
	return "ssh", sshArgs(c), nil
}
