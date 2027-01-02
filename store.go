package main

import (
	"errors"
	"runtime"
	"strings"

	"github.com/knoup-cn/dockyard/pkg/plugin"
	"github.com/knoup-cn/dockyard/pkg/pluginstore"
)

type Connection struct {
	Kind         string `json:"kind,omitempty"`
	Distribution string `json:"distribution,omitempty"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	User         string `json:"user"`
	Identity     string `json:"identity"`
	Group        string `json:"group"`
	Favorite     bool   `json:"favorite"`
}

func validate(c *Connection) error {
	c.Name = strings.TrimSpace(c.Name)
	c.Host = strings.TrimSpace(c.Host)
	c.User = strings.TrimSpace(c.User)
	c.Group = strings.TrimSpace(c.Group)
	if c.Kind == "wsl" {
		if c.Name == "" || len(c.Name) > 128 || c.Distribution == "" || len(c.Distribution) > 253 || strings.HasPrefix(c.Distribution, "-") || strings.ContainsAny(c.Distribution, "\x00\r\n") {
			return plugin.InvalidParamsf("WSL 连接需要有效名称和发行版")
		}
		c.Host, c.User, c.Identity, c.Port = "", "", "", 0
		return nil
	}
	if c.Kind != "" && c.Kind != "ssh" {
		return plugin.InvalidParamsf("未知连接类型")
	}
	if c.Port == 0 {
		c.Port = 22
	}
	if c.Name == "" || len(c.Name) > 128 || c.Host == "" || len(c.Host) > 253 || c.Port < 1 || c.Port > 65535 {
		return plugin.InvalidParamsf("请填写名称、有效主机和 1–65535 端口")
	}
	if strings.HasPrefix(c.Host, "-") || strings.ContainsAny(c.Host, " \t\r\n\x00/@'\"`$;&|<>()\\") {
		return plugin.InvalidParamsf("主机名格式错误")
	}
	if c.User != "" {
		for _, r := range c.User {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.-", r)) {
				return plugin.InvalidParamsf("用户名格式错误")
			}
		}
		if strings.HasPrefix(c.User, "-") {
			return plugin.InvalidParamsf("用户名不能以 - 开头")
		}
	}
	if strings.ContainsAny(c.Identity, "\x00\r\n") {
		return plugin.InvalidParamsf("密钥路径格式错误")
	}
	return nil
}

func newConnectionStore(dir string) *pluginstore.Store[Connection] {
	return pluginstore.New(dir, "connections.json",
		func(c *Connection) string { return c.ID },
		func(c *Connection, id string) { c.ID = id })
}

func mapStoreError(err error) error {
	if errors.Is(err, pluginstore.ErrNotFound) {
		return plugin.InvalidParamsf("连接不存在")
	}
	return err
}

func saveConnection(store *pluginstore.Store[Connection], c Connection) (Connection, error) {
	if c.ID == powershellID || c.Kind == "powershell" {
		return c, plugin.InvalidParamsf("本地终端由系统管理")
	}
	if c.ID != "" {
		existing, err := findConnection(store, c.ID)
		if err != nil {
			return c, err
		}
		if existing.Kind == "wsl" {
			existing.Favorite = c.Favorite
			return store.Save(existing)
		}
	}
	if c.Kind == "wsl" {
		return c, plugin.InvalidParamsf("WSL 连接由系统自动管理")
	}
	if err := validate(&c); err != nil {
		return c, err
	}
	saved, err := store.Save(c)
	return saved, mapStoreError(err)
}

func removeConnection(store *pluginstore.Store[Connection], id string) error {
	c, err := findConnection(store, id)
	if err != nil {
		return err
	}
	if c.Kind == "wsl" || c.Kind == "powershell" {
		return plugin.InvalidParamsf("WSL 连接不能手动删除，请在系统中移除发行版后刷新")
	}
	return mapStoreError(store.Remove(id))
}

func findConnection(store *pluginstore.Store[Connection], id string) (Connection, error) {
	if id == powershellID && runtime.GOOS == "windows" {
		return powershellConnection(), nil
	}
	c, err := store.Find(id)
	return c, mapStoreError(err)
}

// removeGroup preserves system-managed terminals and only changes matching SSH connections.
func removeGroup(store *pluginstore.Store[Connection], group string, deleteConnections bool) (int, error) {
	if strings.TrimSpace(group) == "" {
		return 0, plugin.InvalidParamsf("请选择有效分组")
	}
	items, err := store.List()
	if err != nil {
		return 0, err
	}
	count := 0
	for _, c := range items {
		if c.Group != group || (c.Kind != "" && c.Kind != "ssh") {
			continue
		}
		if deleteConnections {
			err = store.Remove(c.ID)
		} else {
			c.Group = ""
			_, err = store.Save(c)
		}
		if err != nil {
			return count, mapStoreError(err)
		}
		count++
	}
	return count, nil
}
