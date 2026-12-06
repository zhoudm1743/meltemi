# internal/style — CSS 子集样式系统

实现用于给 Meltemi 组件换肤的小型 CSS 子集。这是 internal 包，应用通过 `ui` 的 `App.LoadStyles()` 加载样式表。

## 子集范围

一张样式表是规则列表；每条规则只有一个类型、class 或 id 选择器，外加最多一个状态，以及一组固定声明：

- 选择器：简单选择器（类型/class/id 可复合，如 `Button.primary`、`.field:hover`）加状态 `:hover`、`:focus`、`:disabled`、`:checked`、`:pressed`/`:active`（同一状态）、`:enabled`；后代（空格）与子代（`>`）组合器，如 `Column Button`、`Row > Button`（兄弟组合器 `+`/`~` 与通用选择器 `*` 不支持）；逗号分组（`Button, .primary { }`）共享一条声明块；class 是空格分隔的名称列表，`.a` 匹配 `Class("a b")`。
- 级联按 CSS specificity 三元组 (id 数, class+状态数, type 数) 比较，同 specificity 按样式表顺序后者覆盖；后代/子代选择器按祖先链匹配，祖先的状态也参与匹配（如 `Button:hover .hint`）。`!important` 声明在普通声明之后单独级联，优先于任何 specificity。
- 条件规则：`@media` 支持可选 `screen`/`all` 类型加 `(min-width|max-width|min-height|max-height: Npx)` 条件（以 `and` 连接），按窗口内容尺寸在每次应用样式时求值；其他媒体特性报错。
- 自定义属性：`--name: value` 参与级联并默认向子组件继承，属性值中的 `var(--name[, fallback])` 在求值后统一替换；无法解析且无 fallback 的声明按 CSS 语义丢弃（循环引用同样丢弃）。
- 声明：颜色、字体（`font-family`、`font-size`、`font-weight`、`font-style`，字重/斜体在缺少对应字体文件时用掩膜级合成近似）、背景（`background: none` 视为透明）、边框（`border` 简写、`border-width`/`border-color`/`border-style`，样式支持 `solid`/`dashed`/`dotted`，`border: none` / `border-style: none` 移除边框）、圆角、透明度（数字或百分比）、内外边距、宽高与 min/max 尺寸、行高（px、无单位倍率或 `normal`）、文本对齐（left/center/right，作用于 Label/Button 绘制）、文本装饰（none/underline/line-through，作用于 Label/Button 绘制）、`cursor`（default/pointer/text/crosshair，按悬停组件切换原生光标）、`caret-color`（编辑光标颜色，`auto` 跟随文字色）。
- 边距语法：`padding` 与 `margin` 简写（1-4 值）加 `padding-top/right/bottom/left`、`margin-top/right/bottom/left` 单边长写；简写重置四个单边，长写只覆盖对应边。`margin` 支持 `auto`：Column/Row 中 auto 边距吸收自由空间（单边全吸、双边均分），主轴上全部 auto 边距先于 `justify-content` 均分剩余空间，交叉轴上优先于对齐并取代默认拉伸。
- 容器位置参数：Column/Row 支持 `align-items`（start/center/end，默认 stretch）、子组件 `align-self` 覆盖、`justify-content`（start/center/end/space-between）；Stack/Scroll 仅应用子组件的 `margin`。
- 颜色值：`#RGB`、`#RGBA`、`#RRGGBB`、`#RRGGBBAA`、`rgb()`/`rgba()`/`hsl()`/`hsla()`（逗号语法，或现代空格语法加可选的 `/ alpha`；通道支持整数或百分比）和完整的 CSS 命名色集（含 cyan/magenta 与 grey 拼写别名）。`font-family` 支持逗号分隔的回退列表，加载时取第一个已注册的族。
- 继承：`font-family`、`font-size`、`font-weight`、`font-style`、`color`、`text-align`、`line-height`、`cursor`、`caret-color` 向子组件继承；其余属性（含 margin 与对齐）不继承。
- 不支持通用选择器 `*`、兄弟组合器（`+`/`~`）、媒体查询、`!important`、margin 折叠、绝对定位等；任何超出子集的内容都带源码位置报错，而不是静默忽略。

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
