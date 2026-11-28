# internal/style — CSS 子集样式系统

实现用于给 Meltemi 组件换肤的小型 CSS 子集。这是 internal 包，应用通过 `ui` 的 `App.LoadStyles()` 加载样式表。

## 子集范围

一张样式表是规则列表；每条规则只有一个类型、class 或 id 选择器，外加最多一个状态，以及一组固定声明：

- 选择器：`Button`、`.field`、`#login`，状态 `:hover`、`:focus`、`:disabled`、`:checked`、`:pressed`。
- 声明：颜色、字体、字号、背景、边框、圆角、透明度、内外边距、宽高与 min/max 尺寸、行高、文本对齐（left/center/right，作用于 Label/Button 绘制）、文本装饰（none/underline/line-through，作用于 Label/Button 绘制）。
- 边距语法：`padding` 与 `margin` 简写（1-4 值）加 `padding-top/right/bottom/left`、`margin-top/right/bottom/left` 单边长写；简写重置四个单边，长写只覆盖对应边。`margin` 支持 `auto`：Column/Row 中 auto 边距吸收自由空间（单边全吸、双边均分），主轴上全部 auto 边距先于 `justify-content` 均分剩余空间，交叉轴上优先于对齐并取代默认拉伸。
- 容器位置参数：Column/Row 支持 `align-items`（start/center/end，默认 stretch）、子组件 `align-self` 覆盖、`justify-content`（start/center/end/space-between）；Stack/Scroll 仅应用子组件的 `margin`。
- 颜色值：`#RGB`、`#RRGGBB`、`#RRGGBBAA`、`rgb()`/`rgba()`（逗号分隔，通道支持整数或百分比）和 CSS1 命名色（white、black、transparent、red、green、lime、blue、yellow、aqua、fuchsia、gray、silver、maroon、olive、navy、purple、teal）。
- 继承：`font-family`、`font-size`、`color`、`text-align`、`line-height` 向子组件继承；其余属性（含 margin 与对齐）不继承。
- 不支持复合/后代/分组选择器、媒体查询、`!important`、margin 折叠、绝对定位等；任何超出子集的内容都带源码位置报错，而不是静默忽略。

## 文件划分

- `ast.go`：选择器、状态、声明的语法树。
- `parse.go`：样式表解析与错误定位。
- `value.go`：颜色、长度等声明值解析。
- `resolve.go`：按优先级把规则级联到组件状态；级联按属性合并——高优先级规则只覆盖它声明的属性，未声明的属性继续从低优先级匹配规则取值，同级别后者覆盖前者。简写 `background`/`border` 在应用时清掉它替换的长写，避免低级别长写穿透高级别简写。

`px` 按逻辑单位解释，由后端按窗口缩放换算成物理像素。设计细节见 [doc/总体设计.md](../../doc/总体设计.md) 第 7 节。

## 测试

```bash
go test ./internal/style -count=1
```
