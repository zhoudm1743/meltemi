# internal/render/gl — OpenGL 渲染器

在 OpenGL 3.3 Core 上实现 `render` 抽象。逻辑绘制坐标经投影换算为物理像素，保证高 DPI 下渲染清晰。

## 能力

- 矩形、圆角矩形（`rounded.go`）、图片（`image.go`）与文本绘制，着色器见 `shaders.go`。
- 文本以覆盖纹理绘制：每个 renderer 持有有界 LRU 缓存（容量 256，key 为 Face 指针 + 文本 + 物理缩放），颜色每帧以 uniform 传入，因此同一段文字换色不触发重新光栅化。
- GL 资源删除只在 owning context current 时执行，避免跨上下文误删。

## 约束

- 所有 GL 调用必须在绑定了对应窗口上下文的 UI 线程进行。
- 本包依赖 go-gl 的 cgo 绑定；`go vet` 的指针检查与当前 go-gl 版本不兼容，race 测试需关闭 checkptr：

```bash
go test -race -gcflags=all=-d=checkptr=0 ./internal/render/gl -count=1
```

竞态检测本身仍然启用；冷/热路径基准见 `text_benchmark_test.go`，证据记录于 [doc/兼容性.md](../../../doc/兼容性.md)。
