package main

import (
	"fmt"
	"os"

	"github.com/knoup-cn/dockyard/pkg/installation"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "check-package:", err)
		os.Exit(1)
	}
}

func run() error {
	root, err := os.MkdirTemp("", "dockyard-ssh-install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	i := &installation.Installer{Root: root}
	p, err := i.Prepare(os.Args[1])
	if err != nil {
		return err
	}
	dir, err := i.Commit(p)
	if err != nil {
		return err
	}
	fmt.Println("Dockyard Prepare + Commit in temporary directory: PASS", dir)
	return nil
}
