# README 界面图

[中文首页](../../README.md)和[英文首页](../../README.en.md)共用同一组演示场景。六张 PNG 从 `svcctl v0.2.1` 的 [`App.View()`](../../internal/ui/app.go) 采集，代码提交为 `125bdabf536f88850b9287b51d7caf18d160565f`。图中标题栏和 `DEMO DATA` 标识属于演示外框，正文是程序的实际终端输出。

- **服务详情**（124 列 × 31 行）　[中文](overview-zh.png) · [English](overview-en.png)。`File Relay` 的两行分别属于 `system` 和 `user`。选中 `user/org.example.hysteria` 后，当前状态为运行中，恢复点为已启用、已停止。配置端口与监听端口同为 `1080`。
- **代理测试**（86 列 × 14 行）　[中文](proxy-zh.png) · [English](proxy-en.png)。`socks5h://127.0.0.1:1080` 对应 PID `4200`，示例出口 IP 为 `203.0.113.42`。两次 HTTP 响应及耗时均为模拟值。
- **耗电诊断**（108 列 × 17 行）　[中文](power-zh.png) · [English](power-en.png)。`DemoSync` 的 PID 为 `4126`，持有 `PreventUserIdleSystemSleep` 断言。光标选中该进程的结论，按 `Enter` 可定位 `File transfer` 对应的原文。

采集时使用 `launchd.NewFake()` 和临时恢复存储，直接注入虚构的 `org.example.*` 服务、进程指标、恢复点、日志、代理结果和 `pmset` 文本。采集程序按语言分别填入示例描述。实际服务中的自定义 `description` 始终按原文展示。采集过程跳过 `Init()`，所有画面均使用隔离数据。

使用 OrbStack Ubuntu 的已有 Go 工具链，通过 `go test -overlay` 将采集用例注入 `internal/ui`，交叉编译 `darwin/arm64` 测试程序。在 macOS 上设置 ANSI 256 色并分别捕获中英文视图，再用 AppKit 按字符显示宽度和 ANSI 样式绘制 PNG。采集脚本和测试程序留在本地临时目录。更新时分别核对六张图片的版本、选中目标、数值、中文宽度和底栏，确认示例路径只包含演示数据。
