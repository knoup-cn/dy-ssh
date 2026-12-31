//go:build windows

package main

import "os"

func killTerminalProcess(process *os.Process) {
	if process != nil {
		_ = process.Kill()
	}
}
