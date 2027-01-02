package main

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/knoup-cn/dockyard/pkg/plugin"
)

type probeResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

func probeConnection(ctx context.Context, c Connection) (probeResult, error) {
	if c.Name == "" {
		c.Name = "连接测试"
	}
	if err := validate(&c); err != nil {
		return probeResult{}, err
	}
	if c.Kind == "wsl" {
		return probeResult{}, plugin.InvalidParamsf("仅支持测试 SSH 连接")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-o", "ConnectionAttempts=1", "-o", "StrictHostKeyChecking=yes", "-o", "ClearAllForwardings=yes", "-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "RemoteCommand=none", "-T"}
	args = append(args, sshArgs(c)...)
	args = append(args, "exit 0")
	cmd := exec.CommandContext(ctx, "ssh", args...)
	output := &probeOutput{}
	cmd.Stderr = output
	err := cmd.Run()
	if ctx.Err() != nil {
		return probeResult{Message: "连接测试超时或已取消"}, nil
	}
	if err == nil {
		return probeResult{Success: true, Message: "连接和认证成功"}, nil
	}
	message := strings.TrimSpace(output.String())
	switch {
	case strings.Contains(message, "Host key verification failed"):
		message = "主机指纹未确认或已变更，请在终端连接并核对指纹"
	case strings.Contains(message, "Permission denied"):
		message = "未通过非交互认证；密码登录或私钥解锁请在终端完成"
	case message == "":
		message = err.Error()
	}
	return probeResult{Message: message}, nil
}

// Keep diagnostic output bounded even for custom SSH configurations.
type probeOutput struct{ bytes.Buffer }

func (b *probeOutput) Write(p []byte) (int, error) {
	n := len(p)
	remaining := 8192 - b.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}
