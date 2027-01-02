package main

import (
	"context"
	"sync"

	"github.com/knoup-cn/dockyard/pkg/plugin"
	"github.com/knoup-cn/dockyard/pkg/pluginstore"
)

// Synchronize system-owned entries only after a successful detection.
func newWSLSynchronizer(connections *pluginstore.Store[Connection], detect func(context.Context) Environment) func(context.Context) error {
	var mu sync.Mutex
	return func(ctx context.Context) error {
		mu.Lock()
		defer mu.Unlock()
		env := detect(ctx)
		if env.Warning != "" {
			return nil
		}
		items, err := connections.List()
		if err != nil {
			return err
		}
		available := map[string]bool{}
		for _, d := range availableWSL(env) {
			available[d.Name] = true
		}
		for _, c := range items {
			if c.Kind != "wsl" {
				continue
			}
			if !available[c.Distribution] {
				if err := connections.Remove(c.ID); err != nil {
					return err
				}
			} else {
				delete(available, c.Distribution)
			}
		}
		for _, d := range availableWSL(env) {
			if !available[d.Name] {
				continue
			}
			c := Connection{Kind: "wsl", Name: d.Name, Distribution: d.Name, Group: "WSL"}
			if err := validate(&c); err != nil {
				return err
			}
			if _, err := connections.Save(c); err != nil {
				return err
			}
			delete(available, d.Name)
		}
		return nil
	}
}

func availableWSL(env Environment) []Distribution {
	var ds []Distribution
	for _, d := range env.Distributions {
		if d.Version == 2 {
			ds = append(ds, d)
		}
	}
	if env.OS == "linux" && env.WSLVersion == 2 && env.Distribution != "" {
		ds = append(ds, Distribution{Name: env.Distribution, Version: 2})
	}
	return ds
}

func wslCommand(env Environment, name string) (string, []string, error) {
	for _, d := range availableWSL(env) {
		if d.Name != name {
			continue
		}
		if env.OS == "windows" {
			return "wsl.exe", []string{"--distribution", name, "--cd", "~"}, nil
		}
		if env.OS == "linux" && name == env.Distribution {
			return "/bin/bash", []string{"-l"}, nil
		}
	}
	return "", nil, plugin.InvalidParamsf("未找到该 WSL2 发行版")
}
