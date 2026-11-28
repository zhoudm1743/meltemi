# AGENTS.md

## 项目简介

Meltemi 是用 Go 编写的原生桌面 UI 库：GLFW + OpenGL 自绘组件，CSS 子集样式，go-text/typesetting 纯 Go 文本栈。公共 API 只有 `ui` 包，实现位于 `internal/`。架构与阶段规划见 `doc/总体设计.md`，平台验证矩阵见 `doc/兼容性.md`，各包职责见根 `README.md` 的"包文档"一节。

## 文档维护（必须遵守）

- **新增或修改组件后，必须同步更新 README.md**：
  - 组件的新增、删除、改名或 API/行为变化：更新 `ui/README.md` 的组件表与说明；影响功能清单、用法或演示程序时，同时更新根 `README.md` 的对应小节（"当前能力"、示例、"演示程序"表、"已知限制"等）。
  - 包的职责、线程契约、平台支持或构建标签变化：更新对应包目录下的 `README.md`。
  - 新增包时：为其创建包级 README.md，并在根 `README.md` 的"包文档"一节补充链接。
- README 内容必须与代码实际行为一致，动笔前对照源码核实，不凭印象描述；无法验证的行为不要写成已支持。

## 常用命令

```bash
gofmt -w <修改的 Go 文件>
go test ./... -count=1
go vet ./...
```

涉及窗口、输入法或桌面服务时，同时运行根 README 列出的 `MELTEMI_GLFW_DESKTOP_TESTS=1 ... --smoke` 验证，并在提交说明中区分自动化结果、协议结果和视觉结果。

## 设计约束

- 公共 API 不得暴露 GLFW、OpenGL 或操作系统类型；平台差异集中在带构建约束的适配层。
- UI 对象只在 UI 线程访问；其他 goroutine 通过 `App.Post()` 投递更新。
- 桌面能力缺失时返回明确错误，不静默假装成功。
- 不使用 Fyne、WebView、HTML/JavaScript 作为界面实现。
