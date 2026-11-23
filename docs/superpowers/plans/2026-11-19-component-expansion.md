# Meltemi Component Expansion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 补齐表单和常见应用窗口所需的第一批组件：RadioGroup、Select、Slider、ProgressBar、Tabs、Modal、Tooltip，并形成可运行的综合演示。

**Architecture:** 保持公共 `Component` 封闭，新增内置组件复用现有 measure/arrange/draw/event、焦点和样式契约。Select/Modal/Tooltip 复用 Window Overlay，不创建平行弹窗体系；Window 通过包内服务注入连接组件与 overlay。Video 只进入后续路线，不在本计划引入解码/音频依赖。

**Tech Stack:** Go 1.26、既有 GLFW/OpenGL、Overlay、CSS、文本栈；不新增依赖。

**Spec:** `doc/总体设计.md` 第 3、5、7、10、13 节及用户确认的组件/Video 路线。

## Global Constraints

- 公共 API 不暴露 driver/render/GLFW/OpenGL/internal 类型，不开放任意 Canvas。
- 所有组件状态与回调只在 UI 线程；工作 goroutine 使用 App.Post。
- 绑定值通过 SetValue/SetActive/SetOptions 等显式同步；禁用组件不响应输入。
- Overlay 在 Content/Hide/Close/destroy 时清理，晚到 timer/事件不得复活弹层。
- 保持纯 Go/cgo 文本路径、既有菜单/编辑器和窗口生命周期兼容。
- 不实现 Video、虚拟化 List/Table/Tree、动画或完整无障碍。

## Review Focus

- 禁用、空选项、重复值和绑定初值不合法：不得 panic 或回调风暴；各任务状态测试固定。
- 弹层中的焦点、Esc、外部点击和窗口 teardown：不得穿透或复活；Select/Modal/Tooltip 测试固定。
- Slider 键盘/拖动的量化、边界和重入回调：值保持有限且在范围内；Task 2 测试固定。
- Tabs 非活动页不得响应命中/Tab 焦点，切回后状态保留；Task 3 测试固定。

---

### Task 1: RadioGroup 与 Select

**Files:**
- Create: `ui/radio.go`, `ui/select.go`, `ui/radio_test.go`, `ui/select_test.go`
- Modify: `ui/component.go`, `ui/style.go`, `ui/theme.go`, `ui/event.go`, `ui/window.go`, `internal/style/parse.go`

**Interfaces:**
- `RadioGroup(value *string, options ...string) *RadioGroupWidget`：`Value/SetValue/SetOptions/SetEnabled/OnChange/ID/Class`；方向键/Home/End、鼠标选择和绑定同步。
- `Select(value *string, options ...string) *SelectWidget`：上述状态方法及 `Placeholder`；点击/Enter/Space 打开 overlay，上下键/Enter 选择，Esc/外部点击关闭。
- Window 注入包内 popup service；Select 不直接导入 backend。选项文字即值，重复项首个生效。

- [ ] **Step 1: 写失败测试**：绑定初值/空值/重复项、键盘循环、禁用、OnChange 重入、popup 几何/焦点/Esc/outside/teardown。
- [ ] **Step 2: 运行 focused tests 确认 RED。**
- [ ] **Step 3: 实现组件、样式、Overlay 注入和真实 popup 行为。** 不复制菜单私有状态逻辑到公共模型。
- [ ] **Step 4: 运行 focused、全量、race、vet/gofmt。**

### Task 2: Slider 与 ProgressBar

**Files:**
- Create: `ui/slider.go`, `ui/progress.go`, `ui/slider_test.go`, `ui/progress_test.go`
- Modify: `ui/component.go`, `ui/style.go`, `ui/theme.go`, `internal/style/parse.go`

**Interfaces:**
- `Slider(value *float64) *SliderWidget`：`Range(min,max)`、`Step(step)`、`Value/SetValue/SetEnabled/OnChange/ID/Class`。默认 0–100、step 1；方向键/Home/End、点击和拖动。
- `ProgressBar(value float64) *ProgressBarWidget`：`Value() float64`、`SetValue(float64)`、`ID/Class`；范围 0–100，非交互。
- 非有限输入和无效 range/step 必须安全规范化；SetValue 只在值实际变化时回调。

- [ ] **Step 1: 写失败测试**：范围钳制、step 量化、鼠标拖动、键盘、禁用、重入、NaN/Inf、零尺寸绘制。
- [ ] **Step 2: 运行 focused tests 确认 RED。**
- [ ] **Step 3: 实现轨道/填充/滑块绘制和输入状态。** 事件坐标在滚动/裁剪下保持逻辑坐标。
- [ ] **Step 4: 运行 focused、全量、race、vet/gofmt。**

### Task 3: Tabs

**Files:**
- Create: `ui/tabs.go`, `ui/tabs_test.go`
- Modify: `ui/component.go`, `ui/style.go`, `ui/theme.go`, `ui/event.go`, `internal/style/parse.go`

**Interfaces:**
- `Tab(title string, content Component) TabModel`。
- `Tabs(active *int, tabs ...TabModel) *TabsWidget`：`Active()/SetActive(int)/SetEnabled/OnChange/ID/Class`。
- 标题栏支持鼠标和左右键/Home/End；非活动页保留组件状态但不绘制、不命中、不参与 Tab 焦点遍历。

- [ ] **Step 1: 写失败测试**：初始越界/空 tabs、切换回调、内容状态保留、活动/非活动焦点隔离、禁用、样式与布局。
- [ ] **Step 2: 运行 focused tests 确认 RED。**
- [ ] **Step 3: 实现标题栏与活动页组件树。** 样式遍历和焦点 walk 必须明确处理非活动子树。
- [ ] **Step 4: 运行 focused、全量、race、vet/gofmt。**

### Task 4: Modal 与 Tooltip

**Files:**
- Create: `ui/modal.go`, `ui/tooltip.go`, `ui/modal_test.go`, `ui/tooltip_test.go`
- Modify: `ui/overlay.go`, `ui/event.go`, `ui/window.go`, `ui/component.go`, `ui/style.go`, `internal/style/parse.go`

**Interfaces:**
- `Modal(content Component) *ModalWidget`，`Window.ShowModal(*ModalWidget) error`，`Modal.Close()`、`OnClose(func())`。
- Modal 使用全窗口 overlay、遮罩和居中内容；阻断底层事件，Esc/显式 Close 关闭，嵌套 modal 只关闭最上层。
- `Tooltip(target Component, text string) *TooltipWidget` 包装目标，hover 延迟后显示非交互 overlay，离开/按下/禁用/隐藏/Content 替换取消；timer 只能 Post 到 UI。

- [x] **Step 1: 写失败测试**：遮罩/居中/嵌套、事件不穿透、Esc、teardown；Tooltip hover delay、generation 取消、晚到 timer、目标子组件事件不丢失。
- [x] **Step 2: 运行 focused tests 确认 RED。**
- [x] **Step 3: 实现 overlay 集成与 observer/计时服务。** 不为 Tooltip 吞掉子组件鼠标事件，不在 timer goroutine 直接操作组件。
- [x] **Step 4: 运行 focused、全量、race、vet/gofmt。**

注：`ui/event.go`、`ui/style.go` 最终无需改动；observer 通过 `Window.handleEvent` 前置通知实现，样式复用 `defaultComponentStyle`/主题，组件类型在 `internal/style/parse.go` 注册。`ui/theme.go`、`ui/tabs.go` 按任务 1-3 先例补充主题色与服务转发。

### Task 5: 综合演示、文档与 Video 路线

**Files:**
- Create: `cmd/meltemi-widgets/main.go`, `cmd/meltemi-widgets/main_test.go`
- Modify: `README.md`, `doc/总体设计.md`, `doc/兼容性.md`

**Interfaces:**
- 综合演示包含全部新组件、真实 Overlay、绑定更新和 bounded `--smoke`。
- README 写明新组件；总体设计保留 Video 独立路线：解码、音频同步、逐帧纹理、播放控制和可选硬件加速。

- [x] **Step 1: 写综合演示和确定性测试，先确认 RED。**
- [x] **Step 2: 实现演示并运行 bounded real smoke。**
- [x] **Step 3: 更新文档，明确 Video 不属于本轮且未承诺 FFmpeg/音频后端。**
- [x] **Step 4: 最终全量、race、vet/gofmt、真实 smoke 和整体代码审查。**
