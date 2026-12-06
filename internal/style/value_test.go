package style

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseColor(t *testing.T) {
	cases := []struct {
		in   string
		want Color
		ok   bool
	}{
		{"#abc", Color{0xaa, 0xbb, 0xcc, 0xff}, true},
		{"#ABC", Color{0xaa, 0xbb, 0xcc, 0xff}, true},
		{"#aabbcc", Color{0xaa, 0xbb, 0xcc, 0xff}, true},
		{"#AaBbCc", Color{0xaa, 0xbb, 0xcc, 0xff}, true},
		{"#aabbccdd", Color{0xaa, 0xbb, 0xcc, 0xdd}, true},
		{"#01020304", Color{1, 2, 3, 4}, true},
		{"rgb(255, 0, 0)", Color{0xff, 0, 0, 0xff}, true},
		{"rgb(0, 128, 255)", Color{0, 0x80, 0xff, 0xff}, true},
		{"rgb(100%, 0%, 50%)", Color{0xff, 0, 0x80, 0xff}, true},
		{"rgb( 1 , 2 , 3 )", Color{1, 2, 3, 0xff}, true},
		{"rgba(1, 2, 3, 1)", Color{1, 2, 3, 0xff}, true},
		{"rgba(1, 2, 3, 0)", Color{1, 2, 3, 0}, true},
		{"rgba(1, 2, 3, 0.5)", Color{1, 2, 3, 0x80}, true},
		{"RGBA(1, 2, 3, 50%)", Color{1, 2, 3, 0x80}, true},
		{"rgba(1, 2, 3, 50%)", Color{1, 2, 3, 0x80}, true},
		{"white", Color{0xff, 0xff, 0xff, 0xff}, true},
		{"black", Color{0, 0, 0, 0xff}, true},
		{"transparent", Color{0, 0, 0, 0}, true},
		{"red", Color{0xff, 0, 0, 0xff}, true},
		{"green", Color{0, 0x80, 0, 0xff}, true},
		{"lime", Color{0, 0xff, 0, 0xff}, true},
		{"blue", Color{0, 0, 0xff, 0xff}, true},
		{"yellow", Color{0xff, 0xff, 0, 0xff}, true},
		{"aqua", Color{0, 0xff, 0xff, 0xff}, true},
		{"fuchsia", Color{0xff, 0, 0xff, 0xff}, true},
		{"gray", Color{0x80, 0x80, 0x80, 0xff}, true},
		{"Gray", Color{0x80, 0x80, 0x80, 0xff}, true},
		{"silver", Color{0xc0, 0xc0, 0xc0, 0xff}, true},
		{"maroon", Color{0x80, 0, 0, 0xff}, true},
		{"olive", Color{0x80, 0x80, 0, 0xff}, true},
		{"navy", Color{0, 0, 0x80, 0xff}, true},
		{"purple", Color{0x80, 0, 0x80, 0xff}, true},
		{"teal", Color{0, 0x80, 0x80, 0xff}, true},
		{"", Color{}, false},
		{"#", Color{}, false},
		{"#ab", Color{}, false},
		{"#abcde", Color{}, false},
		{"#abcdefg", Color{}, false},
		{"#ggg", Color{}, false},
		{"grey", Color{0x80, 0x80, 0x80, 0xff}, true},
		{"orange", Color{0xff, 0xa5, 0x00, 0xff}, true},
		{"rebeccapurple", Color{0x66, 0x33, 0x99, 0xff}, true},
		{"#abcd", Color{0xaa, 0xbb, 0xcc, 0xdd}, true},
		{"hsl(120, 100%, 50%)", Color{0, 0xff, 0, 0xff}, true},
		{"hsl(0 100% 50%)", Color{0xff, 0, 0, 0xff}, true},
		{"hsl(240deg 100% 50%)", Color{0, 0, 0xff, 0xff}, true},
		{"hsl(210, 50%, 40%)", Color{0x33, 0x66, 0x99, 0xff}, true},
		{"hsla(120, 100%, 50%, 0.5)", Color{0, 0xff, 0, 0x80}, true},
		{"hsl(120 100% 50% / 50%)", Color{0, 0xff, 0, 0x80}, true},
		{"rgb(255 0 0)", Color{0xff, 0, 0, 0xff}, true},
		{"rgb(255 0 0 / 0.5)", Color{0xff, 0, 0, 0x80}, true},
		{"rgba(1, 2, 3)", Color{1, 2, 3, 0xff}, true},
		{"rgb(1, 2, 3, 0.5)", Color{1, 2, 3, 0x80}, true},
		{"red blue", Color{}, false},
		{"rgb()", Color{}, false},
		{"rgb(1, 2)", Color{}, false},
		{"rgb(256, 0, 0)", Color{}, false},
		{"rgb(-1, 0, 0)", Color{}, false},
		{"rgb(1.5, 0, 0)", Color{}, false},
		{"rgb(101%, 0, 0)", Color{}, false},
		{"rgba(1, 2, 3, 1.5)", Color{}, false},
		{"rgba(1, 2, 3, -0.5)", Color{}, false},
		{"rgba(1, 2, 3, 101%)", Color{}, false},
		{"hsl(120, 100, 50%)", Color{}, false},
		{"hsl(120, 100%, 50)", Color{}, false},
		{"hsl(120%, 100%, 50%)", Color{}, false},
		{"rgb(1, 2, 3", Color{}, false},
		{"rgb 1, 2, 3)", Color{}, false},
	}
	for _, tc := range cases {
		got, err := ParseColor(tc.in)
		switch {
		case tc.ok && err != nil:
			t.Errorf("ParseColor(%q) returned error: %v", tc.in, err)
		case !tc.ok && err == nil:
			t.Errorf("ParseColor(%q) = %+v, want error", tc.in, got)
		case tc.ok && got != tc.want:
			t.Errorf("ParseColor(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestParseDimension(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"0", 0, true},
		{"0px", 0, true},
		{"0.0", 0, true},
		{"12px", 12, true},
		{"12.5px", 12.5, true},
		{".5px", 0.5, true},
		{" 8px ", 8, true},
		{"", 0, false},
		{"px", 0, false},
		{"12", 0, false},
		{"0.5", 0, false},
		{"12em", 0, false},
		{"12%", 0, false},
		{"-4px", 0, false},
		{"+4px", 0, false},
		{"4 px", 0, false},
		{"1e3px", 0, false},
		{"4.5.6px", 0, false},
		{"4.5.6", 0, false},
		{"1.px", 0, false},
		{"0.", 0, false},
		{"1.", 0, false},
	}
	for _, tc := range cases {
		got, err := ParseDimension(tc.in)
		switch {
		case tc.ok && err != nil:
			t.Errorf("ParseDimension(%q) returned error: %v", tc.in, err)
		case !tc.ok && err == nil:
			t.Errorf("ParseDimension(%q) = %+v, want error", tc.in, got)
		case tc.ok && got.Value != tc.want:
			t.Errorf("ParseDimension(%q) = %+v, want value %v", tc.in, got, tc.want)
		}
	}
}

func TestParseBorder(t *testing.T) {
	ok := []struct {
		in   string
		want Border
	}{
		{"1px solid red", Border{Width: Dimension{1}, Color: Color{0xff, 0, 0, 0xff}, Style: "solid"}},
		{"1px dashed red", Border{Width: Dimension{1}, Color: Color{0xff, 0, 0, 0xff}, Style: "dashed"}},
		{"2px dotted #aabbccdd", Border{Width: Dimension{2}, Color: Color{0xaa, 0xbb, 0xcc, 0xdd}, Style: "dotted"}},
		{"0 solid #fff", Border{Width: Dimension{0}, Color: Color{0xff, 0xff, 0xff, 0xff}, Style: "solid"}},
		{"2px SOLID #aabbccdd", Border{Width: Dimension{2}, Color: Color{0xaa, 0xbb, 0xcc, 0xdd}, Style: "solid"}},
		{"1.5px solid transparent", Border{Width: Dimension{1.5}, Color: Color{0, 0, 0, 0}, Style: "solid"}},
	}
	for _, tc := range ok {
		got, err := ParseBorder(tc.in)
		if err != nil {
			t.Errorf("ParseBorder(%q) returned error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseBorder(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}

	bad := []string{
		"",
		"solid red",
		"1px none red",
		"1px solid",
		"1px solid red blue",
		"thick solid red",
		"1 px solid red",
		"1px solidred",
		"1px solid #ggg",
	}
	for _, in := range bad {
		if got, err := ParseBorder(in); err == nil {
			t.Errorf("ParseBorder(%q) = %+v, want error", in, got)
		}
	}
}

func TestParseMargin(t *testing.T) {
	ok := []struct {
		in   string
		want []MarginWidth
	}{
		{"8px", []MarginWidth{{Value: 8}}},
		{"8px 16px", []MarginWidth{{Value: 8}, {Value: 16}}},
		{"8px auto", []MarginWidth{{Value: 8}, {Auto: true}}},
		{"auto", []MarginWidth{{Auto: true}}},
		{"1px 2px 3px", []MarginWidth{{Value: 1}, {Value: 2}, {Value: 3}}},
		{"1px auto 3px auto", []MarginWidth{{Value: 1}, {Auto: true}, {Value: 3}, {Auto: true}}},
	}
	for _, tc := range ok {
		got, err := ParseMargin(tc.in)
		if err != nil {
			t.Errorf("ParseMargin(%q) returned error: %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseMargin(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
	for _, in := range []string{"", "  ", "8px 8px 8px 8px 8px", "auto auto auto auto auto", "8em", "-4px", "50%"} {
		if got, err := ParseMargin(in); err == nil {
			t.Errorf("ParseMargin(%q) = %+v, want error", in, got)
		}
	}
	for _, tc := range []struct {
		in   string
		want MarginWidth
	}{
		{"auto", MarginWidth{Auto: true}},
		{"AUTO", MarginWidth{Auto: true}},
		{"12px", MarginWidth{Value: 12}},
	} {
		got, err := ParseMarginWidth(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParseMarginWidth(%q) = %+v, %v; want %+v", tc.in, got, err, tc.want)
		}
	}
	if got, err := ParseMarginWidth("wide"); err == nil {
		t.Errorf("ParseMarginWidth(wide) = %+v, want error", got)
	}
}

func TestStylePaddingMarginShorthandResetsLonghands(t *testing.T) {
	t.Run("later shorthand clears earlier longhands", func(t *testing.T) {
		sheet := mustParse(t, `Column { padding-left: 9px; margin-top: 7px; padding: 4px; margin: 8px; }`)
		got := sheet.Resolve(Meta{Type: "Column"}, Resolved{})
		assertValues(t, got, map[string]string{"padding": "4px", "margin": "8px"})
	})
	t.Run("longhand after shorthand overrides one side", func(t *testing.T) {
		sheet := mustParse(t, `Column { padding: 4px; padding-left: 9px; margin: 8px; margin-top: auto; }`)
		got := sheet.Resolve(Meta{Type: "Column"}, Resolved{})
		assertValues(t, got, map[string]string{"padding": "4px", "padding-left": "9px", "margin": "8px", "margin-top": "auto"})
	})
}

func TestParseCursorAndBorderStyle(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"default", "default"},
		{"Pointer", "pointer"},
		{" text ", "text"},
		{"crosshair", "crosshair"},
	} {
		got, err := ParseCursor(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParseCursor(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"grab", "wait", "", "hand"} {
		if got, err := ParseCursor(in); err == nil {
			t.Errorf("ParseCursor(%q) = %q, want error", in, got)
		}
	}
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"solid", "solid"},
		{"NONE", "none"},
		{"dashed", "dashed"},
		{"Dotted", "dotted"},
	} {
		got, err := ParseBorderStyle(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParseBorderStyle(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	if got, err := ParseBorderStyle("wavy"); err == nil {
		t.Errorf("ParseBorderStyle(wavy) = %q, want error", got)
	}
}

func TestParseBorderNone(t *testing.T) {
	sheet := mustParse(t, "Button { border: none }")
	if got := sheet.Rules[0].Properties[0].Value; got != "none" {
		t.Errorf("border none stored as %q", got)
	}
	border, err := ParseBorder("NONE")
	if err != nil || border.Width.Value != 0 || border.Color.A != 0 {
		t.Errorf("ParseBorder(none) = %+v, %v; want zero width and transparent", border, err)
	}
}

func TestParseCaretColorAndCursor(t *testing.T) {
	for _, tc := range []struct {
		decl  string
		value string
	}{
		{"caret-color: auto", "auto"},
		{"caret-color: #ff0000", "#ff0000"},
		{"caret-color: rgb(1, 2, 3)", "rgb(1, 2, 3)"},
		{"cursor: pointer", "pointer"},
		{"border-style: none", "none"},
		{"border-style: solid", "solid"},
	} {
		sheet := mustParse(t, "Input { "+tc.decl+" }")
		if got := sheet.Rules[0].Properties[0].Value; got != tc.value {
			t.Errorf("%q stored as %q, want %q", tc.decl, got, tc.value)
		}
	}
	for _, decl := range []string{
		"caret-color: banana",
		"cursor: grab",
		"border-style: wavy",
	} {
		if _, err := Parse(strings.NewReader("Input { " + decl + " }")); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", decl)
		}
	}
}

func TestParseTextAlignment(t *testing.T) {
	cases := []struct {
		in   string
		want TextAlignment
		ok   bool
	}{
		{"left", AlignLeft, true},
		{"center", AlignCenter, true},
		{"right", AlignRight, true},
		{"Center", AlignCenter, true},
		{" RIGHT ", AlignRight, true},
		{"justify", AlignLeft, false},
		{"", AlignLeft, false},
		{"middle", AlignLeft, false},
	}
	for _, tc := range cases {
		got, err := ParseTextAlignment(tc.in)
		switch {
		case tc.ok && err != nil:
			t.Errorf("ParseTextAlignment(%q) returned error: %v", tc.in, err)
		case !tc.ok && err == nil:
			t.Errorf("ParseTextAlignment(%q) = %v, want error", tc.in, got)
		case tc.ok && got != tc.want:
			t.Errorf("ParseTextAlignment(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseTextDecoration(t *testing.T) {
	cases := []struct {
		in   string
		want TextDecoration
		ok   bool
	}{
		{"none", DecorationNone, true},
		{"underline", DecorationUnderline, true},
		{"line-through", DecorationLineThrough, true},
		{"Underline", DecorationUnderline, true},
		{"overline", DecorationNone, false},
		{"", DecorationNone, false},
	}
	for _, tc := range cases {
		got, err := ParseTextDecoration(tc.in)
		switch {
		case tc.ok && err != nil:
			t.Errorf("ParseTextDecoration(%q) returned error: %v", tc.in, err)
		case !tc.ok && err == nil:
			t.Errorf("ParseTextDecoration(%q) = %v, want error", tc.in, got)
		case tc.ok && got != tc.want:
			t.Errorf("ParseTextDecoration(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseFontFamilyList(t *testing.T) {
	for _, tc := range []struct {
		decl  string
		value string
	}{
		{`font-family: "Source Han", sans-serif`, "Source Han, sans-serif"},
		{`font-family: A, "B C", GoRegular`, "A, B C, GoRegular"},
		{"font-family: Hei", "Hei"},
	} {
		sheet := mustParse(t, "Button { "+tc.decl+" }")
		if got := sheet.Rules[0].Properties[0].Value; got != tc.value {
			t.Errorf("%q stored as %q, want %q", tc.decl, got, tc.value)
		}
	}
	for _, decl := range []string{
		`font-family: "A", `,
		`font-family: A, `,
		`font-family: A,, B`,
		`font-family: A "B"`,
	} {
		if _, err := Parse(strings.NewReader("Button { " + decl + " }")); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", decl)
		}
	}
}

func TestParseFontWeightAndStyle(t *testing.T) {
	for _, tc := range []struct {
		decl  string
		value string
	}{
		{"font-weight: normal", "normal"},
		{"font-weight: bold", "bold"},
		{"font-weight: 700", "700"},
		{"font-style: normal", "normal"},
		{"font-style: italic", "italic"},
		{"font-style: oblique", "oblique"},
	} {
		sheet := mustParse(t, "Label { "+tc.decl+" }")
		if got := sheet.Rules[0].Properties[0].Value; got != tc.value {
			t.Errorf("%q stored as %q, want %q", tc.decl, got, tc.value)
		}
	}
	for _, decl := range []string{
		"font-weight: 450",
		"font-weight: heavy",
		"font-weight: 1000",
		"font-style: slanted",
	} {
		if _, err := Parse(strings.NewReader("Label { " + decl + " }")); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", decl)
		}
	}
}

func TestParseLineHeightDeclaration(t *testing.T) {
	for _, tc := range []struct {
		decl  string
		value string
	}{
		{"line-height: 24px", "24px"},
		{"line-height: normal", "normal"},
		{"line-height: 1.5px", "1.5px"},
		{"line-height: 1.5", "1.5"},
		{"line-height: 2", "2"},
	} {
		sheet := mustParse(t, "TextArea { "+tc.decl+" }")
		props := sheet.Rules[0].Properties
		if len(props) != 1 || props[0].Value != tc.value {
			t.Errorf("declaration %q stored as %#v, want value %q", tc.decl, props, tc.value)
		}
	}
	for _, decl := range []string{
		"line-height: 150%",
		"line-height: auto",
		"line-height: -2px",
	} {
		if _, err := Parse(strings.NewReader("TextArea { " + decl + " }")); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", decl)
		}
	}
	for _, decl := range []string{
		"text-align: middle",
		"text-decoration: blink",
		"min-width: -4px",
		"max-height: 50%",
		"margin: 4px 8px 2px 1px 0",
		"margin: 1px 2px 3px 4px 5px",
		"margin: auto auto auto auto auto",
		"align-items: stretch",
		"align-self: baseline",
		"justify-content: space-around",
	} {
		if _, err := Parse(strings.NewReader("Label { " + decl + " }")); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", decl)
		}
	}
	for _, decl := range []string{
		"margin: 0",
		"margin: 8px 16px",
		"align-items: start",
		"align-items: center",
		"align-items: end",
		"align-self: end",
		"justify-content: start",
		"justify-content: space-between",
	} {
		if _, err := Parse(strings.NewReader("Column { " + decl + " }")); err != nil {
			t.Errorf("Parse(%q) returned error: %v", decl, err)
		}
	}
}

func TestParsePadding(t *testing.T) {
	ok := []struct {
		in   string
		want []Dimension
	}{
		{"4px", []Dimension{{4}}},
		{"4px 8px", []Dimension{{4}, {8}}},
		{"4px 8px 2px", []Dimension{{4}, {8}, {2}}},
		{"1px 2px 3px 4px", []Dimension{{1}, {2}, {3}, {4}}},
		{"0", []Dimension{{0}}},
	}
	for _, tc := range ok {
		got, err := ParsePadding(tc.in)
		if err != nil {
			t.Errorf("ParsePadding(%q) returned error: %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParsePadding(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}

	bad := []string{
		"",
		"  ",
		"1px 2px 3px 4px 5px",
		"1px nope",
		"solid",
		"1px solid red",
	}
	for _, in := range bad {
		if got, err := ParsePadding(in); err == nil {
			t.Errorf("ParsePadding(%q) = %+v, want error", in, got)
		}
	}
}
