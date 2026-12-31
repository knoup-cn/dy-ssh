// Package pluginstore provides a small thread-safe JSON list store for plugins.
package pluginstore

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var (
	// ErrNoDataDir 表示插件未获得宿主提供的持久数据目录。
	ErrNoDataDir = errors.New("DOCKYARD_PLUGIN_DATA_DIR is not set")
	// ErrNotFound 表示记录不存在。
	ErrNotFound = errors.New("pluginstore: record not found")
)

// Store 将同类型记录保存为插件数据目录下的 JSON 数组文件。
// 所有操作串行执行；写入使用同目录临时文件、Sync 与 Rename，文件权限为 0600。
type Store[T any] struct {
	dir  string
	name string
	idOf func(*T) string
	set  func(*T, string)
	mu   sync.Mutex
}

// New 创建存储。dir 通常来自 DOCKYARD_PLUGIN_DATA_DIR，filename 是目录内的文件名；
// idOf/set 用于读取和写入业务记录的 ID 字段。
func New[T any](dir, filename string, idOf func(*T) string, set func(*T, string)) *Store[T] {
	return &Store[T]{dir: dir, name: filename, idOf: idOf, set: set}
}

// List 返回全部记录；数据文件不存在时返回空切片。
func (s *Store[T]) List() ([]T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

// Find 按 ID 查找记录，不存在时返回 ErrNotFound。
func (s *Store[T]) Find(id string) (T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.read()
	if err != nil {
		var zero T
		return zero, err
	}
	for i := range items {
		if s.idOf(&items[i]) == id {
			return items[i], nil
		}
	}
	var zero T
	return zero, ErrNotFound
}

// Save 更新已有记录或新增记录。新增时生成 16 字节随机 ID；指定了不存在的 ID 时返回 ErrNotFound。
func (s *Store[T]) Save(item T) (T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.read()
	if err != nil {
		return item, err
	}
	id := s.idOf(&item)
	if id != "" {
		for i := range items {
			if s.idOf(&items[i]) == id {
				items[i] = item
				return item, s.write(items)
			}
		}
		return item, ErrNotFound
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return item, err
	}
	s.set(&item, hex.EncodeToString(raw))
	items = append(items, item)
	return item, s.write(items)
}

// Remove 按 ID 删除记录，不存在时返回 ErrNotFound。
func (s *Store[T]) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.read()
	if err != nil {
		return err
	}
	for i := range items {
		if s.idOf(&items[i]) == id {
			return s.write(append(items[:i], items[i+1:]...))
		}
	}
	return ErrNotFound
}

func (s *Store[T]) read() ([]T, error) {
	if s.dir == "" {
		return nil, ErrNoDataDir
	}
	b, err := os.ReadFile(filepath.Join(s.dir, s.name))
	if errors.Is(err, os.ErrNotExist) {
		return []T{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []T
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []T{}
	}
	return items, nil
}

func (s *Store[T]) write(items []T) error {
	if s.dir == "" {
		return ErrNoDataDir
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, "."+s.name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, s.name))
}
