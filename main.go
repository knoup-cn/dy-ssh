package main

import (
	"context"
	"embed"
	"encoding/json"
	"github.com/knoup-cn/dockyard/pkg/plugin"
	"github.com/knoup-cn/dockyard/pkg/uibridge"
	"io/fs"
	"log"
	"os"
)

//go:embed ui/dist
var assets embed.FS

func main() {
	log.SetOutput(os.Stderr)
	s := plugin.NewServer(os.Stdin, os.Stdout)
	store := &Store{dir: os.Getenv("DOCKYARD_PLUGIN_DATA_DIR")}
	s.Handle("ssh.list", func(ctx context.Context, p json.RawMessage) (any, error) { return store.list() })
	s.Handle("ssh.save", func(ctx context.Context, p json.RawMessage) (any, error) {
		var c Connection
		if err := decode(p, &c); err != nil {
			return nil, err
		}
		return store.save(c)
	})
	s.Handle("ssh.delete", func(ctx context.Context, p json.RawMessage) (any, error) {
		var v struct {
			ID string `json:"id"`
		}
		if err := decode(p, &v); err != nil {
			return nil, err
		}
		return store.remove(v.ID)
	})
	for _, method := range []string{"ssh.command", "ssh.open"} {
		m := method
		s.Handle(m, func(ctx context.Context, p json.RawMessage) (any, error) {
			var v struct {
				ID string `json:"id"`
			}
			if err := decode(p, &v); err != nil {
				return nil, err
			}
			c, err := store.find(v.ID)
			if err != nil {
				return nil, err
			}
			args := sshArgs(c)
			if m == "ssh.open" {
				if err := openTerminal("ssh", args); err != nil {
					return nil, err
				}
			}
			return map[string]string{"command": shellCommand("ssh", args)}, nil
		})
	}
	s.Handle("ssh.environment", func(ctx context.Context, p json.RawMessage) (any, error) { return detectEnvironment(ctx), nil })
	s.Handle("ssh.openWSL", func(ctx context.Context, p json.RawMessage) (any, error) {
		var v struct {
			Name string `json:"name"`
		}
		if err := decode(p, &v); err != nil {
			return nil, err
		}
		env := detectEnvironment(ctx)
		for _, d := range env.Distributions {
			if d.Name == v.Name && d.Version == 2 {
				err := openTerminal("wsl.exe", []string{"--distribution", d.Name})
				return map[string]bool{"opened": err == nil}, err
			}
		}
		return nil, plugin.InvalidParamsf("未找到该 WSL2 发行版")
	})
	f, err := fs.Sub(assets, "ui/dist")
	if err != nil {
		log.Fatal(err)
	}
	if _, err = s.AttachUI(uibridge.WithBridge(f)); err != nil {
		log.Fatal(err)
	}
	if err = s.Serve(context.Background()); err != nil {
		log.Fatal(err)
	}
}
func decode(p json.RawMessage, v any) error {
	if len(p) == 0 || string(p) == "null" {
		return plugin.InvalidParamsf("参数必须为对象")
	}
	if err := json.Unmarshal(p, v); err != nil {
		return plugin.InvalidParamsf("参数格式错误: %v", err)
	}
	return nil
}
