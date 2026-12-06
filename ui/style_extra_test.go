package ui

import (
	"testing"

	"github.com/zhoudm1743/meltemi/internal/render"
)

func TestCaretColorStylesEditors(t *testing.T) {
	face := testFace(t)
	want := render.Color{R: 1, A: 1} // #ff0000

	input := Input(nil)
	input.SetValue("A")
	setTreeFace(input, face)
	input.arrange(rect(0, 0, 200, 36))
	input.focused = true
	painter := &stylePainter{}
	input.drawStyled(&drawContext{face: face, painter: painter}, resolved(map[string]string{"caret-color": "#ff0000"}))
	caretFound := false
	for _, op := range painter.ops {
		if op.kind == "rect" && op.rect.Width == 1 && op.rect.Height > 20 {
			caretFound = true
			if op.color != want {
				t.Errorf("Input caret color = %+v, want %+v", op.color, want)
			}
		}
	}
	if !caretFound {
		t.Fatalf("Input painted no caret: %+v", painter.ops)
	}

	area := TextArea(nil)
	area.SetValue("ab")
	setTreeFace(area, face)
	area.arrange(rect(0, 0, 200, 120))
	area.focused = true
	painter = &stylePainter{}
	area.drawStyled(&drawContext{face: face, painter: painter}, resolved(map[string]string{"caret-color": "blue"}))
	areaCaret := false
	lineHeight := area.lineHeight()
	for _, op := range painter.ops {
		if op.kind == "rect" && op.rect.Width == 1 && op.rect.Height == lineHeight {
			areaCaret = true
			if op.color != (render.Color{B: 1, A: 1}) {
				t.Errorf("TextArea caret color = %+v, want blue", op.color)
			}
		}
	}
	if !areaCaret {
		t.Fatalf("TextArea painted no caret: %+v", painter.ops)
	}

	// Without a declaration the caret keeps following the text color.
	painter = &stylePainter{}
	input.drawStyled(&drawContext{face: face, painter: painter}, resolved(nil))
	for _, op := range painter.ops {
		if op.kind == "rect" && op.rect.Width == 1 && op.rect.Height > 20 {
			if op.color != defaultTheme.buttonText {
				t.Errorf("default caret color = %+v, want the text color %+v", op.color, defaultTheme.buttonText)
			}
		}
	}
}

func TestBorderStyleDashedAndDotted(t *testing.T) {
	button := Button("Go")
	button.arrange(rect(0, 0, 100, 40))

	for _, tc := range []struct {
		name   string
		values map[string]string
		want   render.BorderStyle
	}{
		{"shorthand dashed", map[string]string{"border": "2px dashed #ff0000"}, render.BorderDashed},
		{"shorthand dotted", map[string]string{"border": "2px dotted #ff0000"}, render.BorderDotted},
		{"longhand dashed", map[string]string{"border-width": "2px", "border-style": "dashed"}, render.BorderDashed},
		{"longhand dotted", map[string]string{"border-width": "2px", "border-style": "dotted"}, render.BorderDotted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := buttonComponentStyle(button, resolved(tc.values))
			if style.borderStyle != map[render.BorderStyle]string{render.BorderDashed: "dashed", render.BorderDotted: "dotted"}[tc.want] {
				t.Fatalf("resolved borderStyle = %q, want %v", style.borderStyle, tc.want)
			}
			painter := &stylePainter{}
			drawComponentBox(&drawContext{painter: painter}, button.bounds, style)
			var ring *stylePaintOp
			for i := range painter.ops {
				if painter.ops[i].kind == "border" {
					ring = &painter.ops[i]
				}
			}
			if ring == nil {
				t.Fatalf("no border op painted: %+v", painter.ops)
			}
			if ring.borderStyle != tc.want {
				t.Errorf("painted border style = %v, want %v", ring.borderStyle, tc.want)
			}
		})
	}

	// A solid shorthand keeps the plain ring path.
	style := buttonComponentStyle(button, resolved(map[string]string{"border": "2px solid #ff0000"}))
	painter := &stylePainter{}
	drawComponentBox(&drawContext{painter: painter}, button.bounds, style)
	if len(painter.ops) == 0 || painter.ops[len(painter.ops)-1].borderStyle != render.BorderSolid {
		t.Errorf("solid border ops = %+v, want the default solid style", painter.ops)
	}
}

func TestBorderNoneRemovesTheBorder(t *testing.T) {
	// The shorthand and the longhand both flatten the border; ordering
	// follows the cascade (later longhand wins).
	for _, values := range []map[string]string{
		{"border": "none"},
		{"border": "2px solid #ff0000", "border-style": "none"},
	} {
		style := defaultComponentStyle().merge(resolved(values))
		if style.borderWidth != 0 || !style.borderStyled || !style.borderWidthStyled {
			t.Errorf("values %v resolved border width=%v styled=%v widthStyled=%v, want a zero explicit border",
				values, style.borderWidth, style.borderStyled, style.borderWidthStyled)
		}
	}

	// border-style: solid alone neither invents nor removes a border.
	style := defaultComponentStyle().merge(resolved(map[string]string{"border-style": "solid"}))
	if style.borderStyled {
		t.Errorf("border-style solid alone marked the border styled: %+v", style)
	}

	button := Button("Go")
	button.arrange(rect(0, 0, 100, 40))
	button.focused = true
	painter := &stylePainter{}
	button.drawStyled(&drawContext{painter: painter}, resolved(map[string]string{"border": "none"}))
	for _, op := range painter.ops {
		if op.kind == "border" {
			t.Errorf("border:none painted a border ring: %+v", op)
		}
		if op.color == defaultTheme.focusBorder {
			t.Errorf("border:none left a focus-border paint: %+v", op)
		}
	}
}
