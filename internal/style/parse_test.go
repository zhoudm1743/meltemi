package style

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Sheet {
	t.Helper()
	sheet, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse(%q) returned error: %v", src, err)
	}
	if sheet == nil {
		t.Fatalf("Parse(%q) returned nil sheet", src)
	}
	return sheet
}

func TestMenuStyleSelectors(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   Selector
	}{
		{"MenuBar { color: red; opacity: 0.5 }", testSelector(TypeSelector, "MenuBar", StateNone)},
		{"MenuItem:hover { color: red }", testSelector(TypeSelector, "MenuItem", StateHover)},
		{"MenuItem:pressed { color: red }", testSelector(TypeSelector, "MenuItem", StatePressed)},
		{"MenuItem:disabled { color: red }", testSelector(TypeSelector, "MenuItem", StateDisabled)},
		{"MenuItem:checked { color: red }", testSelector(TypeSelector, "MenuItem", StateChecked)},
	} {
		sheet := mustParse(t, tc.source)
		if got := sheet.Rules[0].Selectors[0]; !reflect.DeepEqual(got, tc.want) {
			t.Errorf("selector %q = %+v, want %+v", tc.source, got, tc.want)
		}
	}
}

func TestParseSelectorsAndRules(t *testing.T) {
	t.Run("order and locations", func(t *testing.T) {
		sheet := mustParse(t, "Button { color: red; background-color: #fff }\n"+
			"#go { width: 10px; }\n"+
			".item { padding: 1px 2px; }\n")

		want := []Rule{
			{
				Selectors: []Selector{testSelector(TypeSelector, "Button", StateNone)},
				Line:      1,
				Properties: []Property{
					{Name: "color", Value: "red", Line: 1, Column: 10},
					{Name: "background-color", Value: "#fff", Line: 1, Column: 22},
				},
			},
			{
				Selectors: []Selector{testSelector(IDSelector, "go", StateNone)},
				Line:      2,
				Properties: []Property{
					{Name: "width", Value: "10px", Line: 2, Column: 7},
				},
			},
			{
				Selectors: []Selector{testSelector(ClassSelector, "item", StateNone)},
				Line:      3,
				Properties: []Property{
					{Name: "padding", Value: "1px 2px", Line: 3, Column: 9},
				},
			},
		}
		if !reflect.DeepEqual(sheet.Rules, want) {
			t.Errorf("rules mismatch\n got: %#v\nwant: %#v", sheet.Rules, want)
		}
	})

	t.Run("component types", func(t *testing.T) {
		for _, name := range []string{"Column", "Row", "Stack", "Scroll", "Spacer", "Label", "Button", "Input", "Password", "TextArea", "Checkbox", "List", "Table", "Tree", "Message", "Image"} {
			sheet := mustParse(t, name+" { color: red }")
			got := sheet.Rules[0].Selectors[0]
			if want := testSelector(TypeSelector, name, StateNone); !reflect.DeepEqual(got, want) {
				t.Errorf("selector for %q = %+v, want %+v", name, got, want)
			}
		}
	})

	t.Run("states", func(t *testing.T) {
		cases := []struct {
			sel  string
			want Selector
		}{
			{"Button:hover", testSelector(TypeSelector, "Button", StateHover)},
			{"Button:focus", testSelector(TypeSelector, "Button", StateFocus)},
			{"Button:disabled", testSelector(TypeSelector, "Button", StateDisabled)},
			{"TextArea:checked", testSelector(TypeSelector, "TextArea", StateChecked)},
			{"Button:pressed", testSelector(TypeSelector, "Button", StatePressed)},
			{".field:hover", testSelector(ClassSelector, "field", StateHover)},
			{"#login:focus", testSelector(IDSelector, "login", StateFocus)},
			{".primary-button2", testSelector(ClassSelector, "primary-button2", StateNone)},
			{"#user_name", testSelector(IDSelector, "user_name", StateNone)},
			{".-lead", testSelector(ClassSelector, "-lead", StateNone)},
			{"#_private", testSelector(IDSelector, "_private", StateNone)},
			{"#a1", testSelector(IDSelector, "a1", StateNone)},
			{".lead-", testSelector(ClassSelector, "lead-", StateNone)},
		}
		for _, tc := range cases {
			sheet := mustParse(t, tc.sel+" { color: red }")
			if got := sheet.Rules[0].Selectors[0]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("selector %q = %+v, want %+v", tc.sel, got, tc.want)
			}
		}
	})

	t.Run("comments", func(t *testing.T) {
		src := "/* leading */\n" +
			"Button /* in selector */ {\n" +
			"  /* before */ color: /* in value */ red; /* after */\n" +
			"  background-color: blue;\n" +
			"}\n" +
			"/* trailing */"
		sheet := mustParse(t, src)
		if len(sheet.Rules) != 1 {
			t.Fatalf("expected 1 rule, got %d", len(sheet.Rules))
		}
		props := sheet.Rules[0].Properties
		if len(props) != 2 || props[0].Value != "red" || props[1].Value != "blue" {
			t.Errorf("unexpected properties: %#v", props)
		}
	})

	t.Run("whitespace", func(t *testing.T) {
		sheet := mustParse(t, "\t\n  Button\n{\n\tcolor:\tred\n}\n")
		props := sheet.Rules[0].Properties
		if len(props) != 1 || props[0].Name != "color" || props[0].Value != "red" {
			t.Errorf("unexpected properties: %#v", props)
		}
	})
}

func TestParseImportantAndCustomProperties(t *testing.T) {
	sheet := mustParse(t, "Button { color: red !important; --accent: #3366ff; background: var(--accent); padding: 4px ! IMPORTANT }")
	props := sheet.Rules[0].Properties
	if len(props) != 4 {
		t.Fatalf("properties = %d, want 4: %+v", len(props), props)
	}
	if props[0].Name != "color" || props[0].Value != "red" || !props[0].Important {
		t.Errorf("important declaration = %+v, want color red with the flag", props[0])
	}
	if props[1].Name != "--accent" || props[1].Value != "#3366ff" || props[1].Important {
		t.Errorf("custom property = %+v, want --accent #3366ff", props[1])
	}
	if props[2].Name != "background" || props[2].Value != "var(--accent)" {
		t.Errorf("var declaration = %+v, want the reference kept for resolve", props[2])
	}
	if !props[3].Important || props[3].Value != "4px" {
		t.Errorf("case-insensitive important = %+v, want padding 4px flagged", props[3])
	}
}

func TestParseMediaBlock(t *testing.T) {
	sheet := mustParse(t, `
@media screen and (min-width: 400px) and (max-height: 300px) {
	Button { color: red }
	Label { color: blue }
}
Button { font-size: 10px }
`)
	if len(sheet.Rules) != 3 {
		t.Fatalf("rules = %d, want 3", len(sheet.Rules))
	}
	for index := 0; index < 2; index++ {
		media := sheet.Rules[index].Media
		if len(media) != 2 {
			t.Fatalf("rule %d media = %+v, want two conditions", index, media)
		}
		if media[0] != (MediaCondition{Feature: "min-width", Value: 400}) ||
			media[1] != (MediaCondition{Feature: "max-height", Value: 300}) {
			t.Errorf("rule %d media = %+v, want min-width 400 and max-height 300", index, media)
		}
	}
	if sheet.Rules[2].Media != nil {
		t.Errorf("unconditional rule media = %+v, want nil", sheet.Rules[2].Media)
	}
}

func TestParseGroupedSelectors(t *testing.T) {
	sheet := mustParse(t, `Button, .primary, #login:hover { color: red }`)
	rule := sheet.Rules[0]
	want := []Selector{
		testSelector(TypeSelector, "Button", StateNone),
		testSelector(ClassSelector, "primary", StateNone),
		testSelector(IDSelector, "login", StateHover),
	}
	if len(rule.Selectors) != len(want) {
		t.Fatalf("grouped selectors = %+v, want %+v", rule.Selectors, want)
	}
	for i := range want {
		if !reflect.DeepEqual(rule.Selectors[i], want[i]) {
			t.Errorf("selector %d = %+v, want %+v", i, rule.Selectors[i], want[i])
		}
	}
}

func TestParseCompoundAndCombinatorSelectors(t *testing.T) {
	sheet := mustParse(t, `
Button.primary:hover { color: red }
Column > Button { color: blue }
MenuBar MenuItem Label { color: green }
`)
	compound := sheet.Rules[0].Selectors[0]
	wantCompound := Selector{Compounds: []CompoundSelector{{
		Simples: []SimpleSelector{
			{Kind: TypeSelector, Name: "Button"},
			{Kind: ClassSelector, Name: "primary"},
		},
		State: StateHover,
	}}}
	if !reflect.DeepEqual(compound, wantCompound) {
		t.Errorf("compound selector = %+v, want %+v", compound, wantCompound)
	}

	child := sheet.Rules[1].Selectors[0]
	wantChild := Selector{
		Compounds:   []CompoundSelector{testSelector(TypeSelector, "Column", StateNone).Compounds[0], testSelector(TypeSelector, "Button", StateNone).Compounds[0]},
		Combinators: []Combinator{Child},
	}
	if !reflect.DeepEqual(child, wantChild) {
		t.Errorf("child selector = %+v, want %+v", child, wantChild)
	}

	descendant := sheet.Rules[2].Selectors[0]
	if len(descendant.Compounds) != 3 || len(descendant.Combinators) != 2 {
		t.Fatalf("descendant selector = %+v, want three compounds", descendant)
	}
	for i, combinator := range descendant.Combinators {
		if combinator != Descendant {
			t.Errorf("combinator %d = %v, want descendant", i, combinator)
		}
	}
}

func TestParseSelectorErrors(t *testing.T) {
	for _, src := range []string{
		"Button + Label { color: red }",
		"Button ~ Label { color: red }",
		"#a#b { color: red }",
		"Button:hover:focus { color: red }",
		"Button ..x { color: red }",
		"Button > { color: red }",
	} {
		if _, err := Parse(strings.NewReader(src)); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", src)
		}
	}
}

func TestParseValuesAndBorder(t *testing.T) {
	decls := []struct {
		decl  string
		name  string
		value string
	}{
		{"color: #abc", "color", "#abc"},
		{"color: #aabbcc", "color", "#aabbcc"},
		{"color: #aabbccdd", "color", "#aabbccdd"},
		{"color: rgb(255, 0, 0)", "color", "rgb(255, 0, 0)"},
		{"color: rgba(16, 32, 48, 0.5)", "color", "rgba(16, 32, 48, 0.5)"},
		{"color: white", "color", "white"},
		{"color: black", "color", "black"},
		{"color: transparent", "color", "transparent"},
		{"color: red", "color", "red"},
		{"color: green", "color", "green"},
		{"color: lime", "color", "lime"},
		{"color: blue", "color", "blue"},
		{"color: yellow", "color", "yellow"},
		{"color: aqua", "color", "aqua"},
		{"color: fuchsia", "color", "fuchsia"},
		{"color: gray", "color", "gray"},
		{"color: silver", "color", "silver"},
		{"color: maroon", "color", "maroon"},
		{"color: olive", "color", "olive"},
		{"color: navy", "color", "navy"},
		{"color: purple", "color", "purple"},
		{"color: teal", "color", "teal"},
		{"background: #123456", "background", "#123456"},
		{"background-color: #654321", "background-color", "#654321"},
		{"border-color: blue", "border-color", "blue"},
		{"header-background: #202020", "header-background", "#202020"},
		{"header-color: white", "header-color", "white"},
		{"border-width: 2px", "border-width", "2px"},
		{"border-radius: 4px", "border-radius", "4px"},
		{"width: 200px", "width", "200px"},
		{"height: 0", "height", "0"},
		{"gap: 8px", "gap", "8px"},
		{"font-size: 14px", "font-size", "14px"},
		{"font-family: SourceHan", "font-family", "SourceHan"},
		{`font-family: "Source Han"`, "font-family", "Source Han"},
		{"font-family: 'Hei'", "font-family", "Hei"},
		{`font-family: "A!"`, "font-family", "A!"},
		{"font-family: 'B!'", "font-family", "B!"},
		{`font-family: "A\"B"`, "font-family", `A"B`},
		{`font-family: "A\"!B"`, "font-family", `A"!B`},
		{`font-family: 'A\'B'`, "font-family", "A'B"},
		{`font-family: 'A\\B'`, "font-family", `A\B`},
		{"border: 1px solid red", "border", "1px solid red"},
		{"border: 2px solid #aabbccdd", "border", "2px solid #aabbccdd"},
		{"padding: 4px", "padding", "4px"},
		{"padding: 4px 8px", "padding", "4px 8px"},
		{"padding: 4px 8px 2px", "padding", "4px 8px 2px"},
		{"padding: 1px 2px 3px 4px", "padding", "1px 2px 3px 4px"},
		{"padding: 0", "padding", "0"},
	}
	for _, tc := range decls {
		sheet := mustParse(t, "Button { "+tc.decl+" }")
		props := sheet.Rules[0].Properties
		if len(props) != 1 {
			t.Fatalf("declaration %q produced %d properties, want 1", tc.decl, len(props))
		}
		if props[0].Name != tc.name || props[0].Value != tc.value {
			t.Errorf("declaration %q stored as %q=%q, want %q=%q", tc.decl, props[0].Name, props[0].Value, tc.name, tc.value)
		}
	}
}

func TestParseRejectsUnsupportedSyntax(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"universal", "* { color: red }", "universal"},
		{"pseudo element", "Button::before { color: red }", "pseudo-elements"},
		{"two states", "Button:hover:focus { color: red }", "one state"},
		{"unknown state", "Button:drag { color: red }", "drag"},
		{"unknown type", "Div { color: red }", "Div"},
		{"unknown property", "Button { nonsense: red }", "nonsense"},
		{"class starts with digit", ".123 { color: red }", "class name"},
		{"id lone hyphen", "#- { color: red }", "id name"},
		{"id hyphen digit", "#-2 { color: red }", "id name"},
		{"two font strings", `Button { font-family: "A" "B" }`, "single"},
		{"font string trailing ident", "Button { font-family: 'Hei' sans }", "single"},
		{"escaped font string trailing ident", `Button { font-family: 'A\'B' junk }`, "single"},
		{"unterminated escaped font string", `Button { font-family: "A\" }`, "unterminated"},
		{"margin-left-color", "Button { margin-left-color: 4px }", "unsupported property"},
		{"sibling combinator", "Button + Label { color: red }", "sibling"},
		{"general sibling combinator", "Button ~ Label { color: red }", "sibling"},
		{"unsupported media type", "@media print { Button { color: red } }", "unsupported media query"},
		{"unsupported media feature", "@media (orientation: landscape) { Button { color: red } }", "unsupported media feature"},
		{"important mid-value", "Button { color: ! red }", "unexpected"},
		{"nested at-rule", "@media (min-width: 1px) { @media (max-width: 2px) { } }", "nested"},
		{"stray bang", "Button { color: red !important extra }", "unexpected"},
		{"unsupported at-rule", "@supports (color: red) { Button { color: red } }", "@supports"},
		{"bad border style", "Button { border: 1px wavy red }", "unsupported border style"},
		{"bad color", "Button { color: banana }", "banana"},
		{"bad padding count", "Button { padding: 1px 2px 3px 4px 5px }", "padding"},
		{"empty value", "Button { color: }", "value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tc.src))
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want error containing %q", tc.src, tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}

func TestParseErrorIncludesLocationAndProperty(t *testing.T) {
	_, err := Parse(strings.NewReader("Button {\n  color: banana;\n}\n"))
	if err == nil {
		t.Fatal("expected error for invalid color")
	}
	var se *Error
	if !errors.As(err, &se) {
		t.Fatalf("error is not *Error: %T (%v)", err, err)
	}
	if se.Line != 2 || se.Column != 3 {
		t.Errorf("location = %d:%d, want 2:3", se.Line, se.Column)
	}
	if se.Property != "color" {
		t.Errorf("property = %q, want %q", se.Property, "color")
	}
	for _, part := range []string{"2:3", "color", "banana"} {
		if !strings.Contains(se.Error(), part) {
			t.Errorf("error message %q does not contain %q", se.Error(), part)
		}
	}

	withFile := se.WithFile("theme.css")
	if !strings.Contains(withFile.Error(), "theme.css:2:3") {
		t.Errorf("error with file = %q, want it to contain %q", withFile.Error(), "theme.css:2:3")
	}
	if se.File != "" {
		t.Errorf("WithFile mutated the original error: %q", se.File)
	}

	_, err = Parse(strings.NewReader("Label { color: red }\n@media screen { }\n"))
	if err == nil {
		t.Fatal("expected error for media query")
	}
	if !errors.As(err, &se) {
		t.Fatalf("error is not *Error: %T (%v)", err, err)
	}
	if se.Line != 2 || se.Column != 1 {
		t.Errorf("media query location = %d:%d, want 2:1", se.Line, se.Column)
	}

	_, err = Parse(strings.NewReader(".a {\n  font-family: \"unterminated;\n}\n"))
	if err == nil {
		t.Fatal("expected error for unterminated string")
	}
	if !errors.As(err, &se) {
		t.Fatalf("error is not *Error: %T (%v)", err, err)
	}
	if se.Property != "font-family" {
		t.Errorf("property = %q, want %q", se.Property, "font-family")
	}
	if se.Line != 2 {
		t.Errorf("line = %d, want 2", se.Line)
	}
}

func TestParseDeclarationErrorsCarryProperty(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
	}{
		{"missing colon", "Button { color red; }"},
		{"unterminated comment after name", "Button { color /* open"},
		{"unterminated value string", "Button { color: \"open }"},
	} {
		_, err := Parse(strings.NewReader(tc.src))
		if err == nil {
			t.Fatalf("%s: Parse succeeded, want error", tc.name)
		}
		var se *Error
		if !errors.As(err, &se) {
			t.Fatalf("%s: error is not *Error: %T (%v)", tc.name, err, err)
		}
		if se.Property != "color" {
			t.Errorf("%s: property = %q, want %q (error: %v)", tc.name, se.Property, "color", err)
		}
	}

	sheet := mustParse(t, "Button { color: red; }")
	got := sheet.Rules[0].Properties
	if len(got) != 1 || got[0].Name != "color" || got[0].Value != "red" {
		t.Errorf("valid declaration misparsed: %#v", got)
	}
}

func TestOpacityAcceptsCSSNumbers(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  float64
	}{
		{value: "0", want: 0},
		{value: "1", want: 1},
		{value: ".5", want: 0.5},
		{value: "+0.5", want: 0.5},
		{value: "-0", want: 0},
		{value: "1e-1", want: 0.1},
		{value: "1E-1", want: 0.1},
		{value: ".5e+0", want: 0.5},
		{value: "10e-1", want: 1},
		{value: "+1.0E+0", want: 1},
	} {
		t.Run(tc.value, func(t *testing.T) {
			sheet := mustParse(t, "Button { opacity: "+tc.value+" }")
			if got := sheet.Rules[0].Properties[0].Value; got != tc.value {
				t.Errorf("stored opacity = %q, want original %q", got, tc.value)
			}
			got, err := ParseOpacity(tc.value)
			if err != nil {
				t.Fatalf("ParseOpacity(%q): %v", tc.value, err)
			}
			if got != tc.want {
				t.Errorf("ParseOpacity(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

func TestOpacityRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"-0.01", "1.01", "2", "1e1", "NaN", "Inf", "+Inf", "-Inf", "0.5px", "solid", "1e-1x", "1e", "1e+", "++0.5", "--0.5", "0x1", "1_0", ".", "1."} {
		t.Run(value, func(t *testing.T) {
			_, err := Parse(strings.NewReader("Button { opacity: " + value + " }"))
			if err == nil {
				t.Fatalf("Parse opacity %q succeeded, want error", value)
			}
			var cssErr *Error
			if !errors.As(err, &cssErr) {
				t.Fatalf("error type = %T, want *Error: %v", err, err)
			}
			if cssErr.Property != "opacity" || !strings.Contains(err.Error(), value) {
				t.Errorf("opacity %q error = %q, want property and rejected value", value, err)
			}
			if strings.Contains(err.Error(), "unsupported property") {
				t.Errorf("opacity %q is still an unsupported property: %v", value, err)
			}
		})
	}
}

// testSelector builds a one-compound selector for the parser tests.
func testSelector(kind SelectorKind, name string, state State) Selector {
	return Selector{Compounds: []CompoundSelector{{
		Simples: []SimpleSelector{{Kind: kind, Name: name}},
		State:   state,
	}}}
}
