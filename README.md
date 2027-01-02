# SSH 连接 · Dockyard 插件

最小版独立应用：打开页面直接展示本机保存的 SSH 连接，提供新建、编辑、删除、搜索、分组和收藏。点击连接，在内置 xterm.js 终端中运行 OpenSSH，支持多个标签页、输入输出和窗口尺寸同步，并保留系统终端入口；也可通过宿主剪贴板复制命令。密码输入和主机指纹确认由 OpenSSH 在内置或系统终端中完成，插件仅保存连接参数与私钥路径。

遵循 [Dockyard plugin skill](https://github.com/knoup-cn/dockyard/blob/main/skills/dockyard-plugin/SKILL.md)。业务与 UI 资源通过宿主 stdio JSON-RPC 提供，不启动产品 HTTP 服务，不修改宿主。

## 技术选择

- Go 后端：使用 Dockyard 的 `pkg/plugin`、`pkg/pluginstore` 和 `pkg/uibridge`，复用并发、取消、参数解码、持久化、资源路径校验和原版桥接。编译后是一个包含 UI 的可执行文件，运行插件无需 Go 或 Node。
- React 19 + TypeScript + Vite：与 Dockyard 前端一致；Lucide 图标、Radix Dialog 和宿主相同的浅色设计参数。页面采用紧凑的连接列表、搜索、收藏与分组这些常见 SSH 客户端交互。
- CSS 使用 Dockyard 相同的颜色、字体、间距和圆角。首版直接使用 CSS，减少引入 Tailwind 配置的工作。
- 当前宿主的 iframe 为不透明 origin，资源代理不设置 CORS 头。Vite 输出单个 IIFE 普通脚本，避免 ES module / crossorigin 资源被阻止。UI 保留官方 bridge 的来源、协议和 token 检查。

内置终端通过 xterm.js + Go PTY 运行系统 OpenSSH；Linux、WSL 和 macOS 使用 PTY，原生 Windows 使用 ConPTY（需支持 ConPTY 的 Windows 10/11）。支持 OpenSSH 原有 Agent、密码、默认密钥和主机指纹确认，保留系统终端入口。SFTP、隧道及连接配置导入留待后续扩展。

## WSL2

- Dockyard 在 Linux / WSL 内运行：根据 `/proc/sys/kernel/osrelease` 区分普通 Linux、WSL1、WSL2，通过 `WSL_DISTRO_NAME` 获取当前发行版。
- Dockyard 在 Windows 运行：调用 `wsl.exe --list --verbose`，兼容 UTF-16 LE、默认发行版标记、中文状态和带空格的发行版名称；只为版本 2 展示“打开终端”。查询超时为 5 秒。
- 首次打开自动将检测到的 WSL2 发行版加入“全部连接”的 `WSL` 分组，双击条目或按回车打开终端。每次打开或刷新同步系统发行版；条目不能手动编辑或删除，仅在系统移除发行版后消失。检测失败时保留已有条目。宿主在 WSL2 内运行时添加当前发行版，并打开该发行版的新终端。
- Windows 优先用 Windows Terminal，缺失时用 PowerShell；macOS 使用 Terminal；Linux 使用 x-terminal-emulator、GNOME Terminal、Konsole、XFCE Terminal 或 xterm。WSL2 宿主优先调用 Windows Terminal，通过 `wsl.exe --distribution <当前发行版> --exec ...` 打开终端或执行 SSH，保留 Linux 用户、密钥路径和 SSH 配置。缺少 Windows Terminal 时通过 PowerShell 新窗口启动；Windows PATH 未导入 WSL 时也会查找标准挂载路径。Windows 互操作不可用时再尝试 Linux 图形终端。

分组标题右侧的删除按钮可删除分组。确认框默认保留连接并移到未分组；勾选“同时删除组内连接”后会删除该组全部 SSH 连接（包括搜索时隐藏的连接）。WSL 和本地终端由系统管理，不提供分组删除。

## 开发和打包

前端使用 React、TypeScript、Tailwind CSS 3 和 PostCSS。共享颜色、字号、间距和尺寸定义在 `ui/src/theme.css`，断点定义在 `ui/design.json`，组件与终端通过这些变量复用主题。Tailwind 关闭 Preflight 重置，保留组件样式；弹窗、菜单、消息、连接图标和拆分菜单复用 `ui/src/components.tsx`，产品限制与传输设置集中在 `ui/src/config.ts`。

需要 Go 1.24+、Node 22+、Python 3。Dockyard SDK 固定为 `v0.3.0`，随源码存放在 `vendor/`，默认构建无需相邻 Dockyard 目录。安装 ZIP 不依赖源码或本机 SDK。

```bash
cd ui
npm ci
npm test
npm run build
cd ..
go test -race ./...
go vet ./...
python3 scripts/smoke.py
python3 scripts/package.py
```

`scripts/package.py` 默认交叉编译 Linux、Windows、macOS 的 amd64 / arm64 共六个安装包，生成 `dist/SHA256SUMS` 并清理旧 ZIP；只生成单个平台时传 `--os` 和 `--arch`，例如 `python3 scripts/package.py --os linux --arch amd64`。ZIP 根目录只有清单、平台声明和内嵌 UI 的启动程序；Windows 清单自动改用 `.exe`。每次修改 UI 后须重新构建，再生成 ZIP。

在 Dockyard 首页点击“安装应用”，选择 `dist/ssh-0.1.0-<os>-<arch>.zip`。宿主在 WSL 中运行时选择 Linux 包。安装后打开“SSH 连接”，在首次业务调用时按宿主提示授权文件、进程和网络访问。

使用宿主安装器在临时目录验证本平台 ZIP，不影响日常 Dockyard 目录：

```bash
go run ./cmd/check-package dist/ssh-0.1.0-linux-amd64.zip
```

## 开发者模式：构建并重启

将本插件源码目录加入宿主的开发目录，在开发者模式中选择“SSH 连接”，点击“构建并重启”。`dockyard-dev.json` 先用 Node 运行 TypeScript 和 Vite，再运行 `go run ./cmd/build-dev`，生成当前架构的 Linux `dockyard-ssh` 和 Windows `dockyard-ssh.exe`；macOS 另保留本机程序。宿主按自身平台自动选择兼容的启动文件，不需要修改源码清单。可执行文件由本机生成，不提交到 Git。

构建环境需要 Go 1.24+、Node 22+，并已在同一构建环境执行 `cd ui && npm ci` 准备前端依赖。直接使用 Node 启动构建工具，避免依赖 Windows `npm.cmd` 或 shell 的工作目录处理。Windows 宿主访问 WSL 源码时，开发目录使用 `\\wsl.localhost\Ubuntu\home\ubuntu\code\knoup\plugins\ssh`。仅点击“重启应用”不会执行构建步骤。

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
| `ssh.session.start` | `{id, cols, rows}`，启动内置终端，返回会话 ID |
| `ssh.session.read` | `{session}`，最长等待 200ms，返回最多 64KiB 的 Base64 输出及退出状态 |
| `ssh.session.write` | `{session, data}`，Base64 输入，单次最多 8KiB |
| `ssh.session.resize` | `{session, cols, rows}`，同步终端尺寸 |
| `ssh.session.close` | `{session}`，关闭会话并清理进程；重复关闭有效 |
| `ssh.environment` | 无参数，返回系统、WSL 版本和发行版列表 |
| `ssh.openWSL` | `{name}`，重新核对本机 WSL2 列表并请求打开发行版 |
| `ui.info` / `ui.read` | 官方 SDK 提供的静态资源协议 |

连接字段：`id, name, host, port, user, identity, group, favorite`，WSL 条目额外包含 `kind: "wsl"` 和 `distribution`。端口默认 22；用户名留空时使用 SSH 配置。主机支持 IP、IPv6、域名及 SSH Host 别名；输入通过参数校验，终端使用独立 argv，复制命令使用 shell 引用。不会存储密码或私钥内容。

## 验证状态

已通过 Go 并发测试和 vet、TypeScript / Vite 构建、真实 stdio 进程测试（参数错误、并发 ID、资源路径、重启保存和 EOF）、Dockyard 安装器临时目录 Prepare / Commit。浏览器在与宿主一致的 sandbox iframe、无 CORS 资源代理中验证了新增、编辑、收藏、搜索、删除确认、重载保存、拒绝启动错误以及 390px 窄屏布局。

Linux / WSL2 环境已实际识别。终端 argv 通过受控替代终端验证；本开发环境没有图形终端或指定的 SSH 服务器，因此尚未实测远程认证连接。Windows 和 macOS 包是交叉编译产物，Windows WSL 枚举和终端打开仍需实机验证。

## 内置终端

双击连接或点击“连接”打开应用内终端，最多同时保留 8 个终端标签页。标签右键“复制会话”为相同连接创建独立终端；新会话重新登录，不复制已有终端内容或运行状态。返回连接列表会保留会话；关闭标签页终止对应会话。终端输入不经过 shell 拼接，输出按字节编码，前端等待 xterm.js 渲染后读取下一批数据。后端输出队列最多 16 个 8KiB 数据块，通过背压限制内存；前端回滚最多 5000 行。页面离开后无请求的会话会在 90–105 秒内清理，插件正常退出时立即清理全部会话。

目前不包含 Agent 面板或命令生成。内置会话的输入接口可供后续命令回填复用。

## 工作区与分屏

顶层标签代表工作区。右键“向右拆分”或“向下拆分”在当前工作区为选中的连接新建独立终端，原会话继续运行；每个工作区最多四个窗格，总共最多八个终端。两窗格支持拖动分隔线或用方向键调整比例，三至四窗格采用网格布局。点击窗格切换焦点，关闭窗格后其余区域自动填充；关闭最后一个窗格会关闭工作区。标签支持拖动排序、重命名和关闭；“复制工作区”新建一个单终端工作区，不复制运行中的状态。
