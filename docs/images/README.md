# README 界面图

本目录的六张 PNG 对应 v0.2.0 的主界面、代理测试、耗电诊断，中英文各一套。

画面来源：对 `internal/ui` 的 `App.View()` 注入虚构服务与诊断数据，捕获 ANSI 输出后按字符单元及颜色栅格化。窗口标题和底部 DEMO DATA 说明属于展示外框，不属于 svcctl 界面。它们是实际 UI 渲染捕获，不是宿主机屏幕截图或真实网络测试结果。

采集时使用 `launchd.NewFake()`，恢复存储指定到临时目录，没有调用 `Init()`、真实服务命令、日志读取或外网代理请求。画面中的用户 `demo`、`org.example.*` label、PID、日志与 pmset 数据均为虚构；`203.0.113.42` 为文档示例 IP。

采集程序经 Orb Ubuntu 交叉编译为 darwin/arm64，在 macOS 运行；PNG 由 macOS AppKit 渲染。临时采集代码及二进制未作为产品代码保留。更新截图时请沿用隔离数据方式，并同时检查中文和英文画面。
