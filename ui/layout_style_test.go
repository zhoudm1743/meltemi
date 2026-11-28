package ui

import (
	"image"
	"testing"
)

// styledImage returns an Image of the given natural size carrying resolved
// stylesheet values, so layout tests can exercise margin, alignment and
// distribution declarations without a face or rasterization.
func styledImage(width, height int, values map[string]string) *ImageWidget {
	widget := Image(image.NewNRGBA(image.Rect(0, 0, width, height)))
	widget.setResolved(resolved(values))
	return widget
}

func TestColumnMarginInsetsChildren(t *testing.T) {
	a := styledImage(40, 10, nil)
	b := styledImage(40, 10, map[string]string{"margin": "10px 20px"})
	column := Column(a, b)

	// Margins grow the natural size: the widest outer width wins (40+40
	// horizontal margin) and heights accumulate with the vertical margins.
	if got, want := column.measure(Constraints{}), size(80, 40); got != want {
		t.Fatalf("column measure = %v, want %v", got, want)
	}
	column.arrange(rect(0, 0, 100, 100))
	if got, want := a.bounds, rect(0, 0, 100, 10); got != want {
		t.Errorf("first child bounds = %v, want stretched %v", got, want)
	}
	// Margin box starts at y=10+10; the border box is inset by 20 left,
	// and stretch shrinks by the horizontal margins (100-40).
	if got, want := b.bounds, rect(20, 20, 60, 10); got != want {
		t.Errorf("margined child bounds = %v, want %v", got, want)
	}
}

func TestRowMarginInsetsChildren(t *testing.T) {
	a := styledImage(10, 40, nil)
	b := styledImage(10, 40, map[string]string{"margin": "20px 10px"})
	row := Row(a, b)

	if got, want := row.measure(Constraints{}), size(40, 80); got != want {
		t.Fatalf("row measure = %v, want %v", got, want)
	}
	row.arrange(rect(0, 0, 100, 100))
	if got, want := a.bounds, rect(0, 0, 10, 100); got != want {
		t.Errorf("first child bounds = %v, want stretched %v", got, want)
	}
	if got, want := b.bounds, rect(20, 20, 10, 60); got != want {
		t.Errorf("margined child bounds = %v, want %v", got, want)
	}
}

func TestStackMarginInsetsChildren(t *testing.T) {
	back := styledImage(40, 10, nil)
	front := styledImage(40, 10, map[string]string{"margin": "10px 20px"})
	stack := Stack(back, front)
	stack.measure(Constraints{})
	stack.arrange(rect(0, 0, 100, 100))
	if got, want := front.bounds, rect(20, 10, 60, 80); got != want {
		t.Errorf("stacked margined child bounds = %v, want %v", got, want)
	}
}

func TestColumnAlignItems(t *testing.T) {
	cases := []struct {
		name  string
		align string
		wantX float64
	}{
		{"start", "start", 0},
		{"center", "center", 30},
		{"end", "end", 60},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			child := styledImage(40, 10, nil)
			column := Column(child)
			column.setResolved(resolved(map[string]string{"align-items": tc.align}))
			column.measure(Constraints{Max: size(100, 100)})
			column.arrange(rect(0, 0, 100, 100))
			if got := child.bounds; got != rect(tc.wantX, 0, 40, 10) {
				t.Errorf("aligned child bounds = %v, want x=%v with measured width", got, tc.wantX)
			}
		})
	}
}

func TestColumnAlignSelfOverridesContainer(t *testing.T) {
	middle := styledImage(20, 10, map[string]string{"align-self": "center"})
	column := Column(middle)
	column.setResolved(resolved(map[string]string{"align-items": "end"}))
	column.measure(Constraints{Max: size(100, 100)})
	column.arrange(rect(0, 0, 100, 100))
	if got, want := middle.bounds, rect(40, 0, 20, 10); got != want {
		t.Errorf("align-self center bounds = %v, want %v", got, want)
	}
}

func TestRowAlignItems(t *testing.T) {
	child := styledImage(10, 40, nil)
	row := Row(child)
	row.setResolved(resolved(map[string]string{"align-items": "end"}))
	row.measure(Constraints{Max: size(100, 100)})
	row.arrange(rect(0, 0, 100, 100))
	if got, want := child.bounds, rect(0, 60, 10, 40); got != want {
		t.Errorf("row end-aligned child bounds = %v, want %v", got, want)
	}
}

func TestColumnJustifyContent(t *testing.T) {
	top := styledImage(10, 10, nil)
	bottom := styledImage(10, 10, nil)
	column := Column(top, bottom)
	column.setResolved(resolved(map[string]string{"justify-content": "end"}))
	column.measure(Constraints{Max: size(100, 100)})
	column.arrange(rect(0, 0, 100, 100))
	if got, want := top.bounds, rect(0, 80, 100, 10); got != want {
		t.Errorf("justify-end first child = %v, want %v", got, want)
	}
	if got, want := bottom.bounds, rect(0, 90, 100, 10); got != want {
		t.Errorf("justify-end second child = %v, want %v", got, want)
	}

	// space-between splits the 80px of free space into one 80px gap.
	first := styledImage(10, 10, nil)
	second := styledImage(10, 10, nil)
	spread := Column(first, second)
	spread.setResolved(resolved(map[string]string{"justify-content": "space-between"}))
	spread.measure(Constraints{Max: size(100, 100)})
	spread.arrange(rect(0, 0, 100, 100))
	if got, want := first.bounds, rect(0, 0, 100, 10); got != want {
		t.Errorf("space-between first child = %v, want %v", got, want)
	}
	if got, want := second.bounds, rect(0, 90, 100, 10); got != want {
		t.Errorf("space-between second child = %v, want %v", got, want)
	}
}

func TestRowJustifyContent(t *testing.T) {
	left := styledImage(10, 10, nil)
	right := styledImage(10, 10, nil)
	row := Row(left, right)
	row.setResolved(resolved(map[string]string{"justify-content": "end"}))
	row.measure(Constraints{Max: size(100, 100)})
	row.arrange(rect(0, 0, 100, 100))
	if got, want := left.bounds, rect(80, 0, 10, 100); got != want {
		t.Errorf("justify-end first child = %v, want %v", got, want)
	}
	if got, want := right.bounds, rect(90, 0, 10, 100); got != want {
		t.Errorf("justify-end second child = %v, want %v", got, want)
	}
}

func TestLayoutAutoMargin(t *testing.T) {
	t.Run("horizontal auto margins center the child", func(t *testing.T) {
		// margin: 0 auto — vertical fixed, horizontal auto: the classic
		// CSS centering, and stretch gives way to the measured width.
		child := styledImage(40, 10, map[string]string{"margin": "0 auto"})
		column := Column(child)
		column.measure(Constraints{Max: size(200, 100)})
		column.arrange(rect(0, 0, 200, 100))
		if got, want := child.bounds, rect(80, 0, 40, 10); got != want {
			t.Errorf("margin 0 auto bounds = %v, want centered %v", got, want)
		}
	})

	t.Run("single auto top margin pushes the child to the bottom", func(t *testing.T) {
		top := styledImage(10, 10, nil)
		bottom := styledImage(10, 10, map[string]string{"margin-top": "auto"})
		column := Column(top, bottom)
		column.measure(Constraints{Max: size(100, 100)})
		column.arrange(rect(0, 0, 100, 100))
		if got, want := bottom.bounds.Y, 90.0; got != want {
			t.Errorf("auto top margin child y = %v, want pushed to bottom %v", got, want)
		}
	})

	t.Run("auto margins absorb space before justify-content", func(t *testing.T) {
		// The auto margin takes the whole free space, so justify-content
		// has nothing left to distribute and the first child stays on top.
		top := styledImage(10, 10, nil)
		bottom := styledImage(10, 10, map[string]string{"margin-top": "auto"})
		column := Column(top, bottom)
		column.setResolved(resolved(map[string]string{"justify-content": "end"}))
		column.measure(Constraints{Max: size(100, 100)})
		column.arrange(rect(0, 0, 100, 100))
		if got, want := top.bounds.Y, 0.0; got != want {
			t.Errorf("first child y = %v, want 0 (auto margin absorbed the free space)", got)
		}
	})

	t.Run("row vertical auto margins center the child", func(t *testing.T) {
		child := styledImage(10, 40, map[string]string{"margin": "auto 0"})
		row := Row(child)
		row.measure(Constraints{Max: size(100, 100)})
		row.arrange(rect(0, 0, 100, 100))
		if got, want := child.bounds, rect(0, 30, 10, 40); got != want {
			t.Errorf("row margin auto 0 bounds = %v, want centered %v", got, want)
		}
	})
}

func TestLayoutPaddingLonghands(t *testing.T) {
	// padding-left alone keeps the other sides at their defaults.
	input := Input(nil)
	input.SetValue("A")
	face := testFace(t)
	setTreeFace(input, face)
	bitmap := input.textMetrics().bitmap
	styled := resolved(map[string]string{"padding-left": "40px"})
	want := Size{Width: max(200, float64(bitmap.Width)+40+inputPaddingX), Height: 36}
	if got := input.measureStyled(Constraints{}, styled); got != want {
		t.Errorf("padding-left measure = %v, want %v", got, want)
	}
	input.arrange(rect(0, 0, want.Width, want.Height))
	if content := input.contentRect(); content.X != 40 {
		t.Errorf("padding-left content x = %v, want 40", content.X)
	}

	// A shorthand followed by a longhand: shorthand resets all sides, the
	// longhand then moves just its side.
	area := TextArea(nil)
	area.SetValue("ab")
	setTreeFace(area, testFace(t))
	area.measureStyled(Constraints{}, resolved(map[string]string{"padding": "4px", "padding-top": "20px"}))
	area.arrange(rect(0, 0, 320, 160))
	if content := area.contentRect(); content != rect(4, 20, 312, 136) {
		t.Errorf("padding shorthand+longhand content = %v, want %v", content, rect(4, 20, 312, 136))
	}
}
