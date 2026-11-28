# internal/desktop — 平台桌面服务

提供托盘和文件对话框等桌面能力，同时不把 D-Bus 连接、Win32 句柄等原生类型暴露给公共 API。这是 internal 包，公共封装在 `ui` 包的 `tray.go` / `dialog.go`。

## 平台实现

| 能力 | Linux | Windows | 其他平台 |
| --- | --- | --- | --- |
| 托盘 | StatusNotifierItem + dbusmenu（`tray_linux.go`、`tray_connect_linux.go`、`dbusmenu_linux.go`） | 通知区域（`tray_windows.go`） | `tray_unsupported.go` 桩 |
| 文件对话框 | XDG Desktop Portal（`dialog_linux.go`） | 系统 `IFileDialog`（`dialog_windows.go`） | `dialog_unsupported.go` 桩 |

平台差异通过构建约束隔离，能力缺失返回 `ErrTrayUnavailable`、`ErrDialogUnavailable` 等明确错误，不静默假装成功；用户取消对话框返回 `ErrDialogCanceled`。

## 约定

- Linux 托盘要求桌面存在 StatusNotifierWatcher；文件对话框要求运行中的 `org.freedesktop.portal.Desktop`。
- 对话框为异步操作，回调在 UI 线程执行；可通过句柄主动取消。
- 当前 X11 后端无法向 portal 提供原生父窗口标识，不承诺对话框与父窗口的模态关系。

## 测试

```bash
go test ./internal/desktop -count=1
```

Linux 专有路径的测试带 `linux` 构建约束；真实桌面行为需按根 README 的 smoke 命令验证。
