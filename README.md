# svcctl

[English](README.en.md) · [下载 macOS arm64 版](https://github.com/zihaveaDream/svcctl/releases/tag/v0.2.0)

svcctl 用来在终端里管理 macOS 的 launchd 服务。选中一个服务，右侧就能看到它的 PID、监听端口、配置路径和最近几行日志。比如改完本地代理的配置，选中该服务，按 `c` 进入控制模式，按 `r` 重启，再按 `t` 检查出口 IP。

![服务列表中的 Hysteria 及其监听端口、资源占用和日志](docs/images/overview-zh.png)

文中三张图均由 v0.2.0 界面使用演示数据渲染。

## 安装

**Apple Silicon Mac** 可以直接使用编译好的程序。下载[可执行文件](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/svcctl-v0.2.0-darwin-arm64)和[校验清单](https://github.com/zihaveaDream/svcctl/releases/download/v0.2.0/SHA256SUMS.txt)，放在同一目录后执行以下命令。校验通过后，程序会安装到当前用户的 `~/.local/bin` 并启动。

```sh
shasum -a 256 -c SHA256SUMS.txt &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 svcctl-v0.2.0-darwin-arm64 "$HOME/.local/bin/svcctl" &&
  "$HOME/.local/bin/svcctl"
```

如果该目录在 `PATH` 中，以后直接运行 `svcctl` 即可。**Intel Mac** 可以从源码构建，项目使用 Go 1.24.2：

```sh
git clone https://github.com/zihaveaDream/svcctl.git
cd svcctl
CGO_ENABLED=0 go build -mod=readonly -o svcctl .
./svcctl
```

## 服务管理

首次运行即可浏览服务。svcctl 扫描 `~/Library/LaunchAgents`、`/Library/LaunchAgents` 和 `/Library/LaunchDaemons`。列表中的 `sys` 表示系统 daemon，修改这类服务时，macOS 会请求管理员授权。

用方向键或 `j`、`k` 选择服务。列表较长时，按 `f` 进入 JUMP 模式，再按服务名的首字母跳转。重复按同一大写字母会选中下一个匹配项。`n` 按名称排序，`p` 按 PID 排序，再按一次可反转顺序，光标会保留在原来选中的服务上。

在主屏按 `c`（JUMP 模式下按回车）进入 CONTROL 模式。常用操作如下：

| 按键 | 操作 |
| --- | --- |
| `S` / `s` / `r` | 启用并启动 / 停止 / 重启 |
| `a` / `d` | 启用 / 禁用。单独按 `d` 会保留正在运行的进程 |
| `D` / `R` | 禁用并停止 / 恢复该服务上次保存的状态 |
| `p` / `t` | 查询当前进程的 TCP 监听端口 / 测试代理 |
| `l` | 跟踪日志，进入后按 `f` 切换 stderr 和 stdout |
| `e` / `E` | 编辑服务配置 / 编辑 svcctl 配置 |

要临时停用后台同步服务，选中它并按 `D`，需要恢复时按 `R`。svcctl 在启动、停止、启用或禁用服务前，将原先的运行状态、启用状态和 plist 路径写入 `~/.config/svcctl/restore.json`。如果保存失败，svcctl 会中止操作。恢复成功后，这条记录会被删除。`r` 重启服务时保留已有恢复点。

日志来自 plist 的 `StandardErrorPath` 和 `StandardOutPath`。全屏日志默认打开 stderr，若提示缺少日志路径，可先检查 plist 的 `StandardErrorPath`。编辑配置使用 `$EDITOR`，未设置时依次尝试 `vim`、`nano`。修改服务配置并退出编辑器后，可按 `y` 立即重启，或按 `n` 保持服务运行。

主屏按 `?` 查看全部按键。`Esc` 返回 NORMAL 模式，`q` 在 NORMAL 模式下退出。

## 代理测试与睡眠诊断

**代理测试。** 在 CONTROL 模式下按 `t`，svcctl 先查所选进程正在监听的端口，尝试通过 SOCKS5 或 HTTP 代理访问 `api.ip.sb/ip` 和 `www.google.com`。结果页列出所用代理、出口 IP、两个请求的 HTTP 状态和耗时。改完配置后，在结果页按 `t` 即可重测。

![代理测试结果，示例出口 IP 为 203.0.113.42](docs/images/proxy-zh.png)

**睡眠诊断。** 在 NORMAL 或 CONTROL 模式下按 `P`，可以查看哪些进程持有阻止睡眠的断言。下图的 DemoSync 正在传输数据，持有 `PreventUserIdleSystemSleep` 断言。页面保留了对应的 `pmset` 原文，传输结束后按 `r` 刷新即可查看断言是否释放。在终端运行 `svcctl --power` 也能查看诊断结果。

![睡眠诊断中的 DemoSync 进程及其 pmset 断言](docs/images/power-zh.png)

## v0.2.0 更新

- 启动、停止和重启期间显示操作进度，重复按键只提交一次。操作完成后立即刷新服务状态。
- 后台轮询合并同一作用域的启用状态查询，上一轮还在执行时会跳过本次定时刷新。
- 代理结果页支持原地重测。找到可用代理后会取消其余待完成的探测。单独按 `p` 查端口时，界面也会区分未发现监听端口和查询失败。
- 界面支持中英文。在 CONTROL 模式下按 `E` 修改 `language`，保存并退出编辑器后即刻切换。

## 配置

要给常用服务起别名或指定配置路径，先运行 `svcctl --init`。它根据当前用户的 LaunchAgents 生成 `~/.config/svcctl/config.toml`，文件已存在时保留原件。下面以本地代理为例，`label` 填 plist 中的 `Label`，`config_path` 填服务配置文件的绝对路径。

```toml
language = "zh"
refresh_interval = "2s"
log_preview_lines = 5
show_unregistered = true

[[service]]
label = "org.example.hysteria"
display = "Hysteria"
description = "本地 SOCKS5 代理"
config_path = "/Users/demo/.config/hysteria/client.yaml"
ports = [1080]
proxy = "socks5h://127.0.0.1:1080"
```

示例中的四个顶层字段均为默认值，放在第一个 `[[service]]` 之前。`refresh_interval` 控制状态刷新周期，`log_preview_lines` 控制详情区的日志行数。英文界面使用 `language = "en"`。如果从外部编辑配置，重新启动 svcctl 即可载入。

- **服务列表。** `scan_dirs` 可指定其他 plist 目录。`exclude_prefixes` 默认过滤 `com.apple.`、`com.google.`、`com.adobe.`、`com.microsoft.`、`com.oracle.`、`com.docker.` 和 `homebrew.mxcl.`。这两个数组省略或留空时均使用默认值。
- **登记服务。** 要显示某个被前缀过滤的服务，把它的 label 写入 `[[service]]` 即可。扫描到但未登记的服务在列表中灰显，在 NORMAL 或 CONTROL 模式下按 `H` 可切换显示。`show_unregistered = false` 会在启动时隐藏这些项目。已登记但找不到 plist 的服务标为 `⚠`。
- **代理端口。** 实际监听端口优先于配置。获取不到监听端口时，svcctl 先尝试该服务的 `ports`，再使用 `proxy` 作为无端口时的回退地址。
- **服务描述与编辑。** 省略 `display` 时使用 label 的最后一段。`description` 可以覆盖自动识别的说明。svcctl 也会从服务启动参数的 `-c` 或 `--config` 识别配置路径，显式填写的 `config_path` 优先。

运行 `svcctl --selftest` 可将服务状态、端口和进程资源用量打印到终端。对填写了 `proxy` 的服务，该命令还会通过代理请求 Google。使用 `svcctl --version` 查看版本，`svcctl --help` 查看命令列表。

## 🙏 致谢

感谢 [linuxdo](https://linux.do/) 社区的交流、分享与反馈，让项目的迭代更高效。
