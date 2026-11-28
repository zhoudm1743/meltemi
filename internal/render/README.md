# internal/render — 渲染抽象

定义 UI 绘制所用的后端无关原语，组件和样式代码只面对这里的类型，不直接调用 OpenGL。

## 内容

- `Color`：RGBA 颜色，各分量取值 [0, 1]。
- `Rect`：逻辑坐标下的矩形，原点左上，X 向右、Y 向下。
- `Image`：不可变的紧凑非预乘 RGBA 位图；`NewImage` 复制像素并校验尺寸，指针标识同时充当渲染器的纹理缓存 key。
- `Target`：可以进行 OpenGL 渲染的顶层窗口——内嵌 `driver.Window` 提供逻辑尺寸，另有 `MakeCurrent`、`FramebufferSize`（物理像素）和 `Present`（交换缓冲）。

## 实现

[`gl`](gl/README.md)：OpenGL 3.3 Core 渲染器。
