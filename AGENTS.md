# 仓库协作指南

本文件适用于整个 `svcctl` 仓库。沟通与文档默认使用中文。Go 标识符、命令和已有界面术语沿用项目风格。

## 项目概况

`svcctl` 是 macOS 的 launchd 服务终端管理器，使用 Go、Bubble Tea 和 Lip Gloss，支持用户及全局 LaunchAgents、系统 LaunchDaemons、日志、代理探测和耗电诊断。

- Go 版本以 `go.mod` 为准，当前声明为 `1.24.2`，模块名为 `svcctl`。
- 版本以 [internal/buildinfo/version.go](internal/buildinfo/version.go) 为准。参阅 [v0.2.1 设计与验收记录](docs/superpowers/specs/20261212-svcctl-v0.2.1-design.md)。`docs/superpowers/` 中 2026-05-11 的两份资料记录最初方案，当前行为以代码和测试为准。
- 用户文档分为[中文版](README.md)与[英文版](README.en.md)。修改按键时，对照 `internal/ui/modes.go`、`internal/ui/help.go` 和 `internal/ui/modes_test.go`，同步两份 README 的模式、按键与操作结果。日志、耗电、代理及查找页还要核对各自的按键处理函数。界面图沿用[隔离数据采集方式](docs/images/README.md)。

## 代码导航

| 路径 | 职责 |
| --- | --- |
| `main.go`、`cmd_*.go` | CLI 参数分发、初始化、诊断和 TUI 组装 |
| `internal/config/` | TOML 配置、默认值和读写 |
| `internal/discover/` | plist 扫描、解析、描述与配置合并 |
| `internal/launchd/` | `Controller` 接口、真实 launchctl 实现、模拟控制器及输出解析 |
| `internal/restore/` | 恢复点校验、跨进程锁、原子写入及条件删除 |
| `internal/probe/` | lsof 端口、ps 进程指标和 curl 代理探测 |
| `internal/logtail/` | tail 子进程和可取消的日志流 |
| `internal/power/` | pmset 输出采集与人类可读诊断 |
| `internal/ui/` | `app.go` 分派消息，`selection.go` 管理选择与筛选，`refresh.go` 和 `details.go` 接收异步结果，`operations.go` 编排服务变更，`log_session.go` 管理日志会话 |

测试与实现放在同一个包中，使用 `*_test.go`。解析样本放在各包的 `testdata/`。

## 构建与验证

### 编译环境

维护者构建固定使用 OrbStack 的 `ubuntu` 虚拟机，命令中显式指定 `orb -m ubuntu`，并用绝对路径 `/usr/local/go/bin/go` 调用编译器。环境不可用时报告原因，不自动切换到本机 Go、其他容器或虚拟机。默认目标为 macOS Apple Silicon（`darwin/arm64`），其他架构按用户要求构建。

在 macOS 终端进入当前 Worktree 根目录。使用 Ubuntu 已有的 Go 和模块缓存，临时文件放在该工作区的 `.tmp/v021-test/`。

```sh
mkdir -p .tmp/v021-test &&
orb -m ubuntu -w "$PWD" sh -lc '
  export GOTOOLCHAIN=local GOPROXY=off
  export TMPDIR="$PWD/.tmp/v021-test" GOTMPDIR="$PWD/.tmp/v021-test"
  GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 /usr/local/go/bin/go build -mod=readonly -o svcctl .
'
```

Ubuntu 通过共享目录将产物写入仓库根目录的 `svcctl`。

编译完成后，在 **macOS 宿主机** 的同一目录验证架构、版本与用法。

```sh
file svcctl &&
./svcctl --version &&
./svcctl --help
```

默认构建的预期结果为 `Mach-O 64-bit executable arm64`。在 macOS 上核对版本、帮助与交互界面。

### 测试与文档检查

全量验证使用与构建相同的工作目录和工具链。每个命令成功后才进入下一项，失败时保留退出码与原始日志。

```sh
mkdir -p .tmp/v021-test &&
orb -m ubuntu -w "$PWD" sh -lc '
  export GOTOOLCHAIN=local GOPROXY=off
  export TMPDIR="$PWD/.tmp/v021-test" GOTMPDIR="$PWD/.tmp/v021-test"
  /usr/local/go/bin/go test -mod=readonly -count=1 -cover ./... &&
  /usr/local/go/bin/go vet -mod=readonly ./... &&
  /usr/local/go/bin/go test -mod=readonly -race -count=1 ./...
'
```

- 触及并发和控制流程时，复跑 [v0.2.1 专项与基准](docs/superpowers/specs/20261212-svcctl-v0.2.1-design.md) 中对应场景。`internal/ui/workflow_test.go` 通过临时 TOML、plist、模拟控制器和恢复文件覆盖跨模块流程。
- 修改 README、CLI 或界面帮助后，从仓库根目录执行以下定向检查，并人工核对操作结果、链接、截图与版本。静态关键字断言只检查部分入口。

```sh
mkdir -p .tmp/v021-test &&
orb -m ubuntu -w "$PWD" sh -lc '
  export GOTOOLCHAIN=local GOPROXY=off
  export TMPDIR="$PWD/.tmp/v021-test" GOTMPDIR="$PWD/.tmp/v021-test"
  /usr/local/go/bin/go test -mod=readonly -count=1 -run "TestCLI_|TestReadmeAndHelp|TestHelp_|TestKeyHints_" . ./internal/ui
' &&
git diff --check
```

### 开发命令

以下 Go / Make 命令均在上述 Ubuntu 共享项目目录中执行。使用 `make` 前确保其 PATH 包含 `/usr/local/go/bin`。宿主机不直接运行 `make run`，因为该目标会尝试在宿主机编译。

| 命令 | 用途 |
| --- | --- |
| `CGO_ENABLED=0 make build GOOS=darwin GOARCH=arm64` | 在 Ubuntu 编译根目录 `svcctl`。优先使用上方完整 Orb 命令 |
| `CGO_ENABLED=0 make build GOOS=darwin GOARCH=amd64` | 仅在用户要求 Intel macOS 产物时使用 |
| `make test` 或 `/usr/local/go/bin/go test ./...` | 在 Ubuntu 中运行全量测试 |
| `/usr/local/go/bin/go test ./internal/config ./internal/discover` | 按本次改动选择相关包验证 |
| `make test-integration` | 执行 `go test -tags=integration ./...`。当前没有 integration 标签专用测试 |
| `make fmt` | 对所有包执行 `go fmt`。小改动优先只格式化修改的 Go 文件 |

- Go 代码修改后，格式化修改的文件，运行相关测试并按影响范围执行构建。纯文档修改检查内容和 `git diff --check`。涉及 README 或帮助时，按上方流程增加定向测试。
- 服务控制测试同时隔离 launchd 和恢复文件。`internal/ui/modes_test.go` 的 `testModeApp` 接受 `launchd.NewFake()`，并把 `app.restoreStore` 指向 `t.TempDir()` 下的 `restore.json`。新增服务操作测试可复用该辅助函数。直接调用 `NewApp` 时，在任何摘要读取和服务操作之前指定临时存储。涉及后台任务的测试用 `t.Cleanup(app.Close)` 回收资源。
- 文件写入测试使用临时目录。解析和命令参数测试使用固定样本，避免依赖真实服务状态或外网。
- `internal/logtail` 的测试会启动本机 `tail`。交付时分别列出 Ubuntu 测试、macOS 构建与宿主机实测范围。

## 实现约定

- 保持现有包职责，优先复用现有依赖。错误附带操作上下文，需要保留错误链时使用 `%w`。
- `launchd.Controller` 和 `FakeController` 使用完整 `Target`。内部缓存和恢复记录统一按 `Target.Key()` 访问，`user/<label>` 调用时展开为 `gui/<uid>/<label>`，系统目标使用 `system/<label>`。保留 `Snapshotter` 及单项后备路径。批量查询每个域读取一次禁用表，同时最多执行四个服务查询。
- 分别保留 `Loaded`、`State`、`Enabled`、`EnabledKnown` 及查询错误。`S`、`s`、`a`、`d`、`D` 在目标锁内核验来源并重新查询，状态未知或恢复点保存失败即中止。`r` 校验来源且保留原记录。变更后的回读与正常轮询分开计数。
- `R` 在目标锁内重读记录并按 `launchd.RestoreVerified` 核验。恢复已禁用且运行的服务时，先确认进程运行，再按需禁用。恢复为停止状态时保留已在等待触发的任务。恢复点保存启用状态、运行状态和路径，文件内容另行备份。
- 跨进程互斥按目标锁、存储锁的顺序获取。`PutContext` 和 `DeleteIfUnchangedContext` 持有同目录的存储锁时重读数据，支持取消等待。授权和服务命令期间释放存储锁。状态核验成功后才按原记录及 `saved_at` 条件删除。稳定锁文件供多个实例复用。
- 初次加载和重载共用 `discover.Load`。仅在启动或自检时遇到配置文件不存在才回退到默认值。显式登记豁免 `exclude_prefixes`，唯一匹配时应用元数据。跨域重名保留两行并暂停覆盖，同域来源冲突或加载错误阻止操作，缺少 plist 的登记项标为 `Missing`。扫描目录不存在时跳过，其余读取错误返回调用方。
- 修改配置字段时同步维护默认值、TOML 读写和双语 README。注意 `show_unregistered` 区分缺省与显式 `false`，当前空的 `scan_dirs`、`exclude_prefixes` 也会触发默认值。
- UI 新增耗时 I/O 使用 `tea.Cmd`，通过消息回到 `Update` 更新状态，避免阻塞渲染或从后台直接修改模型。前台编辑器沿用 `tea.ExecProcess`。异步任务捕获独立输入，接收时校验配置版本、目标和请求序号，进程数据还要核对 PID。`Run` 结束后由 `App.Close` 取消任务并等待回收。
- 保留 NORMAL、JUMP、CONTROL 模式边界。在 NORMAL 按 `f` 进入 JUMP，按 `c` 进入 CONTROL。服务控制快捷键在 CONTROL 中执行。修改按键时同步帮助、模式提示和 README，排序和重载后优先保留原选中目标。查找输入状态单独处理输入的文字，空集使用 `selected = -1`。只有可见目标能成为操作对象。
- 终端布局使用显示宽度而非字节长度，注意中文、ANSI 样式、窄窗口和固定屏幕高度。列表只绘制可见窗口。日志以会话编号隔离，最多保留 1,000 行和 4 MiB 文本。候选流启动成功后再替换原流，退出时取消当前和待打开会话。

## 本机环境与交付

- 用户配置位于 `~/.config/svcctl/config.toml`，恢复记录位于 `~/.config/svcctl/restore.json`。测试必须使用隔离路径，禁止读写上述真实文件或将个人配置和日志提交到仓库。
- `svcctl --init` 独占创建配置，已有文件时退出。`svcctl --selftest` 对可定位且已登记 `proxy` 的服务发起联网请求。`svcctl --selftest --offline` 从 v0.2.1 起跳过代理请求，仍查询本机服务、监听和进程。离线验证先核对 `--version`，自动化测试使用隔离 HOME、临时文件和命令替身。
- 仅在任务涉及实际服务操作时使用真实启停、禁用或恢复命令。系统 daemon 变更沿用现有管理员授权流程。常规源码或文档验证使用构建、样本和模拟控制器。
- 根目录 `svcctl` 是被 Git 忽略的构建产物。提交聚焦于任务相关源码、测试与文档，保留用户已有修改。历史设计与旧发行附件保持原有版本标记。仅为已发布且已核实的附件提供下载链接。
- 完成后简要说明改动、验证结果与仍存在的限制。未执行的测试不要描述为通过。
