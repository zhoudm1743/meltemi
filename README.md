# Meltemi

Meltemi 是一个使用 Go 编写的原生桌面 UI 库，目标是提供简洁、链式、符合 Go 使用习惯的组件 API，同时避免引入浏览器运行时。

- 不使用 Fyne 作为底层依赖
- 不使用 WebView、HTML、JavaScript 或浏览器布局引擎
- 使用 GLFW + OpenGL 创建窗口并自绘组件
- 使用 CSS 风格的子集描述组件外观
- 使用 go-text/typesetting 纯 Go 文本栈处理复杂文本（cgo HarfBuzz/FreeType 为 opt-in 对照）
- 通过 D-Bus 接入 Linux 桌面能力

项目当前完成了阶段 0–2 的主要功能：**Linux 基础能力、窗口与组件、菜单与托盘、文件对话框、高 DPI、复杂文本和渲染缓存**。Windows 已能创建 GLFW 窗口、使用系统文件对话框和通知区域托盘，并用系统字体回退绘制缺字。Windows 的复杂文本整形已由纯 Go 引擎支持；macOS、Wayland 以及 Windows 输入法预编辑仍需后续实现与验证。

## 当前能力

- 链式 `App` / `Window` / `Component` API
- `Column`、`Row`、`Stack`、`Scroll`、`Spacer`
- `Label`、`Button`、`Input`、`Password`、`Checkbox`、`Image`、`TextArea`
- `RadioGroup`、`Select`、`Slider`、`ProgressBar` 表单控件
- `List`、`Table`、`Tree` 数据组件：按视口虚拟化的单选列表、表格与树视图；`Table` 支持列头点击排序、程序化排序与自定义比较器、`colspan`/`rowspan` 合并单元格、多行选中（Ctrl/Shift/空格/Ctrl+A）、列宽拖拽、富文本单元格（颜色/背景/粗体/下划线）、可变行高、按列宽自动换行与多行单元格、滚轮/滚动与选中解耦、可主题化的暗色表头、Enter 内联单元格编辑和右键上下文菜单
- `Message` 瞬时通知：顶部居中层叠、自动消失或点击关闭，`Info`/`Success`/`Warning`/`Error` 四种配色
- `Alert`/`Confirm` 对话框助手：基于 Modal 的单按钮提示与确认/取消框，结果回调且只触发一次
- `Tabs` 页签：非活动页保留状态，但不绘制、不命中、不参与 Tab 焦点
- `Modal` 模态遮罩和 `Tooltip` 被动悬停提示，均复用窗口 Overlay
- 多窗口、无边框窗口、窗口图标和生命周期配置
- 自绘菜单栏、子菜单、快捷键和 Overlay/Popup；`Window.ShowContextMenu` 在指针位置打开右键菜单，`Table.ContextMenu` / `OnContextMenu` 提供表格单元格右键菜单
- 进程内无障碍快照：`Window.AccessibilityTree()` 暴露窗口、覆盖层和消息的角色、名称、值、边界与选中/展开/焦点状态；平台无障碍桥（UIA/AT-SPI/NSAccessibility）尚未接入
- StatusNotifierItem 托盘与 dbusmenu 菜单
- XDG Desktop Portal 文件打开、保存对话框
- 单行和多行编辑、选择、撤销/重做、词级导航、剪贴板
- Fcitx D-Bus 输入法预编辑和候选位置同步
- CSS 类型、ID、class、状态选择器，以及颜色、边框、圆角、字体、尺寸、透明度、行高、文本对齐和文本装饰
- 纯 Go 复杂文本整形（go-text/typesetting）、双向文本、组合字符和系统字体回退
- 物理像素文本光栅化与每窗口有界文本纹理缓存

Meltemi 仍处在活跃开发阶段，公共 API 可能继续调整。

## 环境与依赖

### 必需

- Go 1.26 或兼容版本
- cgo 和 C 编译器
- OpenGL 3.3 兼容驱动

Linux / X11 还需要 `pkg-config`、OpenGL/X11 开发库和可用的 D-Bus session bus。默认文本栈不需要 HarfBuzz、FreeType 或 fontconfig；cgo HarfBuzz 对照路径才需要。

在 Debian / Deepin 等系统上，可按实际包管理器安装依赖，例如：

```bash
sudo apt install \
  build-essential pkg-config xorg-dev libgl1-mesa-dev \
  libdbus-1-dev
```

不同发行版的包名可能不同。当前代码不要求安装系统 GLFW 开发包。

Windows 使用同一套 GLFW / OpenGL 窗口。需要 MinGW-w64 gcc（POSIX 线程、UCRT）在 `PATH` 上，并且 `CGO_ENABLED=1`（GLFW/OpenGL 仍走 cgo）。默认文本栈是纯 Go（go-text/typesetting）+ 系统字体回退，不需要 HarfBuzz、FreeType、fontconfig 或 D-Bus；如需 cgo HarfBuzz 对照，使用 `-tags meltemi_text_cgo` 并自行提供 HarfBuzz/FreeType 静态库。文件对话框走系统 `IFileDialog`，托盘走通知区域。已提交的输入法文本会经 GLFW 字符事件进入，预编辑和候选框定位尚未实现。

### 可选桌面能力

- 中文输入：Linux 上为 Fcitx 5，目前主要验证 rime 引擎
- 文件对话框：Linux 上需要运行中的 `org.freedesktop.portal.Desktop`；Windows 使用系统对话框
- 托盘：Linux 上需要可用的 StatusNotifierWatcher；Windows 使用通知区域

不支持的能力会通过能力查询或错误返回，不会静默假装成功。

## 获取代码

```bash
git clone https://github.com/zhoudm1743/meltemi.git
cd meltemi
go mod download
go test ./...
```

在其他 Go module 中引用：

```bash
go get github.com/zhoudm1743/meltemi/ui@latest
```

公共组件包为：

```go
import "github.com/zhoudm1743/meltemi/ui"
```

## 包文档

各包目录下有面向贡献者的 README：

- [`ui`](ui/README.md)：公共组件包，组件清单与使用约束
- [`internal/app`](internal/app/README.md)：UI 线程事件循环
- [`internal/desktop`](internal/desktop/README.md)：托盘与文件对话框平台服务
- [`internal/driver`](internal/driver/README.md)：窗口与输入后端抽象（[fake](internal/driver/fake/README.md) / [glfw](internal/driver/glfw/README.md)）
- [`internal/render`](internal/render/README.md)：渲染原语（[OpenGL 实现](internal/render/gl/README.md)）
- [`internal/style`](internal/style/README.md)：CSS 子集样式系统
- [`internal/text`](internal/text/README.md)：文本栈
- [`internal/windowframe`](internal/windowframe/README.md)：无边框窗口标题栏
- [`internal/xim`](internal/xim/README.md)：Fcitx 输入法桥

## 快速示例

下面的代码创建一个账号、密码登录窗口：

```go
package main

import (
    "log"

    "github.com/zhoudm1743/meltemi/ui"
)

func main() {
    app := ui.New()
    account := ""
    password := ""

    loginWindow := app.Window("登录").
        Size(360, 240).
        Content(
            ui.Column(
                ui.Input(&account).
                    Class("field").
                    Placeholder("账号"),
                ui.Password(&password).
                    Class("field").
                    Placeholder("密码"),
                ui.Button("登录").
                    ID("login").
                    OnClick(func() {
                        log.Printf("login account=%q", account)
                    }),
            ).Gap(12).Padding(20),
        )

    loginWindow.Show()
    if err := app.Run(); err != nil {
        log.Fatal(err)
    }
}
```

窗口必须在主事件循环中运行，`App.Run` 会锁定 UI 所使用的操作系统线程。

需要 Fcitx 输入时，在 `Run` 前启用：

```go
if err := app.EnableIME(); err != nil {
    log.Fatal(err)
}
```

`EnableIME` 会设置 `MELTEMI_IME=1` 和 `XMODIFIERS=@im=none`。旧的 `WIND_*` 环境变量仍保留读取兼容。

## 外部样式

```go
if err := app.LoadStyles("app.css"); err != nil {
    log.Fatal(err)
}
```

示例 CSS：

```css
Main {
    background: #f8fafc;
    color: #1f2937;
}

.field {
    padding: 8px;
    border: 1px solid #cccccc;
    border-radius: 4px;
}

#login {
    background: #3478f6;
    color: white;
    border-radius: 6px;
}

#login:hover {
    background: #2968d8;
}

#login:disabled {
    opacity: 0.5;
}
```

这里实现的是桌面 UI 所需的 CSS 子集，不是完整浏览器 CSS。代码显式设置的布局参数优先于样式表。级联按属性合并：状态选择器（如 `#login:hover`）只覆盖它声明的属性，其余属性继续从低优先级规则取值。选择器支持复合（`Button.primary`）、后代/子代组合器（`Column Button`、`Row > Button`）、逗号分组、`:active`（等同 `:pressed`）与 `:enabled`，级联用真实 CSS specificity（id > class+状态 > type）比较；颜色支持 `#RGB`/`#RGBA`/`#RRGGBB`/`#RRGGBBAA`、`rgb()`/`rgba()`/`hsl()`/`hsla()`（含现代空格语法）和完整 CSS 命名色；`!important`、`--自定义属性`/`var()` 与 `@media`（min/max 宽高）可用；`font-family` 支持回退列表，`font-weight`/`font-style` 在缺少对应字体文件时以合成粗体/斜体近似，`line-height` 支持无单位倍率，`border-style` 支持 dashed/dotted；`text-align`（Label/Button）、`text-decoration`（Label/Button）、`line-height`（TextArea/Table）、`header-background`/`header-color`（Table 表头；未声明时按表体背景自动推导明暗）和 `min/max-width/height` 可用；`margin`（含 `auto` 与单边长写）、`align-items`/`align-self`、`justify-content` 让样式表控制容器内子组件的间距、对齐与分布；`cursor` 切换悬停组件的原生指针形状，`caret-color` 设置编辑光标颜色，`border: none` 移除边框，class 支持空格分隔的多名称（`.a` 匹配 `Class("a b")`）。每个窗口的内容由 `Main` 面包裹，是窗口级样式（背景、默认文字色、整体内边距）的挂钩，颜色/字体/行高/对齐从这里继承进整棵组件树；`Window.ID()`/`Window.Class()` 可逐窗口命名它。

## 菜单、托盘与文件对话框

窗口菜单使用统一的 `Menu` / `MenuItem` 模型，Linux 窗口菜单由 Meltemi 自绘。托盘使用 StatusNotifierItem 和 dbusmenu，由桌面环境绘制。

```go
menu := ui.Menu("文件",
    ui.MenuItem("退出").OnClick(func() {
        app.Quit()
    }),
)

tray, err := ui.NewTray(icon, "Meltemi")
if err != nil {
    log.Fatal(err)
}
if err := tray.SetMenu(menu); err != nil {
    log.Fatal(err)
}
if err := app.ShowTray(tray); err != nil {
    log.Fatal(err)
}

app.SetLastWindowAction(ui.LastWindowKeepRunning)
```

打开文件对话框是异步操作，回调在 UI 线程执行：

```go
dialog, err := app.OpenFile(
    ui.OpenFileOptions{Title: "选择文件", Multiple: true},
    func(paths []string, err error) {
        if err != nil {
            log.Printf("open file: %v", err)
            return
        }
        log.Printf("selected: %v", paths)
    },
)
if err != nil {
    log.Fatal(err)
}
_ = dialog // 可通过 dialog.Close() 主动取消
```

当前 X11 后端尚不能向 portal 提供原生父窗口标识，因此不能承诺 portal 对话框与父窗口的模态关系。

## 演示程序

在仓库根目录运行：

| 命令 | 内容 |
| --- | --- |
| `go run ./cmd/meltemi-login` | 链式登录窗口 |
| `go run ./cmd/meltemi-ui-basic` | 多窗口基础组件 |
| `go run ./cmd/meltemi-widgets` | 新组件综合演示：表单绑定、页签、模态和提示 |
| `go run ./cmd/meltemi-layout` | 布局、图片、Checkbox 和透明度 |
| `go run ./cmd/meltemi-notes` | 多行编辑与撤销/重做 |
| `go run ./cmd/meltemi-text` | 中文、连字、组合符、阿拉伯文和混合方向 |
| `go run ./cmd/meltemi-menu` | 多窗口自绘菜单与子菜单 |
| `go run ./cmd/meltemi-tray` | 托盘菜单与恢复窗口 |
| `go run ./cmd/meltemi-dialog` | 原生打开/保存文件对话框 |
| `go run ./cmd/meltemi-frameless` | 无边框窗口与自绘标题栏 |
| `go run ./cmd/meltemi-ime` | Fcitx 输入法和组合输入生命周期 |
| `go run ./cmd/meltemi-game` | 文字 RPG 小游戏：gorm + SQLite 存档，登录/主窗口/属性/设置窗口，覆盖 Tabs、RadioGroup、Checkbox、Slider、Select、MenuBar、Modal、Tray、FileDialog 与明暗主题切换 |

部分演示支持 `--font /path/to/font.otf` 指定主字体。未提供中文字体时，会通过纯 Go 的 fontscan 或平台字体候选查找系统回退字体。

## 测试与验证

```bash
go test ./... -count=1
go vet ./...

go test -race ./ui ./internal/desktop ./internal/app ./internal/xim ./internal/driver/glfw -count=1

go test -race -gcflags=all=-d=checkptr=0 \
  ./internal/render/gl ./internal/text -count=1
```

GL 包的 race 命令使用 `checkptr=0` 规避当前 go-gl 版本的指针检查兼容问题，竞态检测本身仍然启用。

真实桌面 smoke 会创建窗口，部分脚本还会操作输入法或桌面服务：

```bash
go run ./cmd/meltemi-layout --smoke
go run ./cmd/meltemi-menu --smoke
go run ./cmd/meltemi-widgets --smoke
go run ./cmd/meltemi-tray --smoke
go run ./cmd/meltemi-dialog --smoke
go run ./cmd/meltemi-game --smoke

MELTEMI_GLFW_DESKTOP_TESTS=1 go run ./cmd/meltemi-text --smoke
MELTEMI_GLFW_DESKTOP_TESTS=1 go run ./cmd/meltemi-ime --smoke
```

`meltemi-ime --smoke` 当前要求 **Fcitx rime** 处于活动状态，不会擅自切换输入法。`MELTEMI_GLFW_DESKTOP_TESTS=1` 也可用于启用其他桌面交互测试；旧的 `WIND_GLFW_DESKTOP_TESTS` 仍被接受。

## 平台状态

| 平台/环境 | 状态 |
| --- | --- |
| Deepin / DDE / X11 | 已进行自动化、协议 smoke 和部分视觉验证 |
| 其他 Linux 发行版 | 未验证 |
| GNOME / KDE | 未验证 |
| Wayland | 未验证 |
| Fcitx 5 rime | 已验证输入与资源生命周期 |
| IBus / 其他输入法 | 未验证 |
| Windows 10 amd64 | 窗口、系统文件对话框、通知区域托盘和系统字体回退已有自动化验证；纯 Go 复杂文本整形（连字、RTL、CJK 回退）已通过自动化验证，输入法预编辑未实现 |
| macOS | 尚未完成后端与平台服务 |

详细证据、验证命令和限制见 [doc/兼容性.md](doc/兼容性.md)，架构与阶段规划见 [doc/总体设计.md](doc/总体设计.md)。

## 已知限制

- 当前双向文本采用简化 strong-run 模型，不是完整 UAX#9 实现。
- Grapheme 边界采用文档化子集，不是完整 UAX#29 实现。
- 彩色 emoji 尚未实现，部分字符使用灰度字体或 notdef。
- 不是完整 CSS、浏览器布局或富文本编辑器。
- 新表单组件当前只支持字符串选项和数值绑定；`List`/`Tree` 仍使用固定行高。`Table` 已支持列排序、`colspan`/`rowspan`、多行选中、列宽拖拽、富文本 run、可变行高、自动换行和右键菜单；合并单元格会禁用排序（行重排会破坏合并几何），富文本仅支持颜色/背景/粗体/下划线，内联编辑会把该单元格扁平化为纯文本。内联编辑器为多行文本域，普通 Enter 提交、Shift+Enter 换行。
- 无障碍目前只有进程内 `AccessibilityTree()` 快照和键盘可达性修补（Tab/方向键/Enter/Space/Home/End），没有 UIA、AT-SPI 或 NSAccessibility 平台桥，也未用真实屏幕阅读器验证；快照不包含平台事件通知或可操作的辅助技术 API。
- 右键菜单目前通过 `Window.ShowContextMenu` 与 `Table.ContextMenu`/`OnContextMenu` 提供；其他组件还没有通用的 `ContextMenu` 包装器，后续以包装器形式补齐。
- `meltemi-widgets --smoke` 覆盖公开 API 的值更新、页签切换、Modal 开关和 Tooltip 内容/取消路径；Select 弹层与 Tooltip 悬停时序需要真实指针注入，由 `ui` 包内部测试覆盖，不据此声称视觉验证。
- Video 多媒体组件尚未实现，属于独立后续路线：视频解码、音频同步、逐帧纹理上传、播放/暂停/定位/音量控制及可选硬件加速。本轮未引入或承诺 FFmpeg、音频、硬件加速后端。
- 托盘图标的显示位置和点击行为依赖桌面宿主。
- 多显示器、分数缩放的实际视觉效果仍需验证。
- 暂不公开任意自定义 Measure/Arrange/Paint 或 Canvas API。

## 参与开发

欢迎提交 Issue 和 Pull Request。提交代码前请运行：

```bash
gofmt -w <修改的 Go 文件>
go test ./... -count=1
go vet ./...
```

涉及窗口、输入法或桌面服务时，请同时运行对应的 `MELTEMI_GLFW_DESKTOP_TESTS=1 ... --smoke` 验证，并在说明中区分自动化结果、协议结果和视觉结果。

## 许可证

当前仓库尚未添加 `LICENSE` 文件，许可证尚未选择。公开可见不等于授予复制、修改或再分发许可；在此之前请保留所有权利。计划复用本项目时，请先与维护者确认许可证。
