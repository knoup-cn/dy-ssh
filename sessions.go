package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	pty "github.com/aymanbagabas/go-pty"
	"github.com/knoup-cn/dockyard/pkg/plugin"
	"github.com/knoup-cn/dockyard/pkg/pluginstore"
)

const maxSessions = 8

type terminalSession struct {
	id           string
	terminal     pty.Pty
	cmd          *pty.Cmd
	output       chan []byte
	stopped      chan struct{}
	waited       chan struct{}
	once         sync.Once
	terminalOnce sync.Once
	readMu       sync.Mutex
	writeMu      sync.Mutex
	controlMu    sync.Mutex
	lastRead     atomic.Int64
	exitCode     int
	exitError    string
}

type sessionManager struct {
	mu       sync.Mutex
	sessions map[string]*terminalSession
	closed   bool
	stop     chan struct{}
}

func newSessionManager() *sessionManager {
	m := &sessionManager{sessions: map[string]*terminalSession{}, stop: make(chan struct{})}
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-m.stop:
				return
			case now := <-ticker.C:
				m.mu.Lock()
				for id, s := range m.sessions {
					if now.Sub(time.Unix(0, s.lastRead.Load())) > 90*time.Second {
						delete(m.sessions, id)
						go s.close()
					}
				}
				m.mu.Unlock()
			}
		}
	}()
	return m
}

func validSize(cols, rows int) error {
	if cols < 2 || cols > 500 || rows < 1 || rows > 300 {
		return plugin.InvalidParamsf("终端尺寸无效")
	}
	return nil
}

func (m *sessionManager) start(program string, args []string, cols, rows int) (*terminalSession, error) {
	if err := validSize(cols, rows); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, fmt.Errorf("终端管理器已关闭")
	}
	if len(m.sessions) >= maxSessions {
		return nil, fmt.Errorf("最多打开 %d 个终端", maxSessions)
	}
	path, err := exec.LookPath(program)
	if err != nil {
		return nil, fmt.Errorf("找不到 %s：%w", program, err)
	}
	terminal, err := pty.New()
	if err != nil {
		return nil, fmt.Errorf("创建终端失败：%w", err)
	}
	if err := terminal.Resize(cols, rows); err != nil {
		terminal.Close()
		return nil, err
	}
	cmd := terminal.Command(path, args...)
	// TERM must override inherited values; do not inherit the plugin install directory.
	for _, value := range os.Environ() {
		if len(value) >= 5 && value[:5] == "TERM=" {
			continue
		}
		cmd.Env = append(cmd.Env, value)
	}
	cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		terminal.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		terminal.Close()
		return nil, fmt.Errorf("启动终端失败：%w", err)
	}
	// The parent's slave handle would otherwise keep Unix reads alive after exit.
	if unix, ok := terminal.(pty.UnixPty); ok {
		_ = unix.Slave().Close()
	}
	s := &terminalSession{id: hex.EncodeToString(raw), terminal: terminal, cmd: cmd, output: make(chan []byte, 16), stopped: make(chan struct{}), waited: make(chan struct{})}
	s.lastRead.Store(time.Now().UnixNano())
	m.sessions[s.id] = s
	go func() {
		defer close(s.output)
		buffer := make([]byte, 8192)
		for {
			n, err := terminal.Read(buffer)
			if n > 0 {
				chunk := append([]byte(nil), buffer[:n]...)
				select {
				case s.output <- chunk:
				case <-s.stopped:
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		s.exitCode = -1
		if cmd.ProcessState != nil {
			s.exitCode = cmd.ProcessState.ExitCode()
		}
		if err != nil && s.exitCode == -1 {
			s.exitError = err.Error()
		}
		close(s.waited)
		// ConPTY needs explicit closure after process exit; keep draining its
		// output concurrently so ClosePseudoConsole cannot block on a full pipe.
		if _, ok := terminal.(pty.ConPty); ok {
			s.closeTerminal()
		}
	}()
	return s, nil
}

func (s *terminalSession) closeTerminal() {
	s.terminalOnce.Do(func() {
		s.controlMu.Lock()
		defer s.controlMu.Unlock()
		_ = s.terminal.Close()
	})
}

func (s *terminalSession) close() {
	s.once.Do(func() {
		close(s.stopped)
		select {
		case <-s.waited:
		default:
			killTerminalProcess(s.cmd.Process)
		}
		s.closeTerminal()
	})
}

func (m *sessionManager) find(id string) (*terminalSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return nil, plugin.InvalidParamsf("终端会话不存在或已关闭")
	}
	s.lastRead.Store(time.Now().UnixNano())
	return s, nil
}

func (m *sessionManager) closeSession(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if s != nil {
		s.close()
	}
}

func (m *sessionManager) closeAll() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	close(m.stop)
	sessions := m.sessions
	m.sessions = map[string]*terminalSession{}
	m.mu.Unlock()
	for _, s := range sessions {
		s.close()
	}
}

type terminalRead struct {
	Data     []byte `json:"data"`
	Exited   bool   `json:"exited"`
	ExitCode int    `json:"exitCode"`
	Error    string `json:"error,omitempty"`
}

func (s *terminalSession) read(ctx context.Context) (terminalRead, error) {
	s.readMu.Lock()
	defer s.readMu.Unlock()
	timer := time.NewTimer(200 * time.Millisecond)
	defer timer.Stop()
	result := terminalRead{Data: []byte{}}
	select {
	case chunk, ok := <-s.output:
		if ok {
			result.Data = chunk
			for len(result.Data) <= 64*1024-8192 {
				select {
				case chunk, ok := <-s.output:
					if !ok {
						return result, nil
					}
					result.Data = append(result.Data, chunk...)
				default:
					return result, nil
				}
			}
		} else {
			select {
			case <-s.waited:
				result.Exited, result.ExitCode, result.Error = true, s.exitCode, s.exitError
			case <-ctx.Done():
				return result, ctx.Err()
			}
		}
	case <-timer.C:
	case <-ctx.Done():
		return result, ctx.Err()
	}
	return result, nil
}

func (m *sessionManager) attach(server *plugin.Server, store *pluginstore.Store[Connection]) {
	server.Handle("ssh.session.start", func(ctx context.Context, params json.RawMessage) (any, error) {
		var v struct {
			ID   string `json:"id"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if err := plugin.DecodeParams(params, &v); err != nil {
			return nil, err
		}
		c, err := findConnection(store, v.ID)
		if err != nil {
			return nil, err
		}
		program, args := "ssh", sshArgs(c)
		if c.Kind == "wsl" {
			program, args, err = wslCommand(detectEnvironment(ctx), c.Distribution)
			if err != nil {
				return nil, err
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s, err := m.start(program, args, v.Cols, v.Rows)
		if err != nil {
			return nil, err
		}
		return map[string]string{"session": s.id}, nil
	})
	for _, method := range []string{"read", "write", "resize", "close"} {
		operation := method
		server.Handle("ssh.session."+operation, func(ctx context.Context, params json.RawMessage) (any, error) {
			var v struct {
				Session string `json:"session"`
				Data    []byte `json:"data"`
				Cols    int    `json:"cols"`
				Rows    int    `json:"rows"`
			}
			if err := plugin.DecodeParams(params, &v); err != nil {
				return nil, err
			}
			if v.Session == "" {
				return nil, plugin.InvalidParamsf("缺少会话 ID")
			}
			if operation == "close" {
				m.closeSession(v.Session)
				return map[string]bool{"closed": true}, nil
			}
			s, err := m.find(v.Session)
			if err != nil {
				return nil, err
			}
			switch operation {
			case "read":
				return s.read(ctx)
			case "write":
				if len(v.Data) > 8192 {
					return nil, plugin.InvalidParamsf("单次输入过大")
				}
				s.writeMu.Lock()
				deadline := time.AfterFunc(5*time.Second, s.close)
				var n int
				n, err = s.terminal.Write(v.Data)
				deadline.Stop()
				if err == nil && n != len(v.Data) {
					err = io.ErrShortWrite
				}
				s.writeMu.Unlock()
			case "resize":
				if err = validSize(v.Cols, v.Rows); err != nil {
					return nil, err
				}
				s.controlMu.Lock()
				select {
				case <-s.stopped:
					err = fmt.Errorf("终端已关闭")
				default:
					err = s.terminal.Resize(v.Cols, v.Rows)
				}
				s.controlMu.Unlock()
			}
			if err != nil {
				return nil, err
			}
			return map[string]bool{"ok": true}, nil
		})
	}
}
