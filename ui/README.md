# ui — 公共组件包

`ui` 是 Meltemi 对应用开发者暴露的唯一公共包：

```go
import "github.com/zhoudm1743/meltemi/ui"
```

它提供密封的 `Component` 句柄（`component.go`）：应用通过 `Column`、`Button` 等构造函数组合组件树，内置组件实现的内部契约不对外暴露，因此公共 API 不泄漏 GLFW、OpenGL 或操作系统类型。

## 组件一览

| 类别 | 组件 | 主要文件 |
| --- | --- | --- |
| 布局 | `Column`、`Row`、`Stack`、`Scroll`、`Spacer` | `column.go`、`row.go`、`stack.go`、`scroll.go`、`spacer.go`、`layout.go` |
| 基础 | `Label`、`Button`、`Image`、`Checkbox` | `label.go`、`button.go`、`image.go`、`checkbox.go` |
| 文本输入 | `Input`、`Password`、`TextArea` | `input.go`、`input_draw.go`、`textarea.go`、`textarea_draw.go` |
| 表单 | `RadioGroup`、`Select`、`Slider`、`ProgressBar` | `radio.go`、`select.go`、`slider.go`、`progress.go` |
| 列表与数据 | `List`、`Table`、`Tree` | `list.go`、`table.go`、`tree.go` |
| 无障碍 | `Window.AccessibilityTree()` 进程内快照 | `a11y.go` |
| 容器 | `Tabs`、`Modal`、`Tooltip` | `tabs.go`、`modal.go`、`tooltip.go` |
| 反馈 | `Message`、`Alert`、`Confirm` | `message.go`、`alert.go` |
| 菜单 | `Menu` / `MenuItem`、自绘菜单栏 | `menu.go`、`menubar.go`、`overlay.go` |

窗口结构说明：每个窗口的内容始终由内部的 `Main` 面包裹（`main.go`；带菜单栏时根为 `Column(MenuBar, Main)`）。`Main` 是样式表的窗口级挂钩：`Main { }` 类型规则可设窗口背景、默认文字颜色/字体和整体内边距，并经继承灌入整棵组件树；`Window.ID()` / `Window.Class()` 可逐窗口命名该表面供 `#id` / `.class` 选择。

支撑文件：

- `app.go`、`window.go`：应用与窗口的链式 API，生命周期与退出策略配置。
- `renderer.go`：默认后端接线（GLFW 窗口 + OpenGL 渲染器）。
- `theme.go`、`style.go`：内置主题调色板与外部样式表加载。
- `textedit.go`、`multiedit.go`、`grapheme.go`：单行/多行编辑的共享逻辑与字素边界。
- `composition.go`：输入法预编辑状态。
- `tray.go`、`dialog.go`：托盘与文件对话框的公共封装。
- `capability.go`：桌面能力查询，能力缺失时返回错误而不是静默假装成功。
- `event.go`：事件类型与分发；右键按下/释放配对路由到指针下的组件。
- `contextmenu.go`：右键菜单的窗口服务与 `Window.ShowContextMenu`，复用菜单 Overlay。
- `a11y.go`：`AccessibilityTree()` 的进程内角色/状态快照。

## 使用约束

- 所有 UI 对象只在 UI 线程访问；其他 goroutine 通过 `App.Post()` 投递更新。
- `App.Run()` 每进程只调用一次，并锁定 UI 所用操作系统线程。
- 组件通过 `SetText()`、`SetValue()` 等方法主动更新；直接改绑定指针不会自动通知。
- `Table` 的排序使用原始行索引与显示行索引分离：`OnCellEdit` 和 `SetRows` 使用原始行索引，`Selected()`/`SelectedCell()` 返回排序后的显示索引；排序会清空选中。
- `Table` 的滚动与选中解耦：`SetSelected`/`SetSelectedCell` 只改选中，`RevealSelection`、键盘导航和 `ScrollTo`/`ScrollBy` 才移动视口；滚轮不会改变选中。单元格默认按列宽自动换行（`WrapCells(false)` 关闭），显式 `\n` 始终换行；`RowHeights` 可覆盖自动行高。表头颜色用 `header-background`/`header-color` 定制；未声明时按表体背景自动推导，深色表体得到深色表头与近白文字。
- `TableCells` / `SetCells` 使用 `TableCell{Text, Runs, ColSpan, RowSpan}`；`ColSpan`/`RowSpan` 大于 1 时合并单元格，重叠的合并会退化为单格。合并单元格存在时 `Sort` 被忽略，避免行重排破坏几何。`SelectedRows`/`SetSelectedRows`/`ToggleSelected`/`OnSelectionChange` 提供多行选中；Ctrl+点击切换、Shift+点击或 Shift+方向键扩展范围、Space 切换当前行、Ctrl+A 全选。
- 表格默认允许拖拽表头列边界调整列宽（`ColumnsResizable(false)` 关闭），拖动时使用水平调整光标；列宽写回 `Widths` 的显式宽度。
- `TextRun` 支持 `Text`、CSS `Color`/`Background`、`Bold`、`Underline`。粗体用双绘近似、下划线用 1px 线、背景绘制 run 底色，不依赖额外字体文件；内联编辑提交后该单元格会变成纯文本并清空 `Runs`。
- 右键菜单：`Table.ContextMenu(menu)` 在右键时先选中点击的单元格再打开静态菜单；需要按行构造菜单时用 `OnContextMenu` 回调并调用 `Window.ShowContextMenu(menu, at)`，此时静态菜单不再自动打开。
- 无障碍快照只在 UI 线程读取，未实现平台桥；密码输入的 `Value` 在快照中留空。

快速示例、样式表写法和演示程序见仓库根目录 [README.md](../README.md)；架构与 API 设计方向见 [doc/总体设计.md](../doc/总体设计.md)。

## 测试

本包测试为不依赖 cgo 的无头单元测试，使用 `internal/driver/fake` 假后端和记录绘制指令的假渲染器运行：

```bash
go test ./ui -count=1
```
