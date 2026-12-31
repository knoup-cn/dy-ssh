//go:build !windows

package main

import (
	"os"
	"syscall"
)

func killTerminalProcess(process *os.Process) {
	if process != nil {
		_ = syscall.Kill(-process.Pid, syscall.SIGKILL)
		_ = process.Kill()
	}
}
