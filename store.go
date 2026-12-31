package main

import (
	"errors"
	"strings"

	"github.com/knoup-cn/dockyard/pkg/plugin"
	"github.com/knoup-cn/dockyard/pkg/pluginstore"
)

type Connection struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Identity string `json:"identity"`
	Group    string `json:"group"`
	Favorite bool   `json:"favorite"`
}

func validate(c *Connection) error {
	c.Name = strings.TrimSpace(c.Name)
	c.Host = strings.TrimSpace(c.Host)
	c.User = strings.TrimSpace(c.User)
	c.Group = strings.TrimSpace(c.Group)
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
	if err := validate(&c); err != nil {
		return c, err
	}
	saved, err := store.Save(c)
	return saved, mapStoreError(err)
}

func removeConnection(store *pluginstore.Store[Connection], id string) error {
	return mapStoreError(store.Remove(id))
}

func findConnection(store *pluginstore.Store[Connection], id string) (Connection, error) {
	c, err := store.Find(id)
	return c, mapStoreError(err)
}
