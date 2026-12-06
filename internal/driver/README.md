# internal/driver — 窗口与输入后端抽象

定义后端无关的窗口与输入契约，是组件、样式代码与具体窗口系统之间的边界：公共 API 和组件代码不直接依赖 GLFW 或操作系统类型。

## 核心接口

- `Backend`：创建并驱动原生窗口及其事件循环（`Init` / `Terminate` / `NewWindow` / `PollEvents` / `WaitEvents` / `Wake`）。
- `Window`：顶层窗口（`Show` / `Hide` / `Destroy` / `Size` / `SetHandler`）。
- 可选扩展通过类型断言获取，保持 `Window` 本身精简：
  - `TitleWindow`：创建后更新原生标题。
  - `CompositionWindow`：输入法预编辑状态与候选位置（`SetSpot` 使用客户区坐标）。
  - `Clipboard`：绑定窗口生命周期的文本剪贴板，窗口销毁后所有方法报错。
  - `FrameWindow`：无边框窗口的自绘标题栏所需的尺寸、位置、最小化/最大化控制。
  - `CursorWindow`：标准指针形状（默认箭头、手型、文本 I 形、十字），窗口销毁时释放原生光标。

## 事件模型

`Event` 携带 `EventKind`（关闭请求、尺寸/帧缓冲变化、绘制、鼠标、键盘、滚轮、焦点、输入法组合等）及坐标、键值、修饰键等数据。`Shortcut()` 把按键事件规范化为后端无关的 `Shortcut`（精确修饰键掩码 + 小写化 ASCII 字母/数字），供菜单快捷键匹配。

`Config` 描述窗口创建参数，含 `Frameless`（无原生装饰，应用自绘标题栏）；`DefaultConfig()` 返回 800×600 的默认配置。

## 实现

- [`fake`](fake/README.md)：内存假后端，供无头单元测试。
- [`glfw`](glfw/README.md)：GLFW + OpenGL 生产后端。
