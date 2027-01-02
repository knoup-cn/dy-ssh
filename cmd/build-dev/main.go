// build-dev generates the executables used by Windows and WSL development hosts.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func main() {
	targets := []string{"linux", "windows"}
	if runtime.GOOS == "darwin" {
		targets = append(targets, "darwin")
	}
	for _, targetOS := range targets {
		output := "dockyard-ssh"
		if targetOS == "windows" {
			output += ".exe"
		}
		// On macOS, keep the native executable separate from the Linux binary.
		if runtime.GOOS == "darwin" && targetOS == "linux" {
			output += "-linux"
		}
		fmt.Printf("编译 %s/%s → %s\n", targetOS, runtime.GOARCH, output)
		cmd := exec.Command("go", "build", "-gcflags=all=-N -l", "-o", output, ".")
		for _, value := range os.Environ() {
			key, _, _ := strings.Cut(value, "=")
			switch strings.ToUpper(key) {
			case "GOOS", "GOARCH", "CGO_ENABLED":
				continue
			}
			cmd.Env = append(cmd.Env, value)
		}
		cmd.Env = append(cmd.Env, "GOOS="+targetOS, "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
