# SSH 连接 · Dockyard 插件

最小版独立应用：打开页面直接展示本机保存的 SSH 连接，提供新建、编辑、删除、搜索、分组和收藏。点击连接，在系统终端中运行 OpenSSH；也可通过宿主剪贴板复制命令。密码输入和主机指纹确认由 OpenSSH 在终端中完成，插件仅保存连接参数与私钥路径。

遵循 [Dockyard plugin skill](https://github.com/knoup-cn/dockyard/blob/main/skills/dockyard-plugin/SKILL.md)。业务与 UI 资源通过宿主 stdio JSON-RPC 提供，不启动产品 HTTP 服务，不修改宿主。

## 技术选择

- Go 后端：使用 Dockyard 的 `pkg/plugin`、`pkg/pluginstore` 和 `pkg/uibridge`，复用并发、取消、参数解码、持久化、资源路径校验和原版桥接。编译后是一个包含 UI 的可执行文件，运行插件无需 Go 或 Node。
- React 19 + TypeScript + Vite：与 Dockyard 前端一致；Lucide 图标、Radix Dialog 和宿主相同的浅色设计参数。页面采用紧凑的连接列表、搜索、收藏与分组这些常见 SSH 客户端交互。
- CSS 使用 Dockyard 相同的颜色、字体、间距和圆角。首版直接使用 CSS，减少引入 Tailwind 配置的工作。
- 当前宿主的 iframe 为不透明 origin，资源代理不设置 CORS 头。Vite 输出单个 IIFE 普通脚本，避免 ES module / crossorigin 资源被阻止。UI 保留官方 bridge 的来源、协议和 token 检查。

首版采用系统终端，支持 OpenSSH 原有 Agent、密码、默认密钥和主机指纹确认。页面内终端、SFTP、隧道及连接配置导入留待后续扩展。

## WSL2

- Dockyard 在 Linux / WSL 内运行：根据 `/proc/sys/kernel/osrelease` 区分普通 Linux、WSL1、WSL2，显示 `WSL_DISTRO_NAME`。在本环境实测显示 `WSL2 · Ubuntu`。
- Dockyard 在 Windows 运行：调用 `wsl.exe --list --verbose`，兼容 UTF-16 LE、默认发行版标记、中文状态和带空格的发行版名称；只为版本 2 展示“打开终端”。查询超时为 5 秒。
- Windows 优先用 Windows Terminal，缺失时用 PowerShell；macOS 使用 Terminal；Linux 使用 x-terminal-emulator、GNOME Terminal、Konsole、XFCE Terminal 或 xterm。WSL 内需可用的 Linux 图形终端（例如 WSLg）；缺失时页面提示复制命令。

## 开发和打包

需要 Go 1.24+、Node 22+、Python 3。Dockyard SDK 固定为 `v0.3.0`，随源码存放在 `vendor/`，默认构建无需相邻 Dockyard 目录。安装 ZIP 不依赖源码或本机 SDK。

```bash
cd ui
npm ci
npm run build
cd ..
go test -race ./...
go vet ./...
python3 scripts/smoke.py
python3 scripts/package.py
```

`scripts/package.py` 默认交叉编译 Linux、Windows、macOS 的 amd64 / arm64 共六个安装包，生成 `dist/SHA256SUMS` 并清理旧 ZIP；只生成单个平台时传 `--os` 和 `--arch`，例如 `python3 scripts/package.py --os linux --arch amd64`。ZIP 根目录只有清单、平台声明和内嵌 UI 的启动程序；Windows 清单自动改用 `.exe`。每次修改 UI 后须重新构建，再生成 ZIP。

在 Dockyard 首页点击“安装应用”，选择 `dist/ssh-0.1.0-<os>-<arch>.zip`。宿主在 WSL 中运行时选择 Linux 包。安装后打开“SSH 连接”，在首次业务调用时按宿主提示授权文件、进程和网络访问。

本地开发预览使用实际插件进程和隔离 iframe：

```bash
python3 scripts/preview.py
# http://127.0.0.1:4173
```

预览使用临时数据目录，退出后删除数据；为了便于 UI 检查，预览禁止外部终端启动，剪贴板和文件选择仅作空响应。生产环境使用真实宿主桥接。

使用宿主安装器在临时目录验证本平台 ZIP，不影响日常 Dockyard 目录：

```bash
go run ./cmd/check-package dist/ssh-0.1.0-linux-amd64.zip
```

## GitHub CI：打标签生成安装包

[Build plugin 工作流](.github/workflows/build.yml) 在推送到 `main`、提交 Pull Request，以及推送 `v*` 标签时自动运行。每个插件必须提供此 CI 和标签发布流程。发布前同步更新 `plugin.json` 与 `ui/package.json` 的版本，推送代码后再推送对应标签；当前版本的命令：

```bash
git tag v0.1.0
git push origin v0.1.0
```

推送标签后，GitHub Actions 先核对标签与 `plugin.json` 的版本一致，再自动构建 UI，并生成 Linux、Windows、macOS 的 amd64 / arm64 共六个安装包；Linux amd64 任务还会执行 Go 测试、静态检查、真实进程协议测试和临时安装验证。

六个平台全部构建成功后，CI 自动创建对应标签的稳定 [GitHub Release](https://github.com/knoup-cn/dy-ssh/releases)，并上传六个安装包和 `SHA256SUMS`，可直接下载对应 ZIP 交给 Dockyard 安装。

构建完成后，进入仓库 **Actions → Build plugin → 对应标签的运行记录 → Artifacts**，下载对应平台的 `ssh-<os>-<arch>` 产物。解压下载的 artifact ZIP 后，得到可交给 Dockyard 安装的 `ssh-0.1.0-<os>-<arch>.zip`。

打包文件名从 `plugin.json` 的 id 和版本生成，后续版本沿用同一 CI，不需要修改工作流中的版本路径。

## 发布后同步 Dockyard-hub

推送插件源码后必须同步核对 [knoup-cn/Dockyard-hub](https://github.com/knoup-cn/Dockyard-hub)。新增插件或发布新版本时，等待标签 CI、稳定 Release 和安装包可用，再新增或更新 hub 的 `dockyard-source.json`：`id` 为 `ssh`，`repository` 为 `knoup-cn/dy-ssh`，`tag` 指向实际发布的版本。同时更新 hub README 的应用列表，并验证目录能解析到该 Release 的平台安装包。

完成源码推送、标签 CI、Release 发布和 hub 更新才算完成发布交付。Hub 同步由发布者执行；当前插件工作流负责本仓库的构建和 Release 发布。

## 持久化与 RPC

连接存放在 `DOCKYARD_PLUGIN_DATA_DIR/connections.json`，由 SDK 的 `pkg/pluginstore` 负责互斥锁、`0600` 权限、同目录临时文件 `Sync` + `Rename` 原子提交和 ID 生成。缺少宿主数据目录会返回明确错误，不写入安装目录。

| 方法 | 参数 / 行为 |
| --- | --- |
| `ssh.list` | 无参数，返回连接数组 |
| `ssh.save` | 完整连接对象；无 id 时新增，已有 id 时编辑 |
| `ssh.delete` | `{id}`，删除指定连接 |
| `ssh.command` | `{id}`，返回 `{command}`；Windows 命令适用于 PowerShell，其余平台为 POSIX shell |
| `ssh.open` | `{id}`，请求启动系统终端；返回不代表 SSH 已认证连接成功 |
| `ssh.environment` | 无参数，返回系统、WSL 版本和发行版列表 |
| `ssh.openWSL` | `{name}`，重新核对本机 WSL2 列表并请求打开发行版 |
| `ui.info` / `ui.read` | 官方 SDK 提供的静态资源协议 |

连接字段：`id, name, host, port, user, identity, group, favorite`。端口默认 22；用户名留空时使用 SSH 配置。主机支持 IP、IPv6、域名及 SSH Host 别名；输入通过参数校验，终端使用独立 argv，复制命令使用 shell 引用。不会存储密码或私钥内容。

## 验证状态

已通过 Go 并发测试和 vet、TypeScript / Vite 构建、真实 stdio 进程测试（参数错误、并发 ID、资源路径、重启保存和 EOF）、Dockyard 安装器临时目录 Prepare / Commit。浏览器在与宿主一致的 sandbox iframe、无 CORS 资源代理中验证了新增、编辑、收藏、搜索、删除确认、重载保存、拒绝启动错误以及 390px 窄屏布局。

Linux / WSL2 环境已实际识别。终端 argv 通过受控替代终端验证；本开发环境没有图形终端或指定的 SSH 服务器，因此尚未实测远程认证连接。Windows 和 macOS 包是交叉编译产物，Windows WSL 枚举和终端打开仍需实机验证。
