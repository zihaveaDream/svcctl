<div align="center">

<img src="docs/assets/svcctl.svg" width="88" height="88" alt="svcctl 项目标志" />

# svcctl

**在 macOS 终端管理 launchd 服务**

简体中文 · [English](README.en.md) · [下载 v0.2.0 · Apple Silicon](https://github.com/zihaveaDream/svcctl/releases/tag/v0.2.0)

[![Version v0.2.0](https://img.shields.io/badge/version-v0.2.0-2563a6?style=flat-square)](https://github.com/zihaveaDream/svcctl/releases/tag/v0.2.0)
[![Go 1.24.2](https://img.shields.io/badge/Go-1.24.2-007d9c?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Bubble Tea v1.3.10](https://img.shields.io/badge/UI-Bubble%20Tea%20v1.3.10-7257a8?style=flat-square)](go.mod)
[![Lip Gloss v1.1.0](https://img.shields.io/badge/Style-Lip%20Gloss%20v1.1.0-9a457d?style=flat-square)](go.mod)
[![macOS arm64](https://img.shields.io/badge/release-macOS%20arm64-34445b?style=flat-square&logo=apple&logoColor=white)](#安装与首次运行)

[核心功能](#核心功能) · [界面预览](#界面预览) · [安装](#安装与首次运行) · [服务操作](#服务操作) · [诊断与日志](#诊断与日志) · [配置参考](#配置参考) · [命令与排查](#命令行与故障排查) · [开发](#构建与目录)

</div>

svcctl 把 Mac 上由 launchd 管理的服务列在终端里。在列表中选中本地代理、同步任务或应用的后台组件，就能查看这个服务的状态、配置和日志，并在同一个界面启停它。程序用 Go 编写，终端界面使用 [Bubble Tea](https://github.com/charmbracelet/bubbletea) 和 [Lip Gloss](https://github.com/charmbracelet/lipgloss)。v0.2.0 提供 macOS arm64 可执行文件，Intel Mac 可从源码构建。

## 核心功能

- **服务发现。** 启动时读取当前用户和系统目录中的 plist，按服务名称排列。列表会标出系统 daemon、异常退出的服务，以及配置中仍然登记但 plist 已经丢失的项目。
- **启停与恢复。** 可以分别控制服务的启用状态和运行状态。例如临时停用同步服务时，svcctl 会先记下它此前是否启用、是否正在运行，之后可以按原状态恢复。
- **进程与日志。** 服务详情汇总 PID、运行时长、CPU、常驻内存、端口和最近日志。修改服务配置后可以直接重启，再跟踪同一服务的标准错误输出。
- **代理与睡眠诊断。** 代理测试从选中进程的 TCP 监听端口发起，分别报告出口 IP 和 HTTPS 连通性。睡眠诊断查看整台 Mac 的电源断言，并列出持有断言的进程及对应的 `pmset` 原文。

## 界面预览

主屏左侧按行列出服务，右侧显示当前选中项的详情，底部列出当前模式的按键。图中 Hysteria 正在监听 `1080` 端口，最近一行日志也记录了这个监听地址。三张图均由 v0.2.0 界面使用隔离的演示数据渲染，可点击查看原图。

[![Hysteria 的服务状态、端口、进程指标、配置路径和日志](docs/images/overview-zh.png)](docs/images/overview-zh.png)

| 代理连通性测试 | 睡眠断言诊断 |
| :---: | :---: |
| [![SOCKS5 代理的出口 IP、HTTP 状态和响应时间](docs/images/proxy-zh.png)](docs/images/proxy-zh.png) | [![DemoSync 持有的睡眠断言与 pmset 原文](docs/images/power-zh.png)](docs/images/power-zh.png) |
| 所测端口为 `1080`，示例出口 IP 为 `203.0.113.42`。 | `DemoSync` 持有 `PreventUserIdleSystemSleep` 断言，阻止系统在空闲时睡眠。 |

## 安装与首次运行

发行附件随仓库访问权限提供。在 Apple Silicon Mac 上，将 [arm64 可执行文件](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64)和 [SHA256 校验清单](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt)下载到同一目录。进入该目录，校验并安装：

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.0-darwin-arm64 "$HOME/.local/bin/svcctl"
```

```sh
export PATH="$HOME/.local/bin:$PATH"
svcctl --version
svcctl
```

版本命令输出 `svcctl v0.2.0`。若希望在新终端中直接运行 `svcctl`，将上面的 `export` 行加入 `~/.zshrc`。从源码安装见[构建与目录](#构建与目录)。

配置文件缺省时使用内置默认值。用方向键选中一个熟悉的服务，按 `c` 进入 CONTROL 模式，再按 `p` 查看实际监听端口。运行时会用到 macOS 的 `launchctl`、`lsof`、`ps`、`tail`、`curl` 和 `pmset`。以普通用户启动即可，修改系统 daemon 时由 macOS 请求管理员授权。

## 服务操作

### 服务来源与状态

| 默认扫描目录 | 列表中的服务 | launchd 作用域 |
| --- | --- | --- |
| `~/Library/LaunchAgents` | 当前用户的登录代理 | `gui/<uid>` |
| `/Library/LaunchAgents` | 全局安装、随用户登录加载的代理 | `gui/<uid>` |
| `/Library/LaunchDaemons` | 系统 daemon，带有 `sys` 标记 | `system` |

列表中绿色 `●` 表示运行中，红色 `✗` 表示异常退出，黄色 `⚠` 表示登记项缺少 plist。灰色 `○` 的具体状态见右侧详情。服务停止后，可以在详情中查看 launchd 返回的非零退出码。配置中显式登记的服务和扫描发现的服务都可以操作，后者在列表中灰显。

### 快捷键与恢复点

主屏从 NORMAL 模式开始。`j/k` 或方向键移动光标，`?` 打开帮助，`Esc` 回到 NORMAL。`q` 在 JUMP 或 CONTROL 模式下返回 NORMAL，再按一次退出。按键区分大小写，主屏按 `Ctrl-C` 可直接退出。

| 模式 | 按键 | 操作 |
| --- | --- | --- |
| NORMAL | `f` / `c` | 进入 JUMP 查找服务 / 进入 CONTROL 操作选中项 |
| JUMP | `A–Z` | 按首字母定位，重复按同一大写字母可在匹配项间循环 |
| JUMP | `n` / `p` | 按名称 / PID 排序，再按一次反转顺序并保留当前选择 |
| JUMP | `Enter` | 对当前选中项进入 CONTROL |
| CONTROL | `S` / `s` / `r` | 启用并启动 / 停止 / 重启 |
| CONTROL | `a` / `d` | 启用 / 禁用。单独禁用时，已运行的进程继续运行 |
| CONTROL | `D` / `R` | 禁用并停止 / 恢复选中服务的上一个恢复点 |
| CONTROL | `p` / `t` / `l` | 查询监听端口 / 测试代理 / 跟踪日志 |
| CONTROL | `e` / `E` / `f` | 编辑服务配置 / 编辑 svcctl 配置 / 转入 JUMP |
| NORMAL、CONTROL | `H` / `P` | 显示或隐藏未登记服务 / 打开睡眠诊断 |

启动、停止、启用、禁用及禁用并停止服务前，svcctl 将该服务原先的运行状态、启用状态和 plist 路径保存到 `~/.config/svcctl/restore.json`。保存失败会中止本次操作。比如服务原先已启用但处于停止状态，按 `S` 启动它后，按 `R` 会将它停下并保持启用。恢复成功后对应记录移除，`r` 重启则保留已有恢复点。恢复点只记录状态和路径。

## 诊断与日志

| 入口 | 数据来源与操作 |
| --- | --- |
| **端口与进程** | `p` 使用 `lsof` 按当前 PID 查询 TCP LISTEN 端口。右侧将实际监听端口与配置端口分别显示，并用 `ps` 获取 CPU、常驻内存和运行时长。 |
| **代理测试** | `t` 尝试所选服务的 SOCKS5 / HTTP 代理端口。取得监听端口时优先测试实际端口，否则使用该服务登记的 `ports`，端口列表为空时才使用 `proxy` 地址。通过代理请求 `https://api.ip.sb/ip` 获取出口 IP，请求 `https://www.google.com` 检查 HTTPS 连通性。结果分别显示 HTTP 状态、耗时或错误。 |
| **日志跟踪** | `l` 首次打开 plist 的 `StandardErrorPath`，`f` 在标准错误与 `StandardOutPath` 之间切换。打开时读取最近 200 行，跟踪缓冲区最多保留 1,000 行。退出或切换日志源时结束原有跟踪。 |
| **配置编辑** | `e` 打开服务配置，`E` 打开 svcctl 的 TOML 配置。优先使用 `$EDITOR`，缺省时依次尝试 `vim` 和 `nano`。编辑期间暂停界面刷新。服务配置有改动时，按 `y`、`Y` 或回车重启，按 `n`、`N`、`Esc` 或 `q` 跳过。 |
| **睡眠诊断** | `P` 读取 `pmset -g assertions`，将睡眠断言与持有者、持续时间等原文对照展示。可取得的计划唤醒事件和电源设置分别来自 `pmset -g sched` 和 `pmset -g custom`。按 `r` 重新采集。 |

代理页按 `t` 或 `r` 重测，`q` 或 `Esc` 返回并取消进行中的测试。代理页与帮助页都支持方向键、`j/k`、`PageUp/PageDown` 和 `Home/End`。帮助页还可按空格向下翻页。日志页和睡眠诊断页用 `q` 或 `Esc` 返回。

## 配置参考

`svcctl --init` 根据当前用户的 `~/Library/LaunchAgents` 生成 `~/.config/svcctl/config.toml`。文件已存在时，命令会退出并保留原文件。在 CONTROL 中按 `E` 编辑，保存退出后重新载入配置。从外部编辑则重新启动 svcctl。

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
| `language` | `"zh"`。设为 `"en"` 切换英文，放在第一个 `[[service]]` 之前。 |
| `refresh_interval` / `log_preview_lines` | `"2s"` / `5`。分别控制状态轮询间隔和详情区最近日志的行数。 |
| `show_unregistered` | `true`。设为 `false` 后启动时只显示已登记服务。 |
| `scan_dirs` | 默认扫描[服务来源](#服务来源与状态)中的三个目录，自定义目录使用绝对路径。 |
| `exclude_prefixes` | 按 label 前缀过滤扫描到的未登记服务。默认值为 `com.apple.`、`com.google.`、`com.adobe.`、`com.microsoft.`、`com.oracle.`、`com.docker.`、`homebrew.mxcl.`。 |

`scan_dirs` 与 `exclude_prefixes` 留空或设为 `[]` 时均使用默认值。要管理一个被过滤的 Homebrew 服务，可以把它在 plist 中的真实 `Label` 填入 `[[service]].label`，其余前缀仍按原规则过滤。`H` 只切换已通过过滤的项目。

| 服务字段 | 用途 |
| --- | --- |
| `label` / `display` / `description` | 用 `label` 匹配 plist，`display` 缺省时取 label 最后一段。`description` 可替换程序识别出的组件说明。 |
| `ports` / `proxy` | 配置端口和可选代理 URL，交互测试的取值顺序见[诊断与日志](#诊断与日志)。`--selftest` 使用登记的 `proxy`。 |
| `config_path` | `e` 打开的文件。配置值优先于从服务启动参数 `-c`、`-config` 或 `--config` 识别出的路径。示例中应替换为本机文件的绝对路径。 |

## 命令行与故障排查

| 命令 | 作用 |
| --- | --- |
| `svcctl` | 使用当前配置启动终端界面 |
| `svcctl --init` | 从用户 LaunchAgents 生成初始配置 |
| `svcctl --selftest` | 输出每个服务的作用域、plist、状态、监听端口和进程指标。有 `proxy` 配置时会通过它请求 Google |
| `svcctl --power` | 在终端打印睡眠诊断结论及 `pmset` 原文 |
| `svcctl --version` / `svcctl -v` | 打印版本 |
| `svcctl --help` / `svcctl -h` | 打印命令用法 |

| 现象 | 排查方法 |
| --- | --- |
| 服务没有出现在列表中 | 先确认 plist 的目录和 `Label`，然后检查 `exclude_prefixes` 及 `H` 的显示状态。出现 `⚠` 时检查已登记的 label 是否与 plist 一致。 |
| 详情显示状态未知 | 对用户服务执行 `launchctl print "gui/$(id -u)/<label>"`，对系统 daemon 执行 `launchctl print "system/<label>"`，将占位符替换为对应 label，查看 launchd 的原始结果。 |
| 全屏日志提示缺少路径 | 首次打开时检查 plist 的 `StandardErrorPath`，并确认对应文件存在且可读。 |
| 探测到端口，代理测试却失败 | 先确认端口提供 SOCKS5 或 HTTP 代理，再分别查看出口 IP 和 Google 的响应。普通 HTTP API 即使监听 TCP 端口，也无法转发代理请求。 |

## 构建与目录

源码构建需要 Git 和 Go 1.24.2 或更高版本。在 Intel 或 Apple Silicon Mac 上，Go 默认生成与本机架构相符的可执行文件。

```sh
git clone https://github.com/zihaveaDream/svcctl.git
cd svcctl
CGO_ENABLED=0 go build -mod=readonly -o svcctl .
./svcctl --version
```

项目维护使用 OrbStack 的 Ubuntu 环境运行测试，并交叉编译 macOS arm64 产物。从 macOS 仓库根目录执行：

```sh
orb -m ubuntu -w "$PWD" /usr/local/go/bin/go test ./...
orb -m ubuntu -w "$PWD" sh -lc \
  'GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .'
file svcctl
./svcctl --help
```

在 macOS 端检查 `file` 输出为 `Mach-O 64-bit executable arm64`，运行 `./svcctl` 进入界面。测试使用模拟服务控制器和临时恢复文件，项目构建约定见 [AGENTS.md](AGENTS.md)。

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

## v0.2.0 更新

- **代理测试**增加独立结果页，可直接重测当前服务的监听端口。找到可用代理后，取消尚未完成的回退探测。
- **服务操作**在启动、停止和重启期间显示进行中状态，忽略重复提交，完成后主动刷新。单独查询端口时，界面区分正在探测、未发现监听端口、成功与失败。
- **状态刷新**按 launchd 作用域合并启用状态查询，上轮定时刷新仍在运行时跳过本轮。
- **中英文界面**支持编辑配置后直接切换语言。帮助页支持滚动，窄终端上的按键提示按宽度换行。

## 🙏 致谢

感谢 [linuxdo](https://linux.do/) 社区的交流、分享与反馈，让项目的迭代更高效。
