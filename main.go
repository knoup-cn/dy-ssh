package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"runtime"

	"github.com/knoup-cn/dockyard/pkg/plugin"
	"github.com/knoup-cn/dockyard/pkg/uibridge"
)

//go:embed ui/dist
var assets embed.FS

func main() {
	log.SetOutput(os.Stderr)
	s := plugin.NewServer(os.Stdin, os.Stdout)
	store := newConnectionStore(os.Getenv("DOCKYARD_PLUGIN_DATA_DIR"))
	sessions := newSessionManager()
	defer sessions.closeAll()
	sessions.attach(s, store)
	synchronizeWSL := newWSLSynchronizer(store, detectEnvironment)
	s.Handle("ssh.list", func(ctx context.Context, p json.RawMessage) (any, error) {
		if err := synchronizeWSL(ctx); err != nil {
			return nil, err
		}
		items, err := store.List()
		if err == nil && runtime.GOOS == "windows" {
			items = append(items, powershellConnection())
		}
		return items, err
	})
	s.Handle("ssh.save", func(ctx context.Context, p json.RawMessage) (any, error) {
		var c Connection
		if err := plugin.DecodeParams(p, &c); err != nil {
			return nil, err
		}
		return saveConnection(store, c)
	})
	s.Handle("ssh.group.delete", func(ctx context.Context, p json.RawMessage) (any, error) {
		var v struct {
			Group             string `json:"group"`
			DeleteConnections bool   `json:"deleteConnections"`
		}
		if err := plugin.DecodeParams(p, &v); err != nil {
			return nil, err
		}
		count, err := removeGroup(store, v.Group, v.DeleteConnections)
		if err != nil {
			return nil, err
		}
		return map[string]int{"affected": count}, nil
	})
	s.Handle("ssh.test", func(ctx context.Context, p json.RawMessage) (any, error) {
		var c Connection
		if err := plugin.DecodeParams(p, &c); err != nil {
			return nil, err
		}
		return probeConnection(ctx, c)
	})
	s.Handle("ssh.delete", func(ctx context.Context, p json.RawMessage) (any, error) {
		var v struct {
			ID string `json:"id"`
		}
		if err := plugin.DecodeParams(p, &v); err != nil {
			return nil, err
		}
		if err := removeConnection(store, v.ID); err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, nil
	})
	for _, method := range []string{"ssh.command", "ssh.open"} {
		m := method
		s.Handle(m, func(ctx context.Context, p json.RawMessage) (any, error) {
			var v struct {
				ID string `json:"id"`
			}
			if err := plugin.DecodeParams(p, &v); err != nil {
				return nil, err
			}
			c, err := findConnection(store, v.ID)
			if err != nil {
				return nil, err
			}
			program, args, err := connectionCommand(ctx, c)
			if err != nil {
				return nil, err
			}
			if m == "ssh.open" {
				if err := openTerminal(program, args); err != nil {
					return nil, err
				}
			}
			return map[string]string{"command": shellCommand(program, args)}, nil
		})
	}
	s.Handle("ssh.environment", func(ctx context.Context, p json.RawMessage) (any, error) { return detectEnvironment(ctx), nil })
	s.Handle("ssh.openWSL", func(ctx context.Context, p json.RawMessage) (any, error) {
		var v struct {
			Name string `json:"name"`
		}
		if err := plugin.DecodeParams(p, &v); err != nil {
			return nil, err
		}
		program, args, err := wslCommand(detectEnvironment(ctx), v.Name)
		if err != nil {
			return nil, err
		}
		err = openTerminal(program, args)
		return map[string]bool{"opened": err == nil}, err
	})
	f, err := fs.Sub(assets, "ui/dist")
	if err != nil {
		log.Fatal(err)
	}
	if _, err = s.AttachUI(uibridge.WithBridge(f)); err != nil {
		log.Fatal(err)
	}
	if err = s.Serve(context.Background()); err != nil {
		log.Print(err)
	}
}
