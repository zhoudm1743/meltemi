# internal/text — 文本栈

把字体文件变成可绘制的文本：按固定字号加载字体，输出 8-bit alpha 覆盖位图和逐字形定位，供渲染后端绘制。文本是独立子系统，不混入具体组件。

## 两条实现路径

- **默认：纯 Go**。整形使用 go-text/typesetting（`shape_gotext.go`），光栅化使用 `x/image/font/opentype`，系统回退字体通过 fontscan（`fontscan_seam.go`）或平台候选查找。不需要 HarfBuzz、FreeType、fontconfig 或 cgo 文本依赖。
- **opt-in cgo 对照**：`-tags meltemi_text_cgo` 启用 HarfBuzz 整形 + FreeType 光栅化（`shape_freetype_cgo.go`、`raster_freetype_cgo.go`），Linux 上另有 fontconfig 集成（`fontconfig_linux_cgo.go`），用于和纯 Go 路径对照验证。

## 能力边界

- 双向文本采用简化的 strong-run 模型（`Direction` LTR/RTL），不是完整 UAX#9 实现。
- 字素边界为文档化子集，不是完整 UAX#29。
- 彩色 emoji 未支持，部分字符落在灰度字体或 notdef。
- `font-weight`/`font-style` 在没有对应字体文件时用掩膜级合成近似：粗体对覆盖位图做 1px 膨胀，斜体按行错切（`SetSyntheticBold`/`SetSyntheticItalic`）；字距与前移不变，编辑光标位置仍按原始 advance 计算。
- Windows 通过 `font_windows.go` 枚举系统字体做回退；其他平台见 `font_other.go`。
- Windows 纯 Go 路径（`font_windows_gotext.go`）对每个字体文件只做一次 go-text 解析，覆盖检查与所有字号/样式的整形共享同一个 `*font.Face`；字体字节也由 `windowsReadFontFile` 统一缓存，避免同一 TTC 被重复读取或按字号重复解析。cgo 路径仍使用 x/image 的字体集合解析。

已验证的支持矩阵与证据等级见 [doc/兼容性.md](../../doc/兼容性.md)。

## 测试

```bash
go test ./internal/text -count=1
go test -race -gcflags=all=-d=checkptr=0 ./internal/text -count=1
```

cgo 路径的测试带 `meltemi_text_cgo` 及平台构建约束，需要相应开发库。
