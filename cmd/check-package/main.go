package main

import (
	"fmt"
	"github.com/knoup-cn/dockyard/pkg/installation"
	"os"
)

func main() {
	root, err := os.MkdirTemp("", "dockyard-ssh-install-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(root)
	i := &installation.Installer{Root: root}
	p, err := i.Prepare(os.Args[1])
	if err != nil {
		panic(err)
	}
	dir, err := i.Commit(p)
	if err != nil {
		panic(err)
	}
	fmt.Println("Dockyard Prepare + Commit in temporary directory: PASS", dir)
}
