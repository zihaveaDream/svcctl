# svcctl 设计文档

- 日期：2026-05-11
- 作者：r3d + Claude（brainstorming 协作）
- 状态：已对齐，待实现

## 1. 背景与目标

r3d 在 macOS 上以 launchd 用户级 plist 跑了若干自配服务（Hysteria、Xray 等），命名空间为 `com.r3d.*`，存放在 `~/Library/LaunchAgents/`。当服务异常需要重启时，必须现查 `launchctl` 命令、plist 路径、label，导致工作流被打断。

目标：一个本地 TUI 工具 `svcctl`，让常见的"看状态 / 重启 / 看日志 / 改配置 / 测端口 / 测连通"操作在 5 秒内完成，无需查任何文档。

非目标：

- 不管 brew services
- 不管系统 daemon（`/Library/LaunchDaemons/`）
- 不做跨机器分发；纯个人单机工具
- 不做 GUI；只做终端 TUI

## 2. 用户故事

1. **服务抽风**：Hysteria 卡死，r3d 在终端打 `svcctl`，光标停在 Hysteria 上，按 `r`，2 秒后状态点变绿，关掉。
2. **改完配置**：r3d 想换一个 Hysteria 的 server 节点，按 `e` 用 vim 改 `helen.yaml`，存盘退出，弹确认 → `y` 重启。
3. **端口冲突排查**：怀疑某服务占了奇怪端口，按 `p` 看 lsof 输出。
4. **代理是否通**：按 `t`，svcctl 用 `config.toml` 里登记的 proxy 跑 `curl -x ... -I https://www.google.com`，5 秒内出结果。
5. **新增服务**：未来 r3d 写了第三个 plist（如 `com.r3d.sing-box.plist`），下次启动 svcctl 自动出现在列表里。

## 3. 技术选型

| 维度 | 选择 | 理由 |
|---|---|---|
| 语言 | Go 1.22+ | 单文件二进制；调 launchctl/lsof/curl 顺手；交叉编译不需要 |
| TUI 框架 | [Bubble Tea](https://github.com/charmbracelet/bubbletea) + lipgloss + bubbles | Elm-style Model-Update-View；现成的 list/viewport 组件 |
| 配置格式 | TOML（`github.com/BurntSushi/toml`） | 人写人读，schema 简单 |
| plist 解析 | `howett.net/plist` | 业内标准 Go plist 库 |

## 4. 项目布局

```
/Users/r3d/App/svcctl/
├── go.mod
├── main.go                    入口，wire 起 Bubble Tea
├── internal/
│   ├── discover/              扫 plist + 合并 config，产出 []Service
│   │   ├── discover.go
│   │   └── discover_test.go
│   ├── config/                ~/.config/svcctl/config.toml 读写
│   │   ├── config.go
│   │   └── config_test.go
│   ├── launchd/               launchctl 命令封装
│   │   ├── launchd.go         (interface + 实现)
│   │   ├── launchd_test.go    (用 fake)
│   │   └── integration_test.go  // +build integration
│   ├── probe/                 lsof 端口探测、curl 测连通
│   │   ├── ports.go
│   │   ├── ports_test.go
│   │   ├── curl.go
│   │   └── curl_test.go
│   ├── logtail/               tail -F 包装
│   │   ├── tail.go
│   │   └── tail_test.go
│   └── ui/                    Bubble Tea Model/Update/View
│       ├── app.go             根 model（list + detail + 子 model 切换）
│       ├── list.go            左栏服务列表
│       ├── detail.go          右栏详情
│       ├── logs.go            全屏日志
│       ├── confirm.go         编辑后重启确认弹层
│       ├── help.go            "?" 帮助层
│       └── styles.go          lipgloss 样式集中
├── testdata/
│   ├── plist/                 脱敏后的真实 plist 样本
│   └── config/                各种 config.toml 边界用例
└── docs/superpowers/specs/
    └── 2026-05-11-svcctl-design.md  （本文件）
```

构建产物：`go build -o /Users/r3d/App/svcctl/svcctl`（与源码同目录，便于 `git clean` 一并清掉，不污染 `~/bin`）。

启动方式：把 `/Users/r3d/App/svcctl/` 加进 `PATH`（推荐 `~/.zshrc` 加 `export PATH="$HOME/App/svcctl:$PATH"`），之后终端打 `svcctl` 即可。或使用绝对路径 `/Users/r3d/App/svcctl/svcctl`。

## 5. 数据模型

```go
// internal/discover
type Service struct {
    Label        string   // com.r3d.hysteria
    Display      string   // Hysteria（缺省取 label 最后一段）
    PlistPath    string   // ~/Library/LaunchAgents/com.r3d.hysteria.plist
    Program      string   // /Users/r3d/App/hysteria/hysteria
    Args         []string
    WorkDir      string
    StdoutLog    string   // ~/Library/Logs/hysteria.log
    StderrLog    string
    Ports        []int    // 来自 config.toml，可空
    Proxy        string   // 来自 config.toml，可空
    LoadError    string   // plist 解析失败时填
}

// internal/launchd
type Status struct {
    State        State    // Running | Stopped | Crashed | Missing | Invalid
    PID          int
    LastExitCode int
    StartedAt    time.Time
    CPUPercent   float64  // 通过 ps -p <pid> -o %cpu 取
    RSSBytes     int64    // ps -o rss
}
```

## 6. 服务发现策略（C：扫描 + 配置合并）

1. 扫 `~/Library/LaunchAgents/com.r3d.*.plist`，按 label 收集 → 解析出 Program/Args/Logs，并自动从 ProgramArguments 中识别 `-c` / `--config` / `-config` 后紧跟的路径作为 `ConfigPath`（程序自身的配置文件，如 `helen.yaml`）。
2. 读 `~/.config/svcctl/config.toml`，按 label 合并 `display/ports/proxy/config_path` 元数据，配置里显式给的 `config_path` 优先于自动识别。
3. 配置文件存在但 plist 不存在的 label → State = Missing（UI 黄三角警告）。
4. plist 存在但 config.toml 中无对应条目 → 自动追加最小内存条目（label + 自动生成的 display），UI 中可见但 `t`（测连通）禁用。
5. 首次启动若 `~/.config/svcctl/config.toml` 不存在，自动生成最小版本（仅 label/display，ports/proxy 留空），写盘一次。后续不再自动覆盖，由用户自己维护。

## 7. launchctl 命令封装

| 操作 | 命令 |
|---|---|
| Start | `launchctl bootstrap gui/$UID <plist-path>` |
| Stop  | `launchctl bootout gui/$UID/<label>` |
| Restart | `launchctl kickstart -k gui/$UID/<label>` |
| Status | `launchctl print gui/$UID/<label>` 解析 |

错误码处理：

- 已启动再 bootstrap → 报 `Service is already loaded`，UI 转为正常 toast 不算错
- 未启动 bootout → 报 `Could not find specified service`，UI toast 提示
- print 输出格式不稳定，用宽容解析（按行 grep `state =`、`pid =`、`last exit code =`）

`$UID` 在 Go 里取 `os.Getuid()`。

## 8. UI / 键位

主屏幕（左服务列表 + 右详情）：

- `j/k` 或 `↑/↓` 选服务
- `S`（大写）启动 · `s` 停止 · `r` 重启
- `l` 全屏日志 · `e` 编辑服务配置 · `E` 编辑 svcctl 配置 · `t` 测连通 · `p` 刷端口
- `?` 帮助 · `q` 退出

状态点：

- ● 绿 = running
- ○ 灰 = stopped
- ✗ 红 = crashed（last exit != 0）
- ⚠ 黄 = missing（config 有但 plist 没）
- ⚠ 黄 = invalid（plist 解析失败）

详情面板字段：Label · PID · State · Uptime · CPU% · RSS · 监听端口 · ConfigPath · StdoutLog/StderrLog 路径 · 最近 5 行 stderr 预览（错误优先；若 stderr 空则取 stdout）。

`e` 编辑的是 **服务自身的配置文件**（即上面的 ConfigPath，如 `helen.yaml`），不是 svcctl 的 config.toml。识别不到 ConfigPath 时按 `e` 给 toast 提示用户在 `~/.config/svcctl/config.toml` 里手动指定 `config_path` 字段。

如要编辑 svcctl 自己的 config.toml，用 `E`（大写）。

日志全屏：tail -F 风格自动追加；`g/G` 跳顶尾；`f` 切 stdout/stderr；`/` 正则过滤；`q/Esc` 退出。

编辑后重启：`e` 触发前记录 `mtime(配置文件)`，挂起 Bubble Tea，启 `$EDITOR`，退出后比较 mtime；变了则弹一行 `Config changed, restart now? [y/N]`。

刷新节奏：`tea.Tick(2s)` → 对所有服务并发取 status；选中服务额外触发 `lsof` 取端口（节流 5s）。

## 9. 配置文件 schema

```toml
# ~/.config/svcctl/config.toml
refresh_interval = "2s"   # 状态轮询间隔，默认 2s
log_preview_lines = 5     # 详情面板里的日志预览行数

[[service]]
label = "com.r3d.hysteria"
display = "Hysteria"
ports = [1080]
proxy = "socks5://127.0.0.1:1080"
config_path = "/Users/r3d/App/hysteria/helen.yaml"   # 可选；默认从 plist 自动识别

[[service]]
label = "com.r3d.xray"
display = "Xray"
ports = [10808, 10809]
proxy = "socks5://127.0.0.1:10808"
```

校验：`label` 必填；`refresh_interval` 用 Go `time.ParseDuration`；`config_path` 必须存在且可读，否则 `e` 操作禁用并 toast 提示；其它皆可空。

## 10. 错误处理

- launchctl 调用失败 → 底栏 toast 显示完整 stderr，3 秒消失，UI 不崩。
- plist 解析失败 → 该条目 State = Invalid，详情面板显示错误原文。
- lsof 找不到（极少）→ 端口字段标 "lsof unavailable"。
- curl 测试默认 timeout 5s；测试期间该按键禁用避免重入。
- `$EDITOR` 未设置且 `vim` 不在 PATH → 报错并要求设置 `$EDITOR`。

## 11. 测试

- `discover`、`config`、`launchd`（用 fake）、`probe` 跑单元测试，testdata 提供真实样本。
- `launchctl` 真实调用走 `// +build integration` tag，CI 跳过、本地手跑。
- UI 不写自动化测试。
- `svcctl --selftest` 子命令：依次跑 discover、对每个服务取 status + lsof，结果以可读文本打印。环境问题排查靠它。

## 12. 实现顺序（给 writing-plans 参考）

1. 项目初始化：`go mod init`、目录骨架、CI 形式的 `make test`
2. `internal/config`：toml 读写 + 校验
3. `internal/discover`：plist 扫描 + 合并 config
4. `internal/launchd`：interface + 真实实现 + fake
5. `internal/probe`：lsof 解析 + curl 包装
6. `internal/logtail`：tail -F
7. `internal/ui/list` + `internal/ui/detail`：主屏幕跑通
8. UI 接 launchd（启停重启可用）
9. UI 接 logtail（全屏日志）
10. UI 接 editor + 确认弹层
11. UI 接 probe（端口/连通）
12. `--selftest` 子命令、`--init` 子命令
13. 手测全流程，构建到 `/Users/r3d/App/svcctl/svcctl`

## 13. 风险与开放问题

- `launchctl print` 输出格式跨 macOS 版本可能有差异；以宽容解析 + 缺失字段降级为不显示来兜底。
- Bubble Tea 挂起再调 `$EDITOR` 的姿势：用 `tea.ExecProcess`，已有先例。
- tail -F 与 launchd 重启时的日志文件 inode 切换：用 `fsnotify` 或 `tail -F`（capital F，会重新打开）规避。
