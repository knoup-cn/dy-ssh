// Package installation installs self-contained application ZIPs into a managed directory.
package installation

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/knoup-cn/dockyard/pkg/plugin"
)

const maxExtractedSize = 512 << 20
const maxFiles = 10000

type PackageTarget struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}
type Prepared struct {
	Manifest *plugin.Manifest
	Dir      string
}
type Installer struct {
	Root string
	mu   sync.Mutex
}

func (i *Installer) AppsDir() string { return filepath.Join(i.Root, "plugins") }
func (i *Installer) Prepare(filename string) (_ *Prepared, err error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return nil, fmt.Errorf("无法打开 ZIP：%w", err)
	}
	defer archive.Close()
	if len(archive.File) == 0 || len(archive.File) > maxFiles {
		return nil, errors.New("应用包文件数量无效")
	}
	if err = os.MkdirAll(filepath.Join(i.Root, ".staging"), 0700); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(filepath.Join(i.Root, ".staging"), "install-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(stage)
		}
	}()
	seen := map[string]bool{}
	var total uint64
	for _, file := range archive.File {
		name := file.Name
		if strings.ContainsAny(name, "\\\x00:") || path.IsAbs(name) || name == "" {
			return nil, fmt.Errorf("不安全的文件路径：%q", name)
		}
		for _, part := range strings.Split(name, "/") {
			if part == ".." {
				return nil, fmt.Errorf("不安全的文件路径：%q", name)
			}
		}
		clean := path.Clean(name)
		if clean == "." {
			continue
		}
		key := strings.ToLower(clean)
		if seen[key] {
			return nil, fmt.Errorf("重复文件路径：%s", name)
		}
		seen[key] = true
		mode := file.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !mode.IsDir()) {
			return nil, fmt.Errorf("不支持链接或特殊文件：%s", name)
		}
		if file.UncompressedSize64 > maxExtractedSize-total {
			return nil, errors.New("应用包解压后不能超过 512 MB")
		}
		total += file.UncompressedSize64
		dest := filepath.Join(stage, filepath.FromSlash(clean))
		if file.FileInfo().IsDir() {
			if err = os.MkdirAll(dest, 0700); err != nil {
				return nil, err
			}
			continue
		}
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return nil, err
		}
		source, openErr := file.Open()
		if openErr != nil {
			return nil, openErr
		}
		target, openErr := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600|mode.Perm()&0111)
		if openErr != nil {
			source.Close()
			return nil, openErr
		}
		n, copyErr := io.Copy(target, io.LimitReader(source, int64(file.UncompressedSize64)+1))
		closeErr := target.Close()
		source.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if uint64(n) != file.UncompressedSize64 {
			return nil, errors.New("ZIP 文件大小不匹配")
		}
	}
	appDir := stage
	if _, statErr := os.Stat(filepath.Join(stage, plugin.ManifestFileName)); statErr != nil {
		entries, readErr := os.ReadDir(stage)
		if readErr != nil {
			return nil, readErr
		}
		if len(entries) != 1 || !entries[0].IsDir() {
			return nil, errors.New("ZIP 根目录或唯一的子目录中必须包含 plugin.json")
		}
		appDir = filepath.Join(stage, entries[0].Name())
	}
	manifest, err := plugin.LoadManifest(filepath.Join(appDir, plugin.ManifestFileName))
	if err != nil {
		return nil, err
	}
	if _, statErr := os.Lstat(filepath.Join(i.AppsDir(), manifest.ID)); !errors.Is(statErr, os.ErrNotExist) {
		return nil, fmt.Errorf("应用 %s 已安装，请先卸载或使用其他 ID", manifest.Name)
	}
	targetFile := filepath.Join(appDir, "dockyard-package.json")
	if data, readErr := os.ReadFile(targetFile); readErr == nil {
		var target PackageTarget
		if err = json.Unmarshal(data, &target); err != nil {
			return nil, err
		}
		if target.OS != runtime.GOOS || target.Arch != runtime.GOARCH {
			return nil, fmt.Errorf("应用包适用于 %s/%s，当前系统为 %s/%s", target.OS, target.Arch, runtime.GOOS, runtime.GOARCH)
		}
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return nil, readErr
	}
	command := manifest.Runtime.Command
	if filepath.IsAbs(command) || strings.ContainsAny(command, "\\:") || !safeRelative(command) {
		return nil, errors.New("启动文件必须是应用包内的相对路径")
	}
	executable := filepath.Join(appDir, filepath.FromSlash(command))
	info, err := os.Stat(executable)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("应用包缺少启动文件；请携带可执行程序或运行时")
	}
	if runtime.GOOS != "windows" {
		if err = os.Chmod(executable, 0700); err != nil {
			return nil, err
		}
	}
	if err = validateExecutable(executable); err != nil {
		return nil, err
	}
	// Normalize the optional top-level folder so only application contents are committed.
	if appDir != stage {
		normalized, moveErr := os.MkdirTemp(filepath.Join(i.Root, ".staging"), "install-")
		if moveErr != nil {
			return nil, moveErr
		}
		os.Remove(normalized)
		if moveErr = os.Rename(appDir, normalized); moveErr != nil {
			return nil, moveErr
		}
		os.RemoveAll(stage)
		stage = normalized
	}
	return &Prepared{Manifest: manifest, Dir: stage}, nil
}
func safeRelative(value string) bool {
	if value == "" || path.IsAbs(value) {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return false
		}
	}
	return path.Clean(value) != "."
}
func (i *Installer) Commit(prepared *Prepared) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if prepared == nil || prepared.Manifest == nil {
		return "", errors.New("没有待安装的应用")
	}
	if filepath.Dir(prepared.Dir) != filepath.Join(i.Root, ".staging") {
		return "", errors.New("无效的安装临时目录")
	}
	if err := prepared.Manifest.Validate(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(i.AppsDir(), 0700); err != nil {
		return "", err
	}
	dest := filepath.Join(i.AppsDir(), prepared.Manifest.ID)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return "", errors.New("此应用已安装")
	}
	if err := os.Rename(prepared.Dir, dest); err != nil {
		return "", err
	}
	return dest, nil
}
func (i *Installer) Discard(prepared *Prepared) error {
	if prepared == nil {
		return nil
	}
	if filepath.Dir(prepared.Dir) != filepath.Join(i.Root, ".staging") {
		return errors.New("无效的安装临时目录")
	}
	return os.RemoveAll(prepared.Dir)
}
