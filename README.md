# svcctl

macOS 下用 launchd 跑的服务的终端 TUI 管理器。专治"想重启某个服务但忘了 `launchctl` 命令"、"想看服务日志但找不到 plist 在哪里"这一类痛点。

启动后扫 `~/Library/LaunchAgents` 和 `/Library/LaunchAgents`，把所有用户级和全局 LaunchAgent 列出来，光标选中按 `S/s/r` 就能起/停/重启；按 `l` 看日志；按 `e` 用 `$EDITOR` 改服务配置文件、按 `E` 改 svcctl 自己的 config.toml。

## 安装

从源码构建（仓库自带 `Makefile`，也可直接调 `go build`）：

```bash
cd /Users/r3d/App/svcctl
GOOS=darwin GOARCH=arm64 go build -o svcctl .
```

加进 PATH（推荐改 `~/.zshrc`）：

```bash
export PATH="$HOME/App/svcctl:$PATH"
```

之后任意 shell 里打 `svcctl` 即可。或直接调绝对路径 `/Users/r3d/App/svcctl/svcctl`。

## 首次使用

两种姿势：

1. **直接跑** `svcctl`。如果 `~/.config/svcctl/config.toml` 不存在，svcctl 会使用内置默认值（扫两个 LaunchAgents 目录、屏蔽 `com.apple.` / `homebrew.mxcl.` 等常见前缀、显示未注册服务），不强制要求先写配置。
2. **先 `svcctl --init`**：从 `~/Library/LaunchAgents` 里所有 plist 生成一份 `~/.config/svcctl/config.toml` 模板，之后你按需要在里面加 `display`、`ports`、`proxy`、`config_path` 字段。`--init` 不会覆盖已存在的 config。

## 键位

### 主屏

| 键 | 动作 |
|---|---|
| `j` / `↓` | 下移光标 |
| `k` / `↑` | 上移光标 |
| `S` | 启动当前服务（`launchctl bootstrap`） |
| `s` | 停止当前服务（`launchctl bootout`） |
| `r` | 重启当前服务（`launchctl kickstart -k`） |
| `l` | 进入全屏日志视图 |
| `e` | 用 `$EDITOR` 编辑服务自己的配置文件（如 `helen.yaml`） |
| `E` | 用 `$EDITOR` 编辑 svcctl 的 config.toml |
| `t` | 用 config.toml 里登记的 proxy 跑一次 curl 测试 |
| `p` | 用 lsof 重新探测当前服务的 TCP LISTEN 端口 |
| `H` | 切换显示/隐藏未注册（仅扫到 plist、未写进 config.toml 的）服务 |
| `?` | 显示帮助层（按任意键返回） |
| `q` / `Ctrl-C` | 退出 |

### 日志屏

| 键 | 动作 |
|---|---|
| `f` | 在 stdout / stderr 之间切换 |
| `q` / `Esc` | 返回主屏 |

### 编辑后确认屏

| 键 | 动作 |
|---|---|
| `y` / `Y` / `Enter` | 立刻重启服务 |
| `n` / `N` / `Esc` / `q` | 跳过重启 |

## 状态指示

左栏每行开头有一个色块：

| 符号 | 颜色 | 含义 |
|---|---|---|
| `●` | 绿 | running（有 PID） |
| `○` | 灰 | loaded but not running（已注册但当前未跑） |
| `✗` | 红 | crashed（最近一次退出码非 0） |
| `⚠` | 黄 | missing（config.toml 里登记了 label，但磁盘上没找到对应 plist） |

**Registered vs Unregistered**：写在 `config.toml` 的 `[[service]]` 段里的服务视为 *registered*，正常亮显；只在 plist 里出现、未在 config 中登记的视为 *unregistered*，用灰显（faint）渲染。按 `H` 可隐藏 unregistered，专注看自己关心的服务。

## config.toml 字段

默认路径 `~/.config/svcctl/config.toml`。所有字段都可省略。

| 字段 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `refresh_interval` | duration string | `"2s"` | 状态轮询周期，最低不建议 < 1s |
| `log_preview_lines` | int | `5` | 详情面板末尾"最近日志"显示的行数 |
| `scan_dirs` | []string | `["~/Library/LaunchAgents", "/Library/LaunchAgents"]` | 扫 plist 的目录列表。`~` 在默认值里会被展开 |
| `exclude_prefixes` | []string | `["com.apple.", "com.google.", "com.adobe.", "com.microsoft.", "com.oracle.", "com.docker.", "homebrew.mxcl."]` | 命中前缀的 label 在合并时被丢弃，但**仅对未注册服务生效**——`[[service]]` 里显式登记的 label 不会被屏蔽 |
| `show_unregistered` | bool | `true` | 启动时是否显示 unregistered 服务，对应主屏 `H` 键的初始状态 |
| `[[service]]` 子表 | array of tables | 空 | 每个子表登记一个被你"主动管理"的服务 |
| `[[service]].label` | string | 必填 | launchd label，如 `com.r3d.hysteria` |
| `[[service]].display` | string | 取 label 最后一段 | 列表里显示的友好名 |
| `[[service]].ports` | []int | 空 | 该服务期望监听的端口（仅展示用） |
| `[[service]].proxy` | string | 空 | 按 `t` 触发 curl 测试时使用的代理，例如 `socks5://127.0.0.1:1080` |
| `[[service]].config_path` | string | 自动识别 `-c` / `--config` 参数 | 按 `e` 时打开的配置文件路径 |

完整示例：

```toml
refresh_interval = "2s"
log_preview_lines = 5
scan_dirs = ["/Users/r3d/Library/LaunchAgents", "/Library/LaunchAgents"]
exclude_prefixes = ["com.apple.", "homebrew.mxcl."]
show_unregistered = true

[[service]]
label = "com.r3d.hysteria"
display = "Hysteria"
ports = [1080]
proxy = "socks5://127.0.0.1:1080"
config_path = "/Users/r3d/App/hysteria/helen.yaml"

[[service]]
label = "com.r3d.xray"
display = "Xray"
ports = [10808, 10809]
proxy = "socks5://127.0.0.1:10808"
```

## 子命令

| 命令 | 说明 |
|---|---|
| `svcctl` | 启动 TUI |
| `svcctl --init` | 从 `~/Library/LaunchAgents` 里所有 plist 生成 config.toml 模板（已有 config 时拒绝覆盖） |
| `svcctl --selftest` | 跑一遍 discover + status + lsof + curl，把结果打到 stdout，用于诊断 |
| `svcctl --help` | 显示用法 |

## 目录约定

| 路径 | 用途 |
|---|---|
| `/Users/r3d/App/svcctl/` | 源码 + 编译产物 |
| `/Users/r3d/App/svcctl/svcctl` | 默认二进制位置（`go build -o svcctl .` 的输出） |
| `~/.config/svcctl/config.toml` | svcctl 自己的配置 |
| `~/Library/LaunchAgents/` | 用户级 plist（默认扫描） |
| `/Library/LaunchAgents/` | 全局 LaunchAgent plist（默认扫描） |
| plist 里 `StandardOutPath` / `StandardErrorPath` 指向的路径 | 服务的 stdout / stderr 日志（svcctl 不自己写日志） |

## 已知限制

- **只管 LaunchAgents**：`/Library/LaunchDaemons/` 下需要 root 的系统级 daemon 不在管理范围。`launchctl bootstrap/bootout system/` 需要 sudo，svcctl 不会替你提权。
- **按 `e` / `E` 时阻塞**：编辑器在前台运行期间 Bubble Tea 是挂起的，状态不会刷新。存盘退出后会立刻回到 TUI。
- **gopls 工作区报错**：如果你在容器里的 IDE（如 Cursor / VS Code remote）打开本项目，gopls 可能会因为 `GOOS=darwin` 模块拉不到平台特定的依赖而报错。直接在宿主 macOS 上跑 `go build` 没问题；容器里也能 `go test ./...`，因为测试代码不含平台特定调用。
- **没有持久化窗口**：进程退出即丢光屏幕状态；不是 daemon。

## 故障排查

服务没在列表里出现？

1. 确认 plist 在 `~/Library/LaunchAgents/` 或 `/Library/LaunchAgents/`，扩展名是 `.plist`。
2. 检查它的 label 是否被 `exclude_prefixes` 屏蔽了（在 svcctl 里按 `H` 可临时显示 unregistered）。
3. 跑 `launchctl print gui/$UID/<label>` 看 launchd 自己认不认。
4. 跑 `svcctl --selftest` 拿一份诊断快照，包含每个服务的 plist 路径、状态、PID、端口、curl 结果。

服务状态显示 `unknown`？通常是 launchd 那边还没注册——按 `S` 让 svcctl `bootstrap` 一次。

按 `t` 测代理超时？检查 `proxy` 字段的协议和端口是否和服务实际监听对得上；svcctl 用的就是 `curl -x <proxy> -I https://www.google.com`。

更多键位详情，运行时按 `?`。
