package ui

import (
	"strconv"
	"strings"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

type edgePadding struct {
	top, right, bottom, left float64
}

func uniformPadding(value float64) edgePadding {
	return edgePadding{top: value, right: value, bottom: value, left: value}
}

func (p edgePadding) horizontal() float64 { return p.left + p.right }
func (p edgePadding) vertical() float64   { return p.top + p.bottom }

type componentStyle struct {
	background             render.Color
	text                   render.Color
	borderColor            render.Color
	selection              render.Color
	headerBackground       render.Color
	headerText             render.Color
	headerBackgroundStyled bool
	headerTextStyled       bool
	borderWidth            float64
	borderRadius           float64
	padding                edgePadding
	width                  float64
	height                 float64
	gap                    float64
	fontFamily             string
	fontSize               float64
	fontBold               bool
	fontItalic             bool
	opacity                float64
	minWidth               float64
	minHeight              float64
	maxWidth               float64
	maxHeight              float64
	lineHeight             float64
	textAlign              string
	textDecoration         string
	cursor                 string
	caretColor             render.Color
	caretColorStyled       bool
	borderStyle            string
	borderStyled           bool
	borderColorStyled      bool
	borderWidthStyled      bool
	backgroundStyled       bool
	hasMinWidth            bool
	hasMinHeight           bool
	hasMaxWidth            bool
	hasMaxHeight           bool
}

// clampedSize applies the CSS min/max width/height declarations to the
// natural size: max clamps first, then min, so a min larger than max wins
// the same way it does in CSS.
func (s componentStyle) clampedSize() Size {
	size := Size{Width: s.width, Height: s.height}
	if s.hasMaxWidth && size.Width > s.maxWidth {
		size.Width = s.maxWidth
	}
	if s.hasMinWidth && size.Width < s.minWidth {
		size.Width = s.minWidth
	}
	if s.hasMaxHeight && size.Height > s.maxHeight {
		size.Height = s.maxHeight
	}
	if s.hasMinHeight && size.Height < s.minHeight {
		size.Height = s.minHeight
	}
	return size
}

// textX positions a text run of the given width inside the content rect
// according to the horizontal alignment: left at the content edge, center
// with equal overflow on both sides, right flush with the content edge.
// An empty alignment means left.
// caret resolves the editing caret color: an explicit caret-color wins,
// otherwise the caret follows the text color.
func (s componentStyle) caret() render.Color {
	if s.caretColorStyled {
		return s.caretColor
	}
	return s.text
}

func textX(content render.Rect, width float64, align string) float64 {
	switch align {
	case "center":
		return content.X + (content.Width-width)/2
	case "right":
		return content.X + content.Width - width
	default:
		return content.X
	}
}

// drawTextDecoration paints the underline or line-through bar for one text
// run. The thickness scales with the font size so the line stays visible on
// larger text; the bar spans the rasterized width at the run's position.
func drawTextDecoration(ctx *drawContext, at driver.Point, bitmap text.Bitmap, style componentStyle) {
	var y float64
	switch style.textDecoration {
	case "underline":
		y = at.Y + float64(bitmap.Height)
	case "line-through":
		y = at.Y + float64(bitmap.Height)/2
	default:
		return
	}
	thickness := max(1, style.fontSize/14)
	ctx.DrawRect(render.Rect{
		X:      at.X,
		Y:      y - thickness,
		Width:  float64(bitmap.Width),
		Height: thickness,
	}, style.text)
}

func defaultComponentStyle() componentStyle {
	return componentStyle{fontFamily: DefaultFont, fontSize: defaultFontSize, opacity: 1}
}

func (s componentStyle) merge(resolved internalstyle.Resolved) componentStyle {
	values := resolved.Values
	if opacity, err := internalstyle.ParseOpacity(values["opacity"]); err == nil && values["opacity"] != "" {
		s.opacity = opacity
	}
	for _, name := range []string{"background", "background-color"} {
		if color, ok := styleColor(values, name); ok {
			s.background = color
			s.backgroundStyled = true
		}
	}
	if color, ok := styleColor(values, "color"); ok {
		s.text = color
	}
	if color, ok := styleColor(values, "header-background"); ok {
		s.headerBackground = color
		s.headerBackgroundStyled = true
	}
	if color, ok := styleColor(values, "header-color"); ok {
		s.headerText = color
		s.headerTextStyled = true
	}
	if border, err := internalstyle.ParseBorder(values["border"]); err == nil && values["border"] != "" {
		s.borderWidth = border.Width.Value
		s.borderColor = renderColor(border.Color)
		s.borderStyle = border.Style
		s.borderStyled = true
		s.borderColorStyled = true
		s.borderWidthStyled = true
	}
	if color, ok := styleColor(values, "border-color"); ok {
		s.borderColor = color
		s.borderStyled = true
		s.borderColorStyled = true
	}
	if width, ok := styleDimension(values, "border-width"); ok {
		s.borderWidth = width
		s.borderStyled = true
		s.borderWidthStyled = true
	}
	if radius, ok := styleDimension(values, "border-radius"); ok {
		s.borderRadius = radius
	}
	if padding := resolved.Values["padding"]; padding != "" || resolved.Values["padding-top"] != "" || resolved.Values["padding-right"] != "" ||
		resolved.Values["padding-bottom"] != "" || resolved.Values["padding-left"] != "" {
		s.padding = styledPadding(s.padding, resolved.Values)
	}
	if width, ok := styleDimension(values, "width"); ok {
		s.width = width
	}
	if height, ok := styleDimension(values, "height"); ok {
		s.height = height
	}
	if family := values["font-family"]; family != "" {
		s.fontFamily = family
	}
	if size, ok := styleDimension(values, "font-size"); ok {
		s.fontSize = size
	}
	if weight := strings.ToLower(strings.TrimSpace(values["font-weight"])); weight != "" {
		switch weight {
		case "bold":
			s.fontBold = true
		case "normal":
		default:
			if number, err := strconv.Atoi(weight); err == nil && number >= 600 {
				s.fontBold = true
			}
		}
	}
	if style := strings.ToLower(strings.TrimSpace(values["font-style"])); style == "italic" || style == "oblique" {
		s.fontItalic = true
	}
	if width, ok := styleDimension(values, "min-width"); ok {
		s.minWidth, s.hasMinWidth = width, true
	}
	if height, ok := styleDimension(values, "min-height"); ok {
		s.minHeight, s.hasMinHeight = height, true
	}
	if width, ok := styleDimension(values, "max-width"); ok {
		s.maxWidth, s.hasMaxWidth = width, true
	}
	if height, ok := styleDimension(values, "max-height"); ok {
		s.maxHeight, s.hasMaxHeight = height, true
	}
	if raw := values["line-height"]; raw != "" && raw != "normal" {
		if height, err := internalstyle.ParseDimension(raw); err == nil {
			s.lineHeight = height.Value
		} else if multiplier, err := strconv.ParseFloat(raw, 64); err == nil && multiplier > 0 {
			// A unitless line-height is a multiple of the font size.
			s.lineHeight = multiplier * s.fontSize
		}
	}
	if align := values["text-align"]; align != "" {
		s.textAlign = strings.ToLower(align)
	}
	if decoration := values["text-decoration"]; decoration != "" {
		s.textDecoration = strings.ToLower(decoration)
	}
	if cursor := values["cursor"]; cursor != "" {
		s.cursor = strings.ToLower(cursor)
	}
	// caret-color: auto (or absent) follows the text color.
	if caret := values["caret-color"]; caret != "" && !strings.EqualFold(caret, "auto") {
		if color, ok := styleColor(values, "caret-color"); ok {
			s.caretColor = color
			s.caretColorStyled = true
		}
	}
	// border-style: none removes the border regardless of width; dashed and
	// dotted select the stroke pattern of the border ring (dashing the
	// theme border when no width is declared); solid is the theme default
	// and changes nothing by itself.
	if borderStyle := strings.ToLower(values["border-style"]); borderStyle != "" {
		switch borderStyle {
		case "none":
			s.borderWidth = 0
			s.borderStyled = true
			s.borderWidthStyled = true
			s.borderStyle = ""
		case "dashed", "dotted":
			s.borderStyle = borderStyle
			s.borderStyled = true
		}
	}
	return s
}

func styleColor(values map[string]string, name string) (render.Color, bool) {
	value, ok := values[name]
	if !ok {
		return render.Color{}, false
	}
	parsed, err := internalstyle.ParseColor(value)
	if err != nil {
		return render.Color{}, false
	}
	return renderColor(parsed), true
}

func renderColor(color internalstyle.Color) render.Color {
	return render.Color{
		R: float32(color.R) / 255,
		G: float32(color.G) / 255,
		B: float32(color.B) / 255,
		A: float32(color.A) / 255,
	}
}

func styleDimension(values map[string]string, name string) (float64, bool) {
	value, ok := values[name]
	if !ok {
		return 0, false
	}
	parsed, err := internalstyle.ParseDimension(value)
	if err != nil {
		return 0, false
	}
	return parsed.Value, true
}

func expandPadding(values []internalstyle.Dimension) edgePadding {
	switch len(values) {
	case 1:
		return uniformPadding(values[0].Value)
	case 2:
		return edgePadding{top: values[0].Value, right: values[1].Value, bottom: values[0].Value, left: values[1].Value}
	case 3:
		return edgePadding{top: values[0].Value, right: values[1].Value, bottom: values[2].Value, left: values[1].Value}
	case 4:
		return edgePadding{top: values[0].Value, right: values[1].Value, bottom: values[2].Value, left: values[3].Value}
	default:
		return edgePadding{}
	}
}

// styledPadding resolves the padding shorthand and the four side longhands
// over a base value: the shorthand resets all four sides, a longhand
// overrides just its side, and with no declaration the base stays.
func styledPadding(base edgePadding, values map[string]string) edgePadding {
	padding := base
	if raw := values["padding"]; raw != "" {
		if dims, err := internalstyle.ParsePadding(raw); err == nil {
			padding = expandPadding(dims)
		}
	}
	if value, ok := styleDimension(values, "padding-top"); ok {
		padding.top = value
	}
	if value, ok := styleDimension(values, "padding-right"); ok {
		padding.right = value
	}
	if value, ok := styleDimension(values, "padding-bottom"); ok {
		padding.bottom = value
	}
	if value, ok := styleDimension(values, "padding-left"); ok {
		padding.left = value
	}
	return padding
}

func labelComponentStyle(label *LabelWidget, resolved internalstyle.Resolved) componentStyle {
	bitmap := label.rasterize()
	s := defaultComponentStyle()
	s.text = defaultTheme.labelText
	s.borderColor = defaultTheme.labelText
	s.width = float64(bitmap.Width)
	s.height = float64(bitmap.Height)
	s = s.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		s.width = float64(bitmap.Width) + s.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = float64(bitmap.Height) + s.padding.vertical()
	}
	return s
}

func buttonComponentStyle(button *ButtonWidget, resolved internalstyle.Resolved) componentStyle {
	bitmap := button.rasterize()
	s := defaultComponentStyle()
	s.background = button.background(defaultTheme)
	s.text = button.foreground(defaultTheme)
	s.borderColor = defaultTheme.focusBorder
	s.padding = edgePadding{left: buttonPaddingX, right: buttonPaddingX}
	s.textAlign = "center"
	s = s.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		s.width = float64(bitmap.Width) + s.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = max(buttonHeight, float64(bitmap.Height)+s.padding.vertical())
	}
	return s
}

// radioGroupComponentStyle resolves the indicator and labels of a radio
// group. The stylesheet background fills the indicator interior (the theme's
// accent dot by default when the option is selected) and border values style
// the ring; width, height and padding grow the natural indicator-plus-label
// size the way Checkbox does.
func radioGroupComponentStyle(rg *RadioGroupWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = defaultTheme.checkboxBackground
	s.text = defaultTheme.buttonText
	if !rg.enabled {
		s.background = defaultTheme.checkboxBackgroundDisabled
		s.text = defaultTheme.buttonTextDisabled
	}
	s.borderColor = defaultTheme.checkboxBorder
	s.borderWidth = radioBorderWidth
	labelWidth := 0.0
	height := 0.0
	for i, rowHeight := range rg.rowHeights() {
		height += rowHeight
		if i < len(rg.blocks) {
			labelWidth = max(labelWidth, float64(rg.blocks[i].rasterize().Width))
		}
	}
	s.width = 0
	s.height = 0
	if len(rg.blocks) > 0 {
		s.width = radioIndicatorSize + radioTextGap + labelWidth
		s.height = height
	}
	s = s.merge(resolved)
	if len(rg.blocks) > 0 {
		if _, ok := styleDimension(resolved.Values, "width"); !ok {
			s.width = radioIndicatorSize + radioTextGap + labelWidth + s.padding.horizontal()
		}
		if _, ok := styleDimension(resolved.Values, "height"); !ok {
			s.height = height + s.padding.vertical()
		}
	}
	return s
}

// selectComponentStyle resolves the box, value and arrow of a select. It
// follows the input contract: the stylesheet background fills the box, the
// border values style the frame, and an explicit width or height wins over
// the natural size, which always leaves room for the arrow zone and covers
// the longest option or the placeholder.
func selectComponentStyle(sel *SelectWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = defaultTheme.inputBackground
	s.text = defaultTheme.buttonText
	if !sel.enabled {
		s.background = defaultTheme.inputDisabledBackground
		s.text = defaultTheme.buttonTextDisabled
	}
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = inputBorderWidth
	s.padding = edgePadding{left: inputPaddingX, right: inputPaddingX}
	sel.display.setText(sel.displayText())
	text := sel.display.rasterize()
	s.width = max(inputNaturalWidth, float64(text.Width)+2*inputPaddingX+selectArrowWidth+selectArrowGap)
	s.height = inputHeight
	s = s.merge(resolved)
	if padding := resolved.Values["padding"]; padding != "" {
		if _, err := internalstyle.ParsePadding(padding); err == nil {
			if _, ok := styleDimension(resolved.Values, "width"); !ok {
				s.width = max(inputNaturalWidth, float64(text.Width)+s.padding.horizontal()+selectArrowWidth+selectArrowGap)
			}
			if _, ok := styleDimension(resolved.Values, "height"); !ok {
				s.height = max(inputHeight, float64(text.Height)+s.padding.vertical())
			}
		}
	}
	return s
}

// selectPopupComponentStyle resolves the popup box of a select. Like the
// menu popup it is a white rounded frame with a thin border; the rows draw
// their own highlight fill and text on top.
// sliderComponentStyle resolves the track and thumb of a slider. The
// stylesheet background fills the thumb and the border values style the
// thumb ring, matching the Checkbox contract; the track and value fill stay
// on the theme palette. Width, height and padding size the control, and an
// explicit width or height wins over the natural 200x20.
func sliderComponentStyle(s *SliderWidget, resolved internalstyle.Resolved) componentStyle {
	st := defaultComponentStyle()
	st.background = defaultTheme.checkboxBackground
	if !s.enabled {
		st.background = defaultTheme.checkboxBackgroundDisabled
	}
	st.text = defaultTheme.buttonText
	st.borderColor = defaultTheme.checkboxBorder
	st.borderWidth = sliderThumbBorderWidth
	st.width = sliderNaturalWidth
	st.height = sliderNaturalHeight
	st = st.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		st.width = sliderNaturalWidth + st.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		st.height = sliderNaturalHeight + st.padding.vertical()
	}
	return st
}

// progressComponentStyle resolves a progress bar. The stylesheet background
// fills the value bar; width, height and padding size the bar like the other
// controls, and an explicit width or height wins over the natural 200x8.
func progressComponentStyle(p *ProgressBarWidget, resolved internalstyle.Resolved) componentStyle {
	st := defaultComponentStyle()
	st.background = defaultTheme.sliderFill
	st.width = progressNaturalWidth
	st.height = progressNaturalHeight
	st = st.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		st.width = progressNaturalWidth + st.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		st.height = progressNaturalHeight + st.padding.vertical()
	}
	return st
}

// listComponentStyle resolves the box and row palette of a list. The
// stylesheet background fills the box, the border values style the frame,
// the selection color fills the selected row, and width/height override
// the natural size (natural height is the full row stack plus the border,
// so a fixed height plus the built-in scrolling shows long lists
// virtualized).
func listComponentStyle(list *ListWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = defaultTheme.inputBackground
	s.text = defaultTheme.buttonText
	if !list.enabled {
		s.background = defaultTheme.inputDisabledBackground
		s.text = defaultTheme.buttonTextDisabled
	}
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = inputBorderWidth
	s.selection = defaultTheme.inputSelection
	s.padding = edgePadding{left: listPaddingX, right: listPaddingX}
	s.width = listNaturalWidth
	s.height = listRowHeight
	s = s.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		widest := 0.0
		for index := range list.options {
			if bitmap := list.optionBlock(index).rasterize(); bitmap.Width != 0 {
				widest = max(widest, float64(bitmap.Width))
			}
		}
		s.width = max(listNaturalWidth, widest+s.padding.horizontal())
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		// The border is drawn inside the arranged rect, so reserve it to
		// keep every row fully visible at the natural size.
		s.height = max(listRowHeight, list.rowsHeight()) + 2*s.borderWidth + s.padding.vertical()
	}
	return s
}

func (l *ListWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := listComponentStyle(l, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (l *ListWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	l.drawWithStyle(ctx, listComponentStyle(l, resolved))
}

// tableComponentStyle resolves the box and palette of a table. The header
// strip always draws in the theme's button background; the stylesheet
// background fills the body, the selection color fills the selected row,
// and width/height override the natural size (the full row stack plus the
// fixed header).
func tableComponentStyle(table *TableWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = defaultTheme.inputBackground
	s.text = defaultTheme.buttonText
	if !table.enabled {
		s.background = defaultTheme.inputDisabledBackground
		s.text = defaultTheme.buttonTextDisabled
	}
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = inputBorderWidth
	s.selection = defaultTheme.inputSelection
	s.headerBackground = defaultTheme.buttonBackground
	s.headerText = defaultTheme.buttonText
	if !table.enabled {
		s.headerBackground = defaultTheme.buttonBackgroundDisabled
		s.headerText = defaultTheme.buttonTextDisabled
	}
	s.width = tableNaturalWidth
	s.height = tableHeaderHeight
	s = s.merge(resolved)
	// Without an explicit header palette, derive one from the table body so
	// a dark stylesheet gets a dark header automatically rather than the
	// light theme gray.
	s.headerBackground, s.headerText = tableHeaderPalette(s)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		total := 0.0
		for i := range table.headers {
			if i < len(table.widths) && table.widths[i] > 0 {
				total += table.widths[i]
			} else {
				total += tableDefaultColumnWidth
			}
		}
		s.width = max(tableNaturalWidth, total) + 2*s.borderWidth + s.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = tableHeaderHeight + table.rowsHeight() + 2*s.borderWidth + s.padding.vertical()
	}
	return s
}

// tableHeaderPalette derives a contrasting header from the table body when
// the stylesheet does not declare header-background/header-color. Light
// bodies get a slightly darker strip with the body text color; dark bodies
// get a slightly lighter strip with near-white text.
func tableHeaderPalette(s componentStyle) (background, text render.Color) {
	background, text = s.headerBackground, s.headerText
	luminance := 0.299*float64(s.background.R) + 0.587*float64(s.background.G) + 0.114*float64(s.background.B)
	if !s.headerBackgroundStyled {
		if luminance < 0.5 {
			background = mixColor(s.background, render.Color{R: 1, G: 1, B: 1, A: s.background.A}, 0.10)
		} else {
			background = mixColor(s.background, render.Color{R: 0, G: 0, B: 0, A: s.background.A}, 0.08)
		}
	}
	if !s.headerTextStyled {
		if luminance < 0.5 {
			text = color(0.95, 0.95, 0.95)
		} else {
			text = s.text
		}
	}
	return background, text
}

func mixColor(a, b render.Color, amount float64) render.Color {
	t := float32(amount)
	return render.Color{
		R: a.R + (b.R-a.R)*t,
		G: a.G + (b.G-a.G)*t,
		B: a.B + (b.B-a.B)*t,
		A: a.A + (b.A-a.A)*t,
	}
}

// treeComponentStyle resolves the box and palette of a tree. The
// stylesheet background fills the box, the selection color fills the
// selected row and width/height override the natural size (the full
// visible row stack).
func treeComponentStyle(tree *TreeWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = defaultTheme.inputBackground
	s.text = defaultTheme.buttonText
	if !tree.enabled {
		s.background = defaultTheme.inputDisabledBackground
		s.text = defaultTheme.buttonTextDisabled
	}
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = inputBorderWidth
	s.selection = defaultTheme.inputSelection
	s.width = treeNaturalWidth
	s.height = treeRowHeight
	s = s.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		widest := 0.0
		for _, row := range tree.flat {
			if bitmap := tree.block(row.node).rasterize(); bitmap.Width != 0 {
				width := float64(row.depth)*treeIndent + treeDisclosureWidth + float64(bitmap.Width)
				widest = max(widest, width)
			}
		}
		s.width = max(treeNaturalWidth, widest+s.padding.horizontal())
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = max(treeRowHeight, float64(len(tree.flat))*treeRowHeight) + 2*s.borderWidth + s.padding.vertical()
	}
	return s
}

func (t *TableWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	// Natural measurement has no arranged width yet; wrap cells against the
	// explicit/default column widths so multi-line rows report a sensible
	// natural height. arrange re-flows against the real widths afterwards.
	t.layoutCells(t.naturalColumnWidths())
	t.rebuildOffsets()
	s := tableComponentStyle(t, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (t *TableWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	t.drawWithStyle(ctx, tableComponentStyle(t, resolved))
}

func (t *TreeWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := treeComponentStyle(t, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (t *TreeWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	t.drawWithStyle(ctx, treeComponentStyle(t, resolved))
}

func selectPopupComponentStyle(popup *selectPopupWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = color(1, 1, 1)
	s.text = defaultTheme.buttonText
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = selectPopupBorderWidth
	s.borderRadius = selectPopupBorderRadius
	s.padding = uniformPadding(selectPopupPadding)
	return s.merge(resolved)
}

// selectItemHeight returns the height of one popup row: the larger of the
// minimum and the rasterized option text with its vertical padding.
func selectItemHeight(bitmap *text.Bitmap) float64 {
	return max(selectItemMinHeight, float64(bitmap.Height)+2*selectItemPaddingY)
}

// checkboxComponentStyle resolves the box and label of a checkbox. The
// stylesheet background fills the box — the theme's accent by default when
// the checkbox is checked — and border values style the box ring; width,
// height and padding grow the natural box-plus-label size the way Button
// does.
func checkboxComponentStyle(checkbox *CheckboxWidget, resolved internalstyle.Resolved) componentStyle {
	bitmap := checkbox.rasterize()
	s := defaultComponentStyle()
	s.background = checkbox.boxBackground(defaultTheme)
	s.text = checkbox.foreground(defaultTheme)
	s.borderColor = defaultTheme.checkboxBorder
	s.borderWidth = checkboxBorderWidth
	labelWidth := 0.0
	labelHeight := 0.0
	if checkbox.text != "" {
		labelWidth = checkboxTextGap + float64(bitmap.Width)
		labelHeight = float64(bitmap.Height)
	}
	s.width = checkboxBoxSize + labelWidth
	s.height = max(checkboxBoxSize, labelHeight)
	s = s.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		s.width = checkboxBoxSize + labelWidth + s.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = max(checkboxBoxSize, labelHeight+s.padding.vertical())
	}
	return s
}

func inputComponentStyle(input *InputWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = defaultTheme.inputBackground
	s.text = defaultTheme.buttonText
	if !input.enabled {
		s.background = defaultTheme.inputDisabledBackground
		s.text = defaultTheme.buttonTextDisabled
	}
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = inputBorderWidth
	s.selection = defaultTheme.inputSelection
	s.padding = edgePadding{left: inputPaddingX, right: inputPaddingX}
	s.width = inputNaturalWidth
	s.height = inputHeight
	s = s.merge(resolved)
	if resolved.Values["padding"] != "" {
		metrics := input.textMetrics()
		if _, ok := styleDimension(resolved.Values, "width"); !ok {
			s.width = max(inputNaturalWidth, float64(metrics.bitmap.Width)+s.padding.horizontal())
		}
		if _, ok := styleDimension(resolved.Values, "height"); !ok {
			s.height = max(inputHeight, float64(metrics.bitmap.Height)+s.padding.vertical())
		}
	}
	return s
}

func textAreaComponentStyle(area *TextAreaWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = defaultTheme.inputBackground
	s.text = defaultTheme.buttonText
	if !area.enabled {
		s.background = defaultTheme.inputDisabledBackground
		s.text = defaultTheme.buttonTextDisabled
	}
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = inputBorderWidth
	s.selection = defaultTheme.inputSelection
	s.padding = edgePadding{top: textAreaPaddingY, right: inputPaddingX, bottom: textAreaPaddingY, left: inputPaddingX}
	s.width = textAreaNaturalWidth
	s.height = textAreaNaturalHeight
	s = s.merge(resolved)
	if resolved.Values["padding"] != "" {
		metrics := area.textMetrics()
		contentWidth := 0.0
		for _, line := range metrics.lines {
			contentWidth = max(contentWidth, float64(line.bitmap.Width))
		}
		contentHeight := float64(len(metrics.lines)) * metrics.lineHeight
		if _, ok := styleDimension(resolved.Values, "width"); !ok {
			s.width = max(textAreaNaturalWidth, contentWidth+s.padding.horizontal())
		}
		if _, ok := styleDimension(resolved.Values, "height"); !ok {
			s.height = max(textAreaNaturalHeight, contentHeight+s.padding.vertical())
		}
	}
	return s
}

func imageComponentStyle(image *ImageWidget, resolved internalstyle.Resolved) componentStyle {
	width, height := image.source.Size()
	s := defaultComponentStyle()
	s.width = float64(width)
	s.height = float64(height)
	s = s.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		s.width = float64(width) + s.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = float64(height) + s.padding.vertical()
	}
	return s
}

func (image *ImageWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := imageComponentStyle(image, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (image *ImageWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	image.drawWithStyle(ctx, imageComponentStyle(image, resolved))
}

// tabsComponentStyle resolves the tab widget chrome. The stylesheet
// background fills the whole widget bounds, color styles the title texts and
// padding insets the strip and page together; the size stays content-driven
// like the box layouts.
func tabsComponentStyle(tabs *TabsWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.text = defaultTheme.buttonText
	if !tabs.enabled {
		s.text = defaultTheme.buttonTextDisabled
	}
	return s.merge(resolved)
}

// containerComponentStyle resolves the gap and padding of the box
// layouts. An explicit Go value takes priority over the stylesheet value.
// Column, Row and Stack share it; Stack passes no gap.
func containerComponentStyle(gap, padding float64, gapExplicit, paddingExplicit bool, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.gap = gap
	s.padding = uniformPadding(padding)
	if !gapExplicit {
		if value, ok := styleDimension(resolved.Values, "gap"); ok {
			s.gap = value
		}
	}
	if !paddingExplicit {
		s.padding = styledPadding(s.padding, resolved.Values)
	}
	return s
}

// stackComponentStyle resolves the stack padding; a stack has no gap, and
// a stylesheet gap must not invent one.
func stackComponentStyle(padding float64, paddingExplicit bool, resolved internalstyle.Resolved) componentStyle {
	return containerComponentStyle(0, padding, true, paddingExplicit, resolved)
}

// scrollComponentStyle resolves the scroll padding; a scroll holds a single
// content child, so a stylesheet gap has nothing to space and is ignored.
func scrollComponentStyle(padding float64, paddingExplicit bool, resolved internalstyle.Resolved) componentStyle {
	return containerComponentStyle(0, padding, true, paddingExplicit, resolved)
}

func menuBarComponentStyle(bar *menuBarWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = color(0.94, 0.94, 0.94)
	s.borderColor = defaultTheme.inputBorder
	s.padding = uniformPadding(2)
	if bar.popup {
		s.background = color(1, 1, 1)
		s.borderWidth = 1
		s.borderRadius = 4
		s.padding = uniformPadding(4)
	}
	return s.merge(resolved)
}

func menuItemComponentStyle(item *menuItemWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.text = defaultTheme.buttonText
	s.borderColor = defaultTheme.inputBorder
	s.padding = edgePadding{top: 3, right: 8, bottom: 3, left: 8}
	if item.menu != nil {
		s.padding = edgePadding{top: 2, right: 12, bottom: 2, left: 12}
	}
	if item.model != nil && !item.model.enabled {
		s.text = defaultTheme.buttonTextDisabled
	}
	switch {
	case item.pressed || item.open:
		s.background = defaultTheme.buttonBackgroundActive
	case item.hover:
		s.background = defaultTheme.buttonBackgroundHover
	}
	s = s.merge(resolved)

	bitmap := item.rasterize()
	naturalWidth := float64(bitmap.Width) + s.padding.horizontal()
	naturalHeight := max(menuItemDefaultHeight, float64(bitmap.Height)+s.padding.vertical())
	if item.menu == nil {
		naturalWidth += menuCheckWidth
		if shortcut := item.shortcutBlock.rasterize(); shortcut.Width != 0 {
			naturalWidth += float64(shortcut.Width) + 12
		}
		if item.arrowBlock.text != "" {
			naturalWidth += menuArrowWidth
		}
		naturalWidth = max(menuPopupMinWidth, naturalWidth)
	}
	if item.model != nil && item.model.separator {
		naturalWidth = menuPopupMinWidth
		naturalHeight = menuSeparatorHeight
	}
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		s.width = naturalWidth
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = naturalHeight
	}
	return s
}

func unresolvedStyle() internalstyle.Resolved { return internalstyle.Resolved{} }

func (label *LabelWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := labelComponentStyle(label, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (label *LabelWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	label.drawWithStyle(ctx, labelComponentStyle(label, resolved))
}

func (button *ButtonWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := buttonComponentStyle(button, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (button *ButtonWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	button.drawWithStyle(ctx, buttonComponentStyle(button, resolved))
}

func (checkbox *CheckboxWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := checkboxComponentStyle(checkbox, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (checkbox *CheckboxWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	checkbox.drawWithStyle(ctx, checkboxComponentStyle(checkbox, resolved))
}

func (rg *RadioGroupWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := radioGroupComponentStyle(rg, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (rg *RadioGroupWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	rg.drawWithStyle(ctx, radioGroupComponentStyle(rg, resolved))
}

func (sel *SelectWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := selectComponentStyle(sel, resolved)
	return clampSize(s.clampedSize(), constraints)
}

func (sel *SelectWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	sel.drawWithStyle(ctx, selectComponentStyle(sel, resolved))
}

func (s *SliderWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	st := sliderComponentStyle(s, resolved)
	return clampSize(st.clampedSize(), constraints)
}

func (s *SliderWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	s.drawWithStyle(ctx, sliderComponentStyle(s, resolved))
}

func (p *ProgressBarWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	st := progressComponentStyle(p, resolved)
	return clampSize(st.clampedSize(), constraints)
}

func (p *ProgressBarWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	p.drawWithStyle(ctx, progressComponentStyle(p, resolved))
}

func (input *InputWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	input.resolved = resolved
	return input.measure(constraints)
}

func (input *InputWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	input.resolved = resolved
	input.drawWithStyle(ctx, inputComponentStyle(input, resolved))
}

func (area *TextAreaWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	area.resolved = resolved
	return area.measure(constraints)
}

func (area *TextAreaWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	area.resolved = resolved
	area.drawWithStyle(ctx, textAreaComponentStyle(area, resolved))
}

func insetStyleRect(bounds render.Rect, inset float64) render.Rect {
	inset = max(inset, 0)
	return intersectRects(render.Rect{
		X:      bounds.X + inset,
		Y:      bounds.Y + inset,
		Width:  bounds.Width - 2*inset,
		Height: bounds.Height - 2*inset,
	}, bounds)
}

func styleContentRect(bounds render.Rect, style componentStyle) render.Rect {
	padded := intersectRects(render.Rect{
		X:      bounds.X + style.padding.left,
		Y:      bounds.Y + style.padding.top,
		Width:  bounds.Width - style.padding.horizontal(),
		Height: bounds.Height - style.padding.vertical(),
	}, bounds)
	return intersectRects(padded, insetStyleRect(bounds, style.borderWidth))
}

func drawComponentBox(ctx *drawContext, bounds render.Rect, style componentStyle) {
	if style.background.A != 0 {
		ctx.DrawRoundedRect(bounds, style.background, style.borderRadius)
	}
	if style.borderWidth > 0 {
		switch style.borderStyle {
		case "dashed":
			ctx.DrawRoundedBorderStyled(bounds, style.borderColor, style.borderRadius, style.borderWidth, render.BorderDashed)
		case "dotted":
			ctx.DrawRoundedBorderStyled(bounds, style.borderColor, style.borderRadius, style.borderWidth, render.BorderDotted)
		default:
			ctx.DrawRoundedBorder(bounds, style.borderColor, style.borderRadius, style.borderWidth)
		}
	}
}
