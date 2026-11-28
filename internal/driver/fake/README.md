# internal/driver/fake — 测试用内存后端

提供 `driver.Backend` 的纯内存实现，让组件、布局和事件分发测试可以在无显示器的 CI 环境运行，不需要 cgo 或图形环境。

## 行为

- 记录初始化、终止、窗口创建和销毁次数，供测试断言生命周期。
- `WaitEvents` 阻塞直到 `Wake` 被调用，模拟真实后端的事件等待。
- 窗口为内存对象，不产生任何原生资源。

## 使用

仅供测试引用：

```go
backend := fake.New(nil) // 参数为 Init 注入的错误，非 nil 可模拟初始化失败
app := app.New(backend)
```

`ui` 包和 `internal/app` 的无头单元测试都建立在本包之上。
