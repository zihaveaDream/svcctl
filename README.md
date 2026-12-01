<div align="center">

# svcctl

**把 macOS 后台服务，变成看得见、管得住的一屏。**

状态 · 启停 · 日志 · 代理测试 · 睡眠诊断

![macOS](https://img.shields.io/badge/platform-macOS-111827?logo=apple)
![Go](https://img.shields.io/badge/Go-1.24.2%2B-00ADD8?logo=go&logoColor=white)
![Version](https://img.shields.io/badge/version-0.2.0-22c55e)

**简体中文** | [English](README.en.md)

[获取 macOS 发行版](https://github.com/zihaveaDream/svcctl/releases)

[开始体验](#-开始体验) · [界面预览](#-界面预览) · [功能增强](#-已经落地的功能增强) · [快捷键](#-键盘操作) · [反馈问题](https://github.com/zihaveaDream/svcctl/issues)

</div>

服务还在跑吗？哪个端口在监听？代理有没有通？为什么 Mac 一直不睡？

`svcctl` 是面向 macOS `launchd` 的终端服务管理器。打开它，就能在同一界面查看服务状态、PID、CPU、内存、监听端口和最近日志；需要操作时，按 `c` 进入控制模式，完成启停、重启、诊断和配置编辑。无需反复查找 plist、拼接 `launchctl` 命令、切换多个终端窗口。

适合用 launchd 管理代理客户端、本地开发服务、同步任务和常驻工具的 Mac 用户。使用 Go、[Bubble Tea](https://github.com/charmbracelet/bubbletea) 与 [Lip Gloss](https://github.com/charmbracelet/lipgloss) 构建。

## 📸 界面预览

下图来自 **v0.2.0 实际 UI 渲染器的画面捕获**，使用隔离的演示数据，再栅格化为终端风格 PNG；不是本机服务截图。用户名 `demo`、`org.example.*` 服务、PID、日志和诊断结果均为示例，出口 IP 使用文档示例地址 `203.0.113.42`，不代表实际测速或网络结果。

### 服务状态、资源占用、日志，一屏掌握

![svcctl 中文主界面：服务列表、详情、资源占用与 CONTROL 快捷键](docs/images/overview-zh.png)

左侧定位服务，右侧查看详情，底部直接提示当前模式可用的按键。用户服务与系统 daemon 有明确的作用域区分。

### 代理通没通，直接看结果

![svcctl 中文代理测试：出口 IP、HTTP 状态与耗时](docs/images/proxy-zh.png)

选中服务后按 `c` → `t`，优先发现该进程实际监听的端口，尝试 SOCKS5 / HTTP 代理，显示出口 IP、Google HTTPS 检查、耗时与错误。结果页按 `t` 或 `r` 即可重测。

### Mac 不肯睡，先看谁在阻止

![svcctl 中文耗电诊断：睡眠断言解释与 pmset 原文](docs/images/power-zh.png)

按 `P` 查看睡眠断言的人类可读解释，并保留 `pmset` 原文供核对。它提供排查线索，不是每个应用的精确功耗计量工具。

## ✨ 已经落地的功能增强

v0.2.0 改进了代理诊断和服务操作反馈。下表也列出了日常管理中可以搭配使用的功能。

| 增强 | 你能用它做什么 |
| --- | --- |
| **用户与系统服务统一查看** | 扫描用户 LaunchAgents、全局 LaunchAgents、系统 LaunchDaemons；系统操作走 macOS 管理员授权 |
| **NORMAL / JUMP / CONTROL 三种模式** | 浏览、首字母定位与服务操作分开；底部提示随模式变化，快捷键不用硬记 |
| **操作前保存恢复点** | 启动、停止、启用、禁用、禁用并停止之前记录状态；按 `R` 恢复最近一次记录 |
| **更明确的操作反馈** | 启停和重启显示进行中状态，防止重复提交，完成后主动刷新 |
| **更稳的后台刷新** | 合并启用状态查询，避免周期轮询重叠堆积 |
| **按实际端口测试代理** | 无需先填写 `proxy`；优先使用选中服务的监听端口，成功后取消仍在等待的慢速回退探测 |
| **端口探测有结果反馈** | 按 `p` 后区分探测中、未发现端口、成功与失败 |
| **日志与配置就在手边** | 最近日志预览、全屏 stdout / stderr 跟踪、前台编辑器，以及修改服务配置后的重启确认 |
| **睡眠 / 耗电诊断** | 汇总 `pmset` 断言、计划事件和电源设置，先展示解释，再展示原文 |
| **中英双语与终端适配** | 中文默认、英文可选；提示按宽度换行，排序保留当前选择，帮助页支持滚动 |

## 🚀 开始体验

### 在 Apple Silicon Mac 上运行

从 [v0.2.0 Release](https://github.com/zihaveaDream/svcctl/releases/tag/v0.2.0) 下载 [Apple Silicon 可执行文件](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64) 和 [SHA256 校验清单](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt)。将两个文件放进同一目录，在该目录执行：

```sh
shasum -a 256 -c SHA256SUMS.txt &&
chmod +x svcctl-v0.2.0-darwin-arm64 &&
./svcctl-v0.2.0-darwin-arm64
```

如果使用 Intel Mac 或暂时无法获取附件，可以从源码构建。

### 下载源码并构建

需要 macOS、Git 和支持 `go.mod` 所声明版本的 Go 工具链（当前为 **Go 1.24.2**）。运行时使用 macOS 的 `launchctl`、`lsof`、`ps`、`curl`、`tail` 和 `pmset`。

```sh
git clone https://github.com/zihaveaDream/svcctl.git
cd svcctl
CGO_ENABLED=0 go build -mod=readonly -o svcctl .
./svcctl
```

Go 会为当前 Mac 的架构生成二进制。

可选：安装到用户 PATH，无需 `sudo`：

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 svcctl "$HOME/.local/bin/svcctl"
export PATH="$HOME/.local/bin:$PATH"
svcctl --version
```

将上面的 `export PATH=...` 加入 `~/.zshrc` 后，新终端也能直接使用 `svcctl`。

<details>
<summary>维护者使用 OrbStack Ubuntu 交叉编译</summary>

在 macOS 的仓库根目录执行，要求 Ubuntu 内存在 `/usr/local/go/bin/go`，并可访问共享目录：

```sh
orb -m ubuntu -w "$PWD" sh -lc \
  'GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .'
file svcctl
./svcctl --help
```

产物应为 `Mach-O 64-bit executable arm64`；在 macOS 上运行，不在 Ubuntu 中运行。维护者的构建环境约定见 [AGENTS.md](AGENTS.md)。

</details>

### 第一次打开，试试这几步

1. 运行 `svcctl`。没有配置文件也能启动，自动扫描默认目录。
2. 用 `j/k` 或方向键选中一个你熟悉的服务，查看状态与日志预览。
3. 按 `c` 进入 CONTROL，按 `p` 探测端口；如果它是代理服务，再按 `t` 测试连通性。
4. 按 `q` 返回；在主屏按 `P` 查看睡眠诊断，按 `?` 查完整帮助。

需要友好名称、描述或更多配置时，再运行 `svcctl --init`。它只从 `~/Library/LaunchAgents` 生成初始配置，**不会覆盖已有文件**，也不会创建或安装服务。

## ⌨️ 键盘操作

主屏初始为 **NORMAL**：`f` 进入 **JUMP**，`c` 进入 **CONTROL**。大小写有区别，例如 `S` 启动、`s` 停止，`p` 探测端口、`P` 耗电诊断。

| 模式 | 按键 | 动作 |
| --- | --- | --- |
| 主屏通用 | `j/k`、`↓/↑` | 选择服务 |
| 主屏通用 | `?` / `Esc` | 打开帮助 / 返回 NORMAL |
| 主屏通用 | `q` | JUMP / CONTROL 返回 NORMAL；NORMAL 中退出 |
| 全局 | `Ctrl-C` | 退出 |
| NORMAL | `f` / `c` | 进入 JUMP / CONTROL |
| NORMAL、CONTROL | `H` / `P` | 显示或隐藏未登记服务 / 耗电诊断 |
| JUMP | `A-Z` | 按首字母跳转；重复按同一字母循环匹配。大写避开保留功能键 |
| JUMP | `n` / `p` | 按名称 / PID 排序；再次按下反转，保留当前选择 |
| JUMP | `Enter` | 进入 CONTROL |
| CONTROL | `S` / `s` / `r` | 启动 / 停止 / 重启 |
| CONTROL | `a` / `d` / `D` | 启用 / 禁用 / 禁用并停止 |
| CONTROL | `R` | 恢复此服务最近保存的状态 |
| CONTROL | `p` / `t` | 探测 TCP LISTEN 端口 / 测试代理 |
| CONTROL | `l` | 全屏日志 |
| CONTROL | `e` / `E` | 编辑服务配置 / svcctl 配置 |
| CONTROL | `f` | 进入 JUMP |

**子页面：**

| 页面 | 按键 |
| --- | --- |
| 代理结果 | `t/r` 重测；`j/k`、方向键、`PageUp/PageDown`、`Home/End` 滚动；`q/Esc` 返回并取消待完成测试 |
| 全屏日志 | `f` 切换 stdout / stderr；`q/Esc` 返回 |
| 耗电诊断 | `r` 刷新；`q/Esc` 返回 |
| 帮助 | `j/k`、方向键、`PageUp/PageDown`、`Home/End` 滚动，空格下一页；`q/Esc/?` 或其他非滚动键返回 |
| 服务配置修改后 | `y/Y/Enter` 重启；`n/N/Esc/q` 跳过 |

## 🧭 理解服务状态

| 标记 | 含义 |
| --- | --- |
| `●` 绿色 | 正在运行，有 PID |
| `○` 灰色 | 当前未运行；详情区进一步显示状态 |
| `✗` 红色 | 异常退出 |
| `⚠` 黄色 | 已在配置中登记，但未找到对应 plist |

**登记不是加载：** `registered` 指服务写在 svcctl 的 `[[service]]` 中；`unregistered` 指仅从 plist 扫描发现，列表中灰显。它与 launchd 是否加载、服务是否运行不是同一个概念。

**启用不是启动：** `a` 改变 enabled 状态，`S` 执行启动；`d` 不保证立即关闭正在运行的进程，要一起关闭请用 `D`。

**恢复点有边界：** `S/s/a/d/D` 在执行前保存 running、enabled 与 plist 路径，保存失败会中止操作；`r` 重启不保存恢复点。`R` 恢复成功后删除记录。恢复点不备份 plist 或服务配置内容，也不是完整历史快照。

## ⚙️ 配置

默认路径：`~/.config/svcctl/config.toml`。无需配置即可启动；顶层字段可省略。

```toml
language = "zh"
refresh_interval = "2s"
log_preview_lines = 5
show_unregistered = true

[[service]]
label = "org.example.hysteria"
display = "Hysteria"
description = "我的代理客户端"
ports = [1080]
proxy = "socks5h://127.0.0.1:1080"
config_path = "/Users/demo/.config/hysteria/client.yaml"

[[service]]
label = "org.example.api"
display = "Local API"
ports = [8080]
```

示例 label 和路径需要替换成自己的实际值。`[[service]]` 只补充元数据，不会安装服务。自定义路径请填写完整路径，不要依赖 `~` 或环境变量自动展开。

### 顶层字段

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `language` | `"zh"` | `"zh"` 中文、`"en"` 英文；其他值报错 |
| `refresh_interval` | `"2s"` | 状态轮询周期；建议至少 `1s` |
| `log_preview_lines` | `5` | 详情区日志预览行数 |
| `show_unregistered` | `true` | 是否显示未登记服务；可用 `H` 临时切换 |
| `scan_dirs` | 下列三个目录 | 自定义 plist 扫描目录；省略或空数组均使用默认值 |
| `exclude_prefixes` | 见下文 | 按 label 前缀过滤未登记服务；省略或空数组均使用默认值 |

默认扫描 `~/Library/LaunchAgents`、`/Library/LaunchAgents`、`/Library/LaunchDaemons`；其中默认用户目录由程序按当前 HOME 生成。

默认排除前缀：`com.apple.`、`com.google.`、`com.adobe.`、`com.microsoft.`、`com.oracle.`、`com.docker.`、`homebrew.mxcl.`。**显式登记在 `[[service]]` 中的服务不受前缀过滤影响。** `H` 只控制已进入列表的未登记服务，不能找回被前缀过滤的项目。想显示某项时，显式登记它或调整前缀列表。

### `[[service]]` 字段

| 字段 | 用途 |
| --- | --- |
| `label` | 对应 plist 中的真实 launchd label，每个登记项应填写 |
| `display` | 友好名称；省略时取 label 的最后一段 |
| `description` | 自定义描述，覆盖自动识别结果 |
| `ports` | 期望端口，用于展示和无实际监听端口时的代理测试回退 |
| `proxy` | 可选代理 URL；供 `--selftest` 使用，交互测试无可用端口时也会回退到它 |
| `config_path` | 按 `e` 打开的配置；也可从 plist 的 `-c` / `--config` 参数识别 |

代理测试 `t` 的优先级是：**当前服务的实际 TCP 监听端口 → 当前服务的 `ports` → 当前服务的 `proxy`**。不借用其他服务的代理配置。匹配本地实际端口的已配置 URL 可保留协议与认证信息。测试会向 `https://api.ip.sb/ip` 和 `https://www.google.com` 发起请求。

切换英文：把 `language = "en"` 放在第一个 `[[service]]` **之前**。在 CONTROL 中按 `E` 修改，保存退出后应用配置；从外部修改则重启 svcctl。服务名称、描述、日志原文不会自动翻译。

编辑器使用 `$EDITOR`，未设置时尝试 `vim`，再回退 `nano`。前台编辑期间 TUI 暂停刷新。

## 🛠️ 命令与排查

| 命令 | 用途 |
| --- | --- |
| `svcctl` | 启动交互界面 |
| `svcctl --init` | 从用户 LaunchAgents 生成配置；已有配置时拒绝覆盖 |
| `svcctl --selftest` | 输出扫描、状态、端口及已配置代理的 curl 诊断；会查询真实服务并可能访问外网 |
| `svcctl --power` | 输出睡眠 / 耗电诊断及 pmset 原文 |
| `svcctl --version` / `svcctl -v` | 查看版本 |
| `svcctl --help` | 查看用法 |

**找不到服务？** 确认 plist 位于扫描目录、后缀为 `.plist`；检查前缀过滤及 `H` 状态。登记项的 label 必须与 plist 一致。缺少 plist 的登记项会保留并标记为 missing。

**状态未知？** 查看 plist 路径、作用域和权限。可只读查询 `launchctl print "gui/$(id -u)/<label>"`；系统 daemon 使用 `launchctl print "system/<label>"`。不要仅凭 unknown 就判断需要重启。

**没有日志？** 日志依赖 plist 的 `StandardOutPath` / `StandardErrorPath`。全屏日志首次打开默认选 stderr；缺少该路径时会提示错误。svcctl 不自行生成服务日志，也不读取 macOS Unified Logging。

**代理测试失败？** 先确认当前服务运行且提供 SOCKS5 / HTTP 监听，再检查上游连接和目标站点可达性；普通 HTTP API 端口并不等于 HTTP 代理。

**系统服务操作？** LaunchDaemons 的变更通过 macOS 管理员授权弹窗执行。程序管理已有的 launchd 项目，不是通用进程管理器，也不提供 plist 创建向导。退出不会使 svcctl 留驻后台。

提交问题时请附版本、macOS 版本、复现步骤及脱敏后的错误。分享 `--selftest`、配置或截图前，移除真实路径、代理凭据、出口 IP 等信息。

## 🤝 参与项目

欢迎通过 [Issues](https://github.com/zihaveaDream/svcctl/issues) 提交使用反馈，通过 Pull Request 改进代码、文档与翻译。开发约定、Orb Ubuntu 构建步骤及测试隔离注意事项见 [AGENTS.md](AGENTS.md)。

## 🙏 致谢

感谢 [linuxdo](https://linux.do/) 社区的交流、分享与反馈，让项目的迭代更高效。
