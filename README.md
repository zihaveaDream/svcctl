<div align="center">

<img src="docs/assets/svcctl.svg" width="88" height="88" alt="svcctl 项目标志" />

# svcctl

**在 macOS 终端管理 launchd 服务**

简体中文 · [English](README.en.md) · [v0.2.1 版本说明](#v021-更新) · [下载 · Apple Silicon](https://github.com/zihaveaDream/svcctl/releases)

[![Version v0.2.1](https://img.shields.io/badge/version-v0.2.1-2563a6?style=flat-square)](internal/buildinfo/version.go)
[![Go 1.24.2](https://img.shields.io/badge/Go-1.24.2-007d9c?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Bubble Tea v1.3.10](https://img.shields.io/badge/UI-Bubble%20Tea%20v1.3.10-7257a8?style=flat-square)](go.mod)
[![Lip Gloss v1.1.0](https://img.shields.io/badge/Style-Lip%20Gloss%20v1.1.0-9a457d?style=flat-square)](go.mod)
[![macOS arm64](https://img.shields.io/badge/release-macOS%20arm64-34445b?style=flat-square&logo=apple&logoColor=white)](#安装与首次运行)

[核心功能](#核心功能) · [界面预览](#界面预览) · [安装](#安装与首次运行) · [服务操作](#服务操作) · [诊断与日志](#诊断与日志) · [配置参考](#配置参考) · [命令与排查](#命令行与故障排查) · [开发](#构建与目录)

</div>

svcctl 在同一终端里展示 Mac 上的 launchd 服务、进程和日志。选中一个服务后，可以核对它的作用域、实际监听端口与配置路径，再决定是否启动、停止或恢复。界面使用 Go、[Bubble Tea](https://github.com/charmbracelet/bubbletea) 和 [Lip Gloss](https://github.com/charmbracelet/lipgloss) 构建。

**使用 v0.2.1 的离线自检、组合筛选和日志回看**，可[安装 Apple Silicon 版本](#安装与首次运行)或[从源码构建](#构建与目录)。旧版 `v0.2.0` 会忽略 `--selftest` 后的 `--offline`，配置了代理时仍会联网。

## 核心功能

- **服务发现。** 启动时读取当前用户和系统目录中的 plist，按服务名称排列。列表会标出系统 daemon、异常退出的服务，以及配置中仍然登记但 plist 已经丢失的项目。
- **启停与恢复。** 可以分别控制服务的启用状态和运行状态。例如临时停用同步服务时，svcctl 会先记下它此前是否启用、是否正在运行，之后可以按原状态恢复。
- **进程与日志。** 服务详情汇总 PID、运行时长、CPU、常驻内存、端口和最近日志。修改服务配置后可以直接重启，再跟踪同一服务的标准错误输出。
- **代理与睡眠诊断。** 代理测试从选中进程的 TCP 监听端口发起，分别报告出口 IP 和 HTTPS 连通性。睡眠诊断查看整台 Mac 的电源断言，并列出持有断言的进程及对应的 `pmset` 原文。

## 界面预览

下图中，左侧两个 `File Relay` 分别属于系统域和用户域。选中的 Hysteria 正在运行，右侧恢复点记录的是上次变更前的状态“已启用、已停止”。下方日志与实时监听端口均指向 `1080`。三张图均由 v0.2.1 使用[隔离演示数据](docs/images/README.md)渲染，点击可看原图。

[![CONTROL 模式下 Hysteria 的运行状态、恢复点、端口和日志](docs/images/overview-zh.png)](docs/images/overview-zh.png)

| 代理连通性测试 | 睡眠断言诊断 |
| :---: | :---: |
| [![SOCKS5 代理的出口 IP、HTTP 状态和响应时间](docs/images/proxy-zh.png)](docs/images/proxy-zh.png) | [![DemoSync 持有的睡眠断言与 pmset 原文](docs/images/power-zh.png)](docs/images/power-zh.png) |
| 所测端口为 `1080`，示例出口 IP 为 `203.0.113.42`。 | `DemoSync` 持有 `PreventUserIdleSystemSleep` 断言，阻止系统在空闲时睡眠。 |

## 安装与首次运行

### 安装 v0.2.1

在 [GitHub Releases](https://github.com/zihaveaDream/svcctl/releases) 中选择 `v0.2.1`，将 `svcctl-v0.2.1-darwin-arm64` 和 `SHA256SUMS.txt` 下载到同一目录。进入该目录，校验通过后安装到 `~/.local/bin/svcctl`，替换该路径下的旧版本。

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.1-darwin-arm64 "$HOME/.local/bin/svcctl" &&
  "$HOME/.local/bin/svcctl" --version
```

### 首次运行

安装后运行 `"$HOME/.local/bin/svcctl"` 即可进入主屏。在 zsh 中可用 `export PATH="$HOME/.local/bin:$PATH"` 将安装目录放在命令搜索路径首位。若从[源码构建](#构建与目录)，请在构建目录使用 `./svcctl`。以下命令只在版本完全匹配时运行离线检查。

```sh
svcctl --version
test "$(svcctl --version)" = 'svcctl v0.2.1' && svcctl --selftest --offline
```

进入主屏后，用方向键选中一个正在运行的服务，按 `c` 进入 CONTROL，再按 `p` 查看监听端口。按 `?` 后按 `End` 可查看完整路径和诊断。默认使用中文，在[配置文件](#配置参考)顶部设置 `language = "en"` 可切换英文。

首次启动可以直接使用内置默认值。程序使用 macOS 的 `launchctl`、`lsof`、`ps`、`tail`、`curl` 和 `pmset`。以普通用户运行即可。变更系统 daemon 时由 macOS 请求管理员授权，每次授权最多等待 120 秒。下文的 `svcctl` 指当前使用的程序。如果尚未安装到 `PATH`，请使用 `./svcctl`。

<details>
<summary>安装旧版 v0.2.0（Apple Silicon）</summary>

以下命令会将旧版安装到 `~/.local/bin/svcctl`。有仓库访问权限时，可将 [arm64 可执行文件](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64)和 [SHA256 校验清单](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt)下载到同一目录，再进入该目录校验并安装。

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.0-darwin-arm64 "$HOME/.local/bin/svcctl" &&
  "$HOME/.local/bin/svcctl" --version
```

版本输出为 `svcctl v0.2.0`。在 zsh 中可执行 `export PATH="$HOME/.local/bin:$PATH"`，或将该行加入 `~/.zshrc` 供新终端使用。

</details>

## 服务操作

### 服务来源与状态

| 默认扫描目录 | 列表中的服务 | launchd 作用域 |
| --- | --- | --- |
| `~/Library/LaunchAgents` | 当前用户的登录代理 | `gui/<uid>` |
| `/Library/LaunchAgents` | 全局安装、随用户登录加载的代理 | `gui/<uid>` |
| `/Library/LaunchDaemons` | 系统 daemon，带有 `sys` 标记 | `system` |

列表中绿色 `●` 表示运行，红色 `✗` 表示异常退出，黄色 `⚠` 提示 plist 缺失、解析失败或来源冲突。灰色 `○` 对应的具体状态可在详情中查看，例如停止、等待触发或状态未知。未登记项灰显。服务行的 `off` 表示已禁用，`?` 表示启用状态未知。标题中的 `!` 和数字表示配置与扫描警告数，按 `?` 后按 `End` 查看详情。

同名服务按作用域分行显示。例如 `user/org.example.relay` 与 `system/org.example.relay` 分别维护状态和恢复点。若一条登记同时匹配两个域，两行均保持可见，暂停应用该登记项的名称、配置路径、端口和代理等覆盖值。缺少 plist、解析失败、同域多来源或旧目录归属变化时，相关服务操作暂停。变更前还会检查 launchd 返回的已加载路径是否与所选 plist 一致。

### 快捷键与恢复点

主屏从 NORMAL 模式开始。`j/k` 或方向键在可见服务间移动，长列表随选中项滚动。窗口较小时优先显示所选目标和状态。`?` 打开帮助，`Esc` 回到 NORMAL。`q` 在 JUMP 或 CONTROL 模式下返回 NORMAL，再按一次退出。按键区分大小写，主屏按 `Ctrl-C` 可直接退出。

| 模式 | 按键 | 操作 |
| --- | --- | --- |
| NORMAL | `f` / `c` | 进入 JUMP 查找服务 / 进入 CONTROL 操作选中项 |
| JUMP | `A–Z` | 按首字母定位，重复按同一大写字母可在匹配项间循环 |
| JUMP | `/` | 查找名称、标签或状态。`Enter` 应用筛选，`Esc` 取消并恢复选择。按 `/` 后直接按 `Enter` 清除筛选 |
| JUMP | `n` / `p` | 按名称 / PID 排序，再按一次反转顺序并保留当前选择 |
| JUMP | `Enter` | 对当前选中项进入 CONTROL |
| CONTROL | `S` / `s` / `r` | 启用并启动 / 停止 / 重启 |
| CONTROL | `a` / `d` | 启用 / 禁用。单独禁用时，已运行的进程继续运行 |
| CONTROL | `D` / `R` | 禁用并停止 / 恢复选中服务的上一个恢复点 |
| CONTROL | `p` / `t` / `l` | 查询监听端口 / 测试代理 / 跟踪日志 |
| CONTROL | `e` / `E` / `f` | 编辑服务配置 / 编辑 svcctl 配置 / 转入 JUMP |
| NORMAL、CONTROL | `H` / `P` | 显示或隐藏未登记服务 / 打开睡眠诊断 |

### 查找与筛选

从 NORMAL 依次按 `f`、`/`，输入 `同步 domain:user state:running`，即可查找名称或标签含“同步”的运行中用户服务。匹配忽略大小写，空格分隔的条件必须同时满足。输入时 `n`、`p`、`q` 都作为文字处理，`Backspace` 删除字符。

- `state:running` 查找运行中的服务，`state:disabled` 查找已确认禁用的服务。两者可以同时成立。
- `state:error` 包含异常退出、plist 缺失或损坏、来源冲突及状态查询失败的项目。
- `domain:user` 包含当前用户和全局 LaunchAgents，`domain:system` 限定系统 LaunchDaemons。

按 `Enter` 应用后留在 JUMP，再按一次 `Enter` 进入 CONTROL。输入时按 `Esc` 恢复原筛选和选择。在 JUMP 按 `/` 后直接按 `Enter` 清除条件。结果为空时，服务命令暂停，仍可在 NORMAL 按 `H` 切换未登记项，或在 CONTROL 按 `E` 编辑配置。

### 保存和恢复服务状态

每个服务按作用域和标签保留一个恢复点。执行 `S`、`s`、`a`、`d` 或 `D` 前，程序重新读取启用状态和运行状态，将它们连同目标、时间及 plist 路径写入 `~/.config/svcctl/restore.json`。读数未知或保存失败时中止操作。下一次成功保存会替换同一服务的旧记录，`r` 重启保留原恢复点。服务配置和 plist 内容由用户另行备份。

例如，服务正在运行时按 `D` 禁用并停止，随后按 `R` 恢复。程序会核对域、标签和来源，跳过已达到目标的步骤。若原先已禁用但仍在运行，会先确认进程运行，再按需禁用。恢复为停止状态时，已加载且等待触发的任务可以保持等待。直接按 `s` 或 `D` 则会卸载任务。

恢复要求进程运行时，程序最多等待 5 秒核验运行状态。执行中断、实际状态不符或记录在恢复期间被更新时，程序保留记录。遇到部分执行或清理失败，先用 `?`、`End` 查看错误和恢复点，再决定是否重试 `R`。

## 诊断与日志

| 入口 | 数据来源与操作 |
| --- | --- |
| **端口与进程** | `p` 使用 `lsof` 按当前 PID 查询 TCP LISTEN 端口。右侧将实际监听端口与配置端口分别显示，并用 `ps` 获取 CPU、常驻内存和运行时长。 |
| **代理测试** | `t` 尝试所选服务的 SOCKS5 / HTTP 代理端口。优先测试本机实际监听。没有 PID、未发现监听或查询失败时，优先使用登记的 `ports`，端口列表为空时才使用 `proxy`。已发现的监听全部来自具体非回环地址时，页面说明跳过原因。 |
| **日志跟踪** | `l` 优先打开 `StandardErrorPath`，缺失时使用 `StandardOutPath`。`f` 切换标准输出和标准错误，失败时继续跟踪原文件。打开时读取最近 200 行，最多保留 1,000 行和 4 MiB 文本。单行超过 1 MiB 时标记截断并继续读取。向上回看时暂停跟随并统计新增行，按 `End` 回到底部继续跟随。 |
| **配置编辑** | `e` 打开服务配置，`E` 打开 svcctl 的 TOML 配置。`$EDITOR` 可填单个可执行文件名或路径，缺省时依次尝试 `vim` 和 `nano`。服务配置内容改变后，核对服务、作用域及文件路径。按 `y`、`Y` 或回车重启，按 `n`、`N`、`Esc` 或 `q` 保留修改并跳过重启。 |
| **睡眠诊断** | `P` 读取 `pmset -g assertions`，将睡眠断言与持有者、持续时间等原文对照展示。可取得的计划唤醒事件和电源设置分别来自 `pmset -g sched` 和 `pmset -g custom`。按 `r` 重新采集，`Enter` 在结论与对应原文间定位。无法识别输出时显示判断依据不足。 |

代理测试按地址族选择 IPv4 或 IPv6 回环地址，匹配的本机端点可使用已登记的协议和认证信息，结果页会隐藏认证信息。程序通过代理请求 `https://api.ip.sb/ip` 获取出口 IP，请求 `https://www.google.com` 检查 HTTPS 连通性，分别展示 HTTP 状态、耗时或错误。代理测试最多并行检查 3 个候选，每次请求最长 5 秒，整次测试最长 20 秒。

详情预览优先读取标准错误，没有内容时尝试标准输出，单个文件最多从末尾读取 256 KiB。进程停止或 PID 改变后，旧指标、实际监听端口和代理结果会清除。

代理页按 `t` 或 `r` 重测，`q` 或 `Esc` 返回并取消进行中的测试。代理页、日志页、睡眠诊断页和帮助页都支持方向键、`j/k`、`PageUp/PageDown` 和 `Home/End`。帮助页还可按空格向下翻页，按 `q`、`Esc` 或 `?` 返回。日志页和睡眠诊断页用 `q` 或 `Esc` 返回。

## 配置参考

`svcctl --init` 根据当前用户的 `~/Library/LaunchAgents` 生成 `~/.config/svcctl/config.toml`，只登记能确定唯一来源的有效服务，并列出扫描问题。文件已存在时，命令会退出并保留原文件。在 CONTROL 中按 `E` 编辑，保存退出后重新载入配置。重载失败时继续使用上一份有效配置。外部编辑后重新启动 svcctl。以下示例中的标签和路径应替换为本机对应值。

```toml
language = "zh"
refresh_interval = "2s"
log_preview_lines = 5
show_unregistered = true

[[service]]
label = "org.example.hysteria"
display = "Hysteria"
description = "本地 SOCKS5 代理"
ports = [1080]
proxy = "socks5h://127.0.0.1:1080"
config_path = "/Users/demo/.config/hysteria/client.yaml"
```

| 顶层字段 | 默认值与用途 |
| --- | --- |
| `language` | `"zh"`。在第一个 `[[service]]` 之前设为 `"en"`，界面和自检内置描述切换为英文。`--power` 的命令行结论使用中文。 |
| `refresh_interval` / `log_preview_lines` | `"2s"` / `5`。分别控制轮询间隔和预览行数。旧版空字符串间隔沿用 2 秒，非正预览行数沿用 5 行。 |
| `show_unregistered` | `true`。设为 `false` 后启动时只显示已登记服务。 |
| `scan_dirs` | 默认扫描[服务来源](#服务来源与状态)中的三个目录，自定义目录使用绝对路径，按用户域处理。 |
| `exclude_prefixes` | 按 label 前缀过滤扫描到的未登记服务。默认值为 `com.apple.`、`com.google.`、`com.adobe.`、`com.microsoft.`、`com.oracle.`、`com.docker.`、`homebrew.mxcl.`。 |

`scan_dirs` 与 `exclude_prefixes` 留空或设为 `[]` 时均使用默认值。要管理一个被过滤的 Homebrew 服务，可以把它在 plist 中的真实 `Label` 填入 `[[service]].label`，其余前缀仍按原规则过滤。`H` 只切换已通过过滤的项目。

| 服务字段 | 用途 |
| --- | --- |
| `label` / `display` / `description` | 用 `label` 匹配 plist，`display` 缺省时通常取标签最后一段，`agent`、`helper` 等通用后缀会连同前一段显示。`description` 可替换程序识别出的组件说明。 |
| `ports` / `proxy` | 配置端口和可选代理 URL，交互测试的取值顺序见[诊断与日志](#诊断与日志)。`--selftest` 使用登记的 `proxy`。 |
| `config_path` | `e` 打开的文件。配置值优先于从服务启动参数 `-c`、`-config`、`--config` 或 `--config=` 识别出的路径。启动参数中的相对路径仅按绝对 `WorkingDirectory` 解析，基准不明确或 `-c` 后为解释器命令时，在 `config_path` 填写绝对路径。 |

显式设置的刷新间隔必须大于零。短于 1 秒或出现未知键时会提示。每个 `[[service]]` 需要非空且唯一的 `label`，端口范围为 1–65535。自定义目录含有 `/Library/LaunchDaemons/` 片段且旧版曾将它判为系统域时，程序列出来源并暂停变更。

## 命令行与故障排查

离线排查前先执行 `svcctl --version`，确认使用 `svcctl v0.2.1`。`--offline` 仅用于 `--selftest --offline`，程序仍按需调用本机的 `launchctl`、`lsof` 和 `ps`。

| 命令 | 作用 |
| --- | --- |
| `svcctl` | 使用当前配置启动终端界面 |
| `svcctl --init` | 从用户 LaunchAgents 生成初始配置 |
| `svcctl --selftest` | 输出每个服务的作用域、plist、状态、监听端口和进程指标。有 `proxy` 配置时会通过它请求 Google |
| `svcctl --selftest --offline` | 仅检查本机配置、服务、端口和进程，列出跳过的代理请求 |
| `svcctl --power` | 在终端打印睡眠诊断结论及 `pmset` 原文 |
| `svcctl --version` / `svcctl -v` | 打印版本 |
| `svcctl --help` / `svcctl -h` | 打印命令用法 |

命令完成返回 `0`，命令级错误返回 `1`。未知参数、多余参数和互斥命令在读写配置前返回 `2` 并打印用法。自检将启用状态查询失败标为 `enabled=unknown`，按服务列出错误并跳过无法定位的目标。即使退出码为 `0`，也要逐项查看 `ERR`、`skipped` 和 HTTP 状态。

| 现象 | 排查方法 |
| --- | --- |
| 服务没有出现在列表中 | 先确认 plist 的目录和 `Label`，然后检查 `exclude_prefixes` 及 `H` 的显示状态。按 `?`、`End` 查看缺失项、解析错误及冲突路径。 |
| 详情显示状态未知 | 对用户服务执行 `launchctl print "gui/$(id -u)/<label>"`，对系统 daemon 执行 `launchctl print "system/<label>"`，将占位符替换为对应 label，查看 launchd 的原始结果。 |
| 服务操作中止 | 核对作用域、plist 来源和启用状态。另一个实例正在操作同一服务时，等待它结束后再查看状态。 |
| 找不到服务配置 | 核对 `WorkingDirectory` 和启动参数，或在 `config_path` 指定绝对路径。 |
| 全屏日志提示缺少路径 | 检查 `StandardErrorPath` 和 `StandardOutPath`，确认至少有一个文件存在且可读。 |
| 探测到端口，代理测试却失败 | 先确认端口提供 SOCKS5 或 HTTP 代理，再分别查看出口 IP 和 Google 的响应。普通 HTTP API 即使监听 TCP 端口，也无法转发代理请求。 |

## 构建与目录

使用包含 [v0.2.1 版本定义](internal/buildinfo/version.go)的源码目录，进入含 `go.mod` 的仓库根目录。普通用户可在装有 Go 1.24.2 或更高兼容版本的 Intel 或 Apple Silicon Mac 上构建本机架构的程序。

```sh
CGO_ENABLED=0 go build -mod=readonly -o svcctl . &&
  ./svcctl --version
```

维护者使用 OrbStack Ubuntu 中已有的 Go 工具链和依赖，在 macOS 项目根目录执行以下命令，交叉编译 Apple Silicon 版本。

```sh
mkdir -p .tmp/v021-test &&
orb -m ubuntu -w "$PWD" sh -lc '
  export GOTOOLCHAIN=local GOPROXY=off
  export TMPDIR="$PWD/.tmp/v021-test" GOTMPDIR="$PWD/.tmp/v021-test"
  /usr/local/go/bin/go test -mod=readonly -count=1 ./... &&
  GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .
' &&
file svcctl &&
./svcctl --version &&
./svcctl --help
```

构建成功后，宿主机应显示 `Mach-O 64-bit executable arm64` 和 `svcctl v0.2.1`。完整验证流程见[仓库协作指南](AGENTS.md)，实现和验收记录见 [v0.2.1 设计文档](docs/superpowers/specs/20261212-svcctl-v0.2.1-design.md)。

```text
main.go、cmd_*.go      命令分发、配置初始化、终端诊断
internal/
  config/            TOML 配置、默认值与文件读写
  discover/          plist 扫描、服务描述与配置合并
  launchd/           launchctl 控制器、状态解析与模拟实现
  restore/           按服务保存和读取恢复点
  probe/             端口、进程资源与代理请求
  logtail/           stdout / stderr 日志跟踪
  power/             pmset 快照与睡眠断言分析
  ui/                终端布局、键盘模式与中英界面
  buildinfo/         版本号
docs/images/         中英文演示图及采集说明
```

## v0.2.1 更新

**版本与状态**　2026-12-12 完成本地集成与 macOS Apple Silicon 验收。Apple Silicon 发行文件与 `SHA256SUMS.txt` 见 [GitHub Releases](https://github.com/zihaveaDream/svcctl/releases)。

**主要变化**

- 用户代理和系统 daemon 即使使用相同标签，也分行展示。变更前核对实际来源，恢复时校验结果，并保留其他实例写入的新记录。
- 按 `f`、`/` 可按名称、标签、状态和作用域查找。长列表跟随选择，日志回看显示新增行数，睡眠诊断支持在结论与原文之间跳转。
- `--selftest --offline` 仅运行本机检查。代理测试按监听地址族选择 IPv4 或 IPv6 回环地址，PID 变化后清除旧的进程指标和探测结果。

**升级与兼容性**　保留原有 TOML 和 `restore.json` 格式。升级或回退前，等正在进行的操作结束，退出其他版本的实例，再备份 `~/.config/svcctl/config.toml` 与 `~/.config/svcctl/restore.json`。旧版不使用本版的恢复点锁。升级后先用离线自检查看配置诊断。脚本应处理用法错误退出码 `2` 和 `enabled=unknown`。

**验证结果**　全量单测、静态检查、竞争检查和 20 轮并发专项通过。双域 100 个有效服务的常规刷新和自检各调用 `launchctl` 102 次。macOS 验证覆盖四种终端尺寸、日志轮换、系统 daemon 授权和代理连通性。

**已知限制**　恢复点只保存最近一次变更前的状态和路径。若恢复目标要求运行，但按需任务已加载且在等待触发，程序会等待核验，超时保留记录。用户域按需任务和短任务采用替身验证。性能复测中，10 项列表渲染耗时较同轮基线增加 39.93%，1,000 项减少 95.14%。

## v0.2.0 更新

- **代理测试**增加独立结果页，可直接重测当前服务的监听端口。找到可用代理后，取消尚未完成的回退探测。
- **服务操作**在启动、停止和重启期间显示进行中状态，忽略重复提交，完成后主动刷新。单独查询端口时，界面区分正在探测、未发现监听端口、成功与失败。
- **状态刷新**按 launchd 作用域合并启用状态查询，上轮定时刷新仍在运行时跳过本轮。
- **中英文界面**支持编辑配置后直接切换语言。帮助页支持滚动，窄终端上的按键提示按宽度换行。

## 致谢

感谢 [linuxdo](https://linux.do/) 社区的交流、分享与反馈，让项目的迭代更高效。
