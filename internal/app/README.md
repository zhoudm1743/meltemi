# internal/app — UI 线程事件循环

实现应用级事件循环：`App` 拥有 `driver.Backend` 和通过它创建的所有顶层窗口。这是 internal 包，公共入口在 `ui` 包。

## 行为要点

- `Run()` 锁定调用 goroutine 的操作系统线程（`runtime.LockOSThread`），初始化后端，先排空 `Run` 前投递的任务，然后循环执行任务、`PollEvents`、`WaitEvents`，直到 `Quit`。
- `Post(func())` 可从任意 goroutine 调用；应用退出或事件循环结束后返回 `ErrClosed`。
- 退出前再排空一次任务队列，保证已接受的任务不丢失；随后销毁所有剩余窗口并 `Terminate` 后端。
- 关闭所有窗口不会停止事件循环——退出策略（最后一个窗口关闭后退出还是驻留）由 `ui` 层决定。
- `pending` WaitGroup 跟踪进行中的 `backend.Wake` 调用，`Terminate` 不会在某个已开始的 wake 完成前执行。

## 测试

```bash
go test ./internal/app -count=1
```

测试基于 `internal/driver/fake` 假后端，不需要显示服务器。
