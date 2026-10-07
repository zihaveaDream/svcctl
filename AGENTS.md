# 仓库协作指南

本文件适用于整个 `svcctl` 仓库。沟通与文档默认使用中文；Go 标识符、命令和已有界面术语沿用项目风格。

## 项目概况

`svcctl` 是 macOS 的 launchd 服务终端管理器，使用 Go、Bubble Tea 和 Lip Gloss，支持用户及全局 LaunchAgents、系统 LaunchDaemons、日志、代理探测和耗电诊断。

- Go 版本以 `go.mod` 为准，当前声明为 `1.24.2`，模块名为 `svcctl`。
- 实际行为以当前代码和测试为准。`docs/superpowers/` 保存早期设计与实施计划，部分内容已过时，例如“不管理系统 daemon”和旧版 Go 要求。
- README 的主屏键位说明尚未完整反映模式切换；核对 `internal/ui/modes.go`、`help.go` 和相关测试，不要根据旧说明移除现有行为。

## 代码导航

| 路径 | 职责 |
| --- | --- |
| `main.go`、`cmd_*.go` | CLI 参数分发、初始化、诊断和 TUI 组装 |
| `internal/config/` | TOML 配置、默认值和读写 |
| `internal/discover/` | plist 扫描、解析、描述与配置合并 |
| `internal/launchd/` | `Controller` 接口、真实 launchctl 实现、模拟控制器及输出解析 |
| `internal/restore/` | 恢复点 JSON 存储 |
| `internal/probe/` | lsof 端口、ps 进程指标和 curl 代理探测 |
| `internal/logtail/` | tail 子进程和可取消的日志流 |
| `internal/power/` | pmset 输出采集与人类可读诊断 |
| `internal/ui/` | Bubble Tea 状态、消息、操作模式、布局、日志和编辑器 |

测试与实现放在同一个包中，使用 `*_test.go`；解析样本放在各包的 `testdata/`。

## 构建与验证

### 编译环境（2026-09-04 已验证）

- 当前宿主机为 macOS arm64，未找到本机 Go 工具链，不能直接执行 `go build` 或 `make build`。这是当前工具链配置的限制，不应据此认定项目只能在 Linux 上构建。
- 可用编译器位于 OrbStack 的 `ubuntu` 虚拟机：`/usr/local/go/bin/go`，版本为 `go1.24.2 linux/arm64`。该路径未包含在已检查的非交互式 shell PATH 中，因此构建命令使用绝对路径。
- **按用户要求，后续编译严格使用 Orb Ubuntu 环境**：显式指定 `orb -m ubuntu`，不要依赖 Orb 默认虚拟机，不要改用 macOS 本机 Go、其他容器或其他虚拟机。环境不可用时报告原因，不自动切换编译环境。
- 编译目标固定为当前宿主机的 `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0`，除非用户明确要求其他目标。Ubuntu 是编译环境，产物必须是 macOS Mach-O，不能用 Linux ELF 覆盖项目二进制。

在 macOS 终端执行以下已验证命令，实际 Go 编译发生在 Ubuntu 中：

```sh
orb -m ubuntu -w /Users/r3d/App/svcctl sh -lc \
  'GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .'
```

`/Users/r3d/App/svcctl` 在 Ubuntu 中可作为共享项目目录访问，产物直接写入宿主机的 `/Users/r3d/App/svcctl/svcctl`，无需另行复制。

编译后在 **macOS 宿主机** 的项目根目录验证：

```sh
file svcctl
./svcctl --help
```

本次验证结果为 `Mach-O 64-bit executable arm64`，`--help` 正常退出。不要在 Ubuntu 中运行这个 macOS 二进制；交互式 TUI 也在宿主机运行。

### 开发命令

以下 Go / Make 命令均在上述 Ubuntu 共享项目目录中执行；使用 `make` 前确保其 PATH 包含 `/usr/local/go/bin`。宿主机不直接运行 `make run`，因为该目标会尝试在宿主机编译。

| 命令 | 用途 |
| --- | --- |
| `CGO_ENABLED=0 make build GOOS=darwin GOARCH=arm64` | 在 Ubuntu 编译根目录 `svcctl`；优先使用上方完整 Orb 命令 |
| `CGO_ENABLED=0 make build GOOS=darwin GOARCH=amd64` | 仅在用户要求 Intel macOS 产物时使用 |
| `make test` 或 `/usr/local/go/bin/go test ./...` | 运行测试；先处理下述 UI 测试的存储隔离问题 |
| `/usr/local/go/bin/go test ./internal/config ./internal/discover` | 按本次改动选择相关包验证 |
| `make test-integration` | 执行 `go test -tags=integration ./...`；当前没有 integration 标签专用测试 |
| `make fmt` | 对所有包执行 `go fmt`；小改动优先只格式化修改的 Go 文件 |

- Go 代码修改后，格式化修改的文件，运行相关测试并按影响范围执行构建；纯文档修改检查内容和 `git diff --check` 即可。
- **现有测试副作用**：`internal/ui/modes_test.go` 中的 `TestControlMode_RunsServiceControlKeys` 会执行 `cmdStart()`，其测试辅助函数未隔离默认恢复存储，可能写入 `~/.config/svcctl/restore.json`。运行该测试或全量测试前，应在测试实例上将 `app.restoreStore` 替换为 `restore.New(filepath.Join(t.TempDir(), "restore.json"))`。仅注入模拟控制器不能隔离文件写入。
- 普通服务控制测试使用 `launchd.NewFake()`；文件写入测试使用临时目录。解析和命令参数测试使用固定样本，避免依赖真实服务状态或外网。
- `internal/logtail` 的测试会启动本机 `tail`。构建通过不代表 macOS 服务操作已经验证；交付时说明实际运行的检查及未验证部分。

## 实现约定

- 保持现有包职责，优先复用现有依赖。错误附带操作上下文，需要保留错误链时使用 `%w`。
- 服务操作经由 `launchd.Controller`，保持真实实现与 `FakeController` 的行为一致。传递完整 `Target`，区分用户 `gui/<uid>` 与系统 `system` domain；恢复记录使用 `Target.Key()`。
- 保留 enabled 与 running 的独立语义。已有启动、停止、启用、禁用及禁用并停止操作在执行前保存恢复点，保存失败即中止；恢复成功后才删除记录。当前重启操作不保存恢复点。
- 恢复“已禁用但仍运行”的服务时，保留先启动、再禁用的顺序。恢复点记录运行状态、启用状态和 plist 路径，不备份 plist 内容。
- 配置合并时，显式登记的服务不受 `exclude_prefixes` 排除；配置元数据覆盖扫描结果；缺少 plist 的登记项保留为 `Missing`；不存在的扫描目录可以跳过。
- 修改配置字段时同步维护默认值、TOML 读写和 README。注意 `show_unregistered` 区分缺省与显式 `false`，当前空的 `scan_dirs`、`exclude_prefixes` 也会触发默认值。
- UI 新增耗时 I/O 使用 `tea.Cmd`，通过消息回到 `Update` 更新状态，避免阻塞渲染或从后台直接修改模型；前台编辑器沿用 `tea.ExecProcess`。
- 保留 NORMAL、JUMP、CONTROL 模式边界：NORMAL 的 `f` 进入 JUMP，`c` 进入 CONTROL；服务控制快捷键在 CONTROL 中执行。修改按键时同步帮助、模式提示和 README，排序后保持原选中的服务。
- 终端布局使用显示宽度而非字节长度，注意中文、ANSI 样式、窄窗口和固定屏幕高度。日志保留有界缓冲，退出或切换日志源时取消旧流。

## 本机环境与交付

- 用户配置位于 `~/.config/svcctl/config.toml`，恢复记录位于 `~/.config/svcctl/restore.json`。测试数据不要使用这些真实路径，也不要把个人配置和日志加入仓库。
- `svcctl --init` 会创建用户配置，已有配置时拒绝覆盖；`--selftest` 会查询本机服务，并为配置了代理的服务发起 curl 请求，不能当作离线单元测试。
- 仅在任务涉及实际服务操作时使用真实启停、禁用或恢复命令；系统 daemon 变更沿用现有管理员授权流程。常规源码或文档验证使用构建、样本和模拟控制器。
- 根目录 `svcctl` 是被 Git 忽略的构建产物。提交聚焦于任务相关源码、测试与文档，保留用户已有修改；不要为无关改动重写历史设计文档或更新依赖。
- 完成后简要说明改动、验证结果与仍存在的限制；未执行的测试不要描述为通过。
