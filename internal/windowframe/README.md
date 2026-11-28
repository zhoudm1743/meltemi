# internal/windowframe — 无边框窗口标题栏

为 `Config.Frameless` 创建的窗口提供自绘标题栏：图标、标题和窗口控制按钮的几何布局与命中测试、缩放边检测，以及悬停、按压、拖动、双击和边缘缩放背后的交互状态机。

纯 Go 实现，只依赖 `internal/driver` 和 `internal/render`，不持有任何原生资源，因此所有行为都能在无原生窗口的情况下测试。

## 内容

- `style.go`：标题栏样式（高度、按钮尺寸、颜色等）。
- `layout.go`：几何计算与命中测试——`Button` 标识窗口控制按钮，`Edges` 标识缩放边。
- `controller.go`：`Controller` 把鼠标事件转换为标题栏交互。`HandleEvent` 接收窗口事件、屏幕坐标和时间戳，通过传入的 `driver.FrameWindow` 执行最小化/最大化/拖动/缩放，返回 `Result` 告知调用方是否需要重绘或关闭窗口。标题栏拖动区域的双击（300ms 内两次按压）切换最大化/还原。

## 测试

```bash
go test ./internal/windowframe -count=1
```

交互状态机全部可无头测试；`cmd/meltemi-frameless` 演示真实窗口效果。
