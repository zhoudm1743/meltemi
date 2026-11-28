# internal/xim — Fcitx 输入法桥

桥接 Fcitx 的 D-Bus 预编辑（preedit）与提交文本，把输入法信号转换为 `driver.Event` 组合事件，供 GLFW 后端在 Linux 上使用。目前主要在 Fcitx 5 + rime 上验证；IBus 等其他输入法未验证。

## 线程模型

`Client` 拥有一条私有 D-Bus 连接和一个 Fcitx 输入上下文：

- 方法调用和事件回调都必须在 UI 线程执行。
- 一个转发 goroutine 只负责把原始信号排队并请求 wake（`SetWakeHandler` 设置唤醒钩子），不派发信号、不触碰 UI；UI 线程在事件循环中取出队列里的信号统一派发。

## 环境

启用输入法的公共入口是 `ui.App.EnableIME()`，它会设置 `MELTEMI_IME=1` 和 `XMODIFIERS=@im=none`（旧的 `WIND_*` 变量保留读取兼容）。

## 测试

```bash
go test ./internal/xim -count=1
```

单元测试覆盖组合状态机与信号排队；端到端行为用 `go run ./cmd/meltemi-ime --smoke` 在真实桌面验证（要求 Fcitx rime 处于活动状态，smoke 不会擅自切换输入法）。
