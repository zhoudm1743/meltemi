# internal/driver/glfw — GLFW 窗口后端

`driver.Backend` 的生产实现，基于 GLFW 创建窗口、接收输入并驱动事件循环，渲染上下文为 OpenGL 3.3。需要 cgo 和 C 编译器。

## 线程契约

除 `Wake` 外，所有方法必须在 UI 线程调用——即调用 `Init` 并锁定到操作系统线程的那个 goroutine。`Wake` 可从任意 goroutine 调用，用于唤醒 `WaitEvents`。

## 窗口销毁

销毁是延迟执行的：`Destroy` 只标记窗口、清除 GLFW 回调、关闭输入法组合状态并排队原生销毁；真正的销毁由后端在 `PollEvents`、`WaitEvents` 和 `Terminate` 中执行。原因是 GLFW 禁止在它自己的回调栈内销毁窗口。

## 文件划分

- `backend.go`：后端初始化/终止与事件循环驱动。
- `window.go`：窗口创建（含 `Frameless`）、显示/隐藏、剪贴板。
- `events.go`：GLFW 回调到 `driver.Event` 的转换（鼠标、键盘、滚轮、焦点、字符）。
- `xim.go` / `xim_linux.go` / `xim_other.go`：输入法组合桥接；Linux 上接入 `internal/xim`（Fcitx D-Bus），其他平台为空实现。

## 测试

单元测试覆盖事件转换、剪贴板等可无头验证的部分；真实窗口行为通过根 README 列出的 `MELTEMI_GLFW_DESKTOP_TESTS=1 ... --smoke` 命令在真实桌面验证。
