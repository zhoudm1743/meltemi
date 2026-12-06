package style

import (
	"fmt"
	"io"
	"strings"
)

var componentTypes = map[string]bool{
	"Main":        true,
	"Column":      true,
	"Row":         true,
	"Stack":       true,
	"Scroll":      true,
	"Spacer":      true,
	"Label":       true,
	"Button":      true,
	"Input":       true,
	"Password":    true,
	"TextArea":    true,
	"Checkbox":    true,
	"RadioGroup":  true,
	"Select":      true,
	"Slider":      true,
	"ProgressBar": true,
	"List":        true,
	"Table":       true,
	"Tree":        true,
	"Message":     true,
	"Tabs":        true,
	"Modal":       true,
	"Tooltip":     true,
	"Image":       true,
	"MenuBar":     true,
	"MenuItem":    true,
}

// supportedComponentTypes lists the selectable component type names in
// declaration order for parser error messages.
const supportedComponentTypes = "Main, Column, Row, Stack, Scroll, Spacer, Label, Button, Input, Password, TextArea, Checkbox, RadioGroup, Select, Slider, ProgressBar, List, Table, Tree, Message, Tabs, Modal, Tooltip, Image, MenuBar, MenuItem"

var statesByName = map[string]State{
	"hover":    StateHover,
	"focus":    StateFocus,
	"disabled": StateDisabled,
	"checked":  StateChecked,
	"pressed":  StatePressed,
	"active":   StatePressed, // CSS :active means the component is being pressed
	"enabled":  StateEnabled,
}

// Parse reads the supported CSS subset from r and returns the parsed
// sheet. Rules and declarations keep their source order. The first
// syntax or value error aborts the parse and is reported with its 1-based
// line and column, plus the property name when one was being read.
func Parse(r io.Reader) (*Sheet, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	p := &parser{src: []rune(string(data)), line: 1, col: 1}
	sheet := &Sheet{}
	for {
		if err := p.skipSpaceComments(); err != nil {
			return nil, err
		}
		runeAt, ok := p.peek()
		if !ok {
			return sheet, nil
		}
		if runeAt == '@' {
			rules, err := p.parseMediaBlock()
			if err != nil {
				return nil, err
			}
			sheet.Rules = append(sheet.Rules, rules...)
			continue
		}
		rule, err := p.parseRule()
		if err != nil {
			return nil, err
		}
		sheet.Rules = append(sheet.Rules, rule)
	}
}

// parseMediaBlock parses one "@media <conditions> { rules }" block and
// returns its rules tagged with the conditions.
func (p *parser) parseMediaBlock() ([]Rule, error) {
	startLine, startCol := p.line, p.col
	p.advance() // '@'
	keyword, _ := p.readIdent()
	if !strings.EqualFold(keyword, "media") {
		return nil, p.errorf(startLine, startCol, "only @media at-rules are supported (found \"@%s\")", keyword)
	}
	conditions, err := p.parseMediaConditions(startLine, startCol)
	if err != nil {
		return nil, err
	}
	if err := p.skipSpaceComments(); err != nil {
		return nil, err
	}
	if r, ok := p.peek(); !ok || r != '{' {
		return nil, p.errorf(p.line, p.col, "expected '{' after @media conditions")
	}
	p.advance()
	var rules []Rule
	for {
		if err := p.skipSpaceComments(); err != nil {
			return nil, err
		}
		r, ok := p.peek()
		if !ok {
			return nil, p.errorf(p.line, p.col, "unexpected end of input inside @media, expected '}'")
		}
		if r == '}' {
			p.advance()
			return rules, nil
		}
		if r == '@' {
			return nil, p.errorf(p.line, p.col, "nested at-rules are not supported")
		}
		rule, err := p.parseRule()
		if err != nil {
			return nil, err
		}
		rule.Media = conditions
		rules = append(rules, rule)
	}
}

// parseMediaConditions parses the feature list of an @media rule: an
// optional "screen"/"all" media type, then one or more "(feature: value)"
// tests joined by "and". Only min/max width and height are supported.
func (p *parser) parseMediaConditions(startLine, startCol int) ([]MediaCondition, error) {
	const (
		mediaStart = iota
		mediaAfterType
		mediaAfterCondition
		mediaExpectCondition
	)
	var conditions []MediaCondition
	state := mediaStart
	for {
		if err := p.skipSpaceComments(); err != nil {
			return nil, err
		}
		r, ok := p.peek()
		if !ok {
			return nil, p.errorf(startLine, startCol, "unterminated @media condition")
		}
		if r == '{' {
			if len(conditions) == 0 {
				return nil, p.errorf(startLine, startCol, "@media requires at least one (feature: value) condition")
			}
			return conditions, nil
		}
		if r == '(' {
			if state == mediaAfterCondition {
				return nil, p.errorf(p.line, p.col, "expected 'and' between media conditions")
			}
			condition, err := p.parseMediaCondition()
			if err != nil {
				return nil, err
			}
			conditions = append(conditions, condition)
			state = mediaAfterCondition
			continue
		}
		if !isIdentStart(r) {
			return nil, p.errorf(p.line, p.col, "expected a media condition or '{'")
		}
		word, _ := p.readIdent()
		switch strings.ToLower(word) {
		case "and":
			if state != mediaAfterCondition && state != mediaAfterType {
				return nil, p.errorf(p.line, p.col, "unexpected 'and' before any condition")
			}
			state = mediaExpectCondition
		case "screen", "all":
			if state != mediaStart {
				return nil, p.errorf(p.line, p.col, "the media type must come first")
			}
			state = mediaAfterType
		default:
			return nil, p.errorf(p.line, p.col, "unsupported media query %q: use screen/all with min/max-width/height conditions", word)
		}
	}
}

// parseMediaCondition parses one "(feature: value)" test.
func (p *parser) parseMediaCondition() (MediaCondition, error) {
	startLine, startCol := p.line, p.col
	p.advance() // '('
	if err := p.skipSpaceComments(); err != nil {
		return MediaCondition{}, err
	}
	feature, ok := p.readIdent()
	if !ok {
		return MediaCondition{}, p.errorf(startLine, startCol, "expected a media feature")
	}
	feature = strings.ToLower(feature)
	switch feature {
	case "min-width", "max-width", "min-height", "max-height":
	default:
		return MediaCondition{}, p.errorf(startLine, startCol, "unsupported media feature %q: use min-width, max-width, min-height or max-height", feature)
	}
	if err := p.skipSpaceComments(); err != nil {
		return MediaCondition{}, err
	}
	if r, ok := p.peek(); !ok || r != ':' {
		return MediaCondition{}, p.errorf(startLine, startCol, "expected ':' after media feature %q", feature)
	}
	p.advance()
	valueStartLine, valueStartCol := p.line, p.col
	var raw strings.Builder
	for {
		r, ok := p.peek()
		if !ok {
			return MediaCondition{}, p.errorf(startLine, startCol, "unterminated media condition")
		}
		if r == ')' {
			p.advance()
			break
		}
		raw.WriteRune(r)
		p.advance()
	}
	dimension, err := ParseDimension(strings.TrimSpace(raw.String()))
	if err != nil {
		return MediaCondition{}, p.errorf(valueStartLine, valueStartCol, "invalid media value: %v", err)
	}
	return MediaCondition{Feature: feature, Value: dimension.Value}, nil
}

type parser struct {
	src  []rune
	pos  int
	line int
	col  int
}

func (p *parser) errorf(line, col int, format string, args ...any) *Error {
	return &Error{Line: line, Column: col, Message: fmt.Sprintf(format, args...)}
}

func (p *parser) peek() (rune, bool) {
	if p.pos >= len(p.src) {
		return 0, false
	}
	return p.src[p.pos], true
}

func (p *parser) peekAt(off int) (rune, bool) {
	if p.pos+off >= len(p.src) {
		return 0, false
	}
	return p.src[p.pos+off], true
}

func (p *parser) advance() (rune, bool) {
	r, ok := p.peek()
	if !ok {
		return 0, false
	}
	p.pos++
	if r == '\n' {
		p.line++
		p.col = 1
	} else {
		p.col++
	}
	return r, true
}

// skipSpaceComments consumes whitespace and /* */ comments, which act as
// whitespace everywhere in the subset.
func (p *parser) skipSpaceComments() error {
	for {
		r, ok := p.peek()
		if !ok {
			return nil
		}
		if isSpace(r) {
			p.advance()
			continue
		}
		if r == '/' {
			if n, ok := p.peekAt(1); ok && n == '*' {
				if err := p.skipComment(); err != nil {
					return err
				}
				continue
			}
		}
		return nil
	}
}

// skipComment consumes a comment after the opening "/*" has been seen.
// The caller must have verified the opening delimiter.
func (p *parser) skipComment() error {
	startLine, startCol := p.line, p.col
	p.advance()
	p.advance()
	for {
		r, ok := p.peek()
		if !ok {
			return p.errorf(startLine, startCol, "unterminated comment")
		}
		if r == '*' {
			if n, ok := p.peekAt(1); ok && n == '/' {
				p.advance()
				p.advance()
				return nil
			}
		}
		p.advance()
	}
}

func (p *parser) parseRule() (Rule, error) {
	startLine := p.line
	rule := Rule{Line: startLine}
	for {
		sel, err := p.parseSelector()
		if err != nil {
			return Rule{}, err
		}
		rule.Selectors = append(rule.Selectors, sel)
		if err := p.skipSpaceComments(); err != nil {
			return Rule{}, err
		}
		r, ok := p.peek()
		if ok && r == ',' {
			p.advance()
			if err := p.skipSpaceComments(); err != nil {
				return Rule{}, err
			}
			continue
		}
		if !ok || r != '{' {
			return Rule{}, p.errorf(p.line, p.col, "expected '{' after selector")
		}
		break
	}
	p.advance()
	for {
		if err := p.skipSpaceComments(); err != nil {
			return Rule{}, err
		}
		r, ok := p.peek()
		if !ok {
			return Rule{}, p.errorf(p.line, p.col, "unexpected end of input inside rule, expected '}'")
		}
		if r == '}' {
			p.advance()
			return rule, nil
		}
		if r == ';' {
			p.advance()
			continue
		}
		prop, err := p.parseDeclaration()
		if err != nil {
			return Rule{}, err
		}
		rule.Properties = append(rule.Properties, prop)
	}
}

// parseSelector parses one complex selector: compounds joined by
// descendant (whitespace) or child ('>') combinators. It stops at '{' or
// ',' which the caller consumes.
func (p *parser) parseSelector() (Selector, error) {
	first, err := p.parseCompound()
	if err != nil {
		return Selector{}, err
	}
	sel := Selector{Compounds: []CompoundSelector{first}}
	for {
		spaced, err := p.skipSpaces()
		if err != nil {
			return Selector{}, err
		}
		r, ok := p.peek()
		if !ok || r == '{' || r == ',' {
			return sel, nil
		}
		var combinator Combinator
		switch {
		case r == '>':
			p.advance()
			if err := p.skipSpaceComments(); err != nil {
				return Selector{}, err
			}
			combinator = Child
		case r == '+' || r == '~':
			return Selector{}, p.errorf(p.line, p.col, "sibling combinators (+ and ~) are not supported")
		case spaced:
			combinator = Descendant
		default:
			return Selector{}, p.errorf(p.line, p.col, "unexpected %q after selector", string(r))
		}
		next, err := p.parseCompound()
		if err != nil {
			return Selector{}, err
		}
		sel.Compounds = append(sel.Compounds, next)
		sel.Combinators = append(sel.Combinators, combinator)
	}
}

// parseCompound parses one compound selector: an optional type, then any
// number of '#id', '.class' and ':state' parts. At most one type and one
// id are allowed; a state may appear once.
func (p *parser) parseCompound() (CompoundSelector, error) {
	startLine, startCol := p.line, p.col
	r, ok := p.peek()
	if !ok {
		return CompoundSelector{}, p.errorf(startLine, startCol, "expected selector")
	}
	var compound CompoundSelector
	switch {
	case r == '@':
		p.advance()
		name, _ := p.readIdent()
		return CompoundSelector{}, p.errorf(startLine, startCol, "at-rules are not supported (found \"@%s\")", name)
	case r == '*':
		return CompoundSelector{}, p.errorf(startLine, startCol, "the universal selector '*' is not supported")
	case isIdentStart(r):
		name, _ := p.readIdent()
		if !componentTypes[name] {
			return CompoundSelector{}, p.errorf(startLine, startCol, "unknown component type %q (supported: %s)", name, supportedComponentTypes)
		}
		compound.Simples = append(compound.Simples, SimpleSelector{Kind: TypeSelector, Name: name})
	}
	hasID := false
	for {
		r, ok := p.peek()
		if !ok {
			break
		}
		switch r {
		case '.':
			partLine, partCol := p.line, p.col
			p.advance()
			name, ok := p.readName()
			if !ok {
				return CompoundSelector{}, p.errorf(partLine, partCol, "expected class name after '.'")
			}
			compound.Simples = append(compound.Simples, SimpleSelector{Kind: ClassSelector, Name: name})
		case '#':
			partLine, partCol := p.line, p.col
			if hasID {
				return CompoundSelector{}, p.errorf(partLine, partCol, "a compound selector may contain only one id")
			}
			p.advance()
			name, ok := p.readName()
			if !ok {
				return CompoundSelector{}, p.errorf(partLine, partCol, "expected id name after '#'")
			}
			compound.Simples = append(compound.Simples, SimpleSelector{Kind: IDSelector, Name: name})
			hasID = true
		case ':':
			stateLine, stateCol := p.line, p.col
			p.advance()
			if n, ok := p.peek(); ok && n == ':' {
				return CompoundSelector{}, p.errorf(stateLine, stateCol, "pseudo-elements are not supported")
			}
			if compound.State != StateNone {
				return CompoundSelector{}, p.errorf(stateLine, stateCol, "only one state may be specified")
			}
			name, ok := p.readIdent()
			if !ok {
				return CompoundSelector{}, p.errorf(stateLine, stateCol, "expected state name after ':'")
			}
			state, ok := statesByName[strings.ToLower(name)]
			if !ok {
				return CompoundSelector{}, p.errorf(stateLine, stateCol, "unknown state %q (supported: hover, focus, disabled, checked, pressed, active, enabled)", name)
			}
			compound.State = state
		default:
			if len(compound.Simples) == 0 && compound.State == StateNone {
				return CompoundSelector{}, p.errorf(startLine, startCol, "expected a type, class, id or state selector")
			}
			return compound, nil
		}
	}
	if len(compound.Simples) == 0 && compound.State == StateNone {
		return CompoundSelector{}, p.errorf(startLine, startCol, "expected a type, class, id or state selector")
	}
	return compound, nil
}

// skipSpaces consumes whitespace and comments and reports whether anything
// was consumed; the count decides a descendant combinator. The caller must
// distinguish a real space from nothing before '{' or ','.
func (p *parser) skipSpaces() (bool, error) {
	consumed := false
	for {
		r, ok := p.peek()
		if !ok {
			return consumed, nil
		}
		if isSpace(r) {
			consumed = true
			p.advance()
			continue
		}
		if r == '/' {
			if n, ok := p.peekAt(1); ok && n == '*' {
				consumed = true
				if err := p.skipComment(); err != nil {
					return consumed, err
				}
				continue
			}
		}
		return consumed, nil
	}
}

func (p *parser) parseDeclaration() (Property, error) {
	nameLine, nameCol := p.line, p.col
	if r, ok := p.peek(); ok && r == '@' {
		p.advance()
		name, _ := p.readIdent()
		return Property{}, p.errorf(nameLine, nameCol, "at-rules are not supported (found \"@%s\")", name)
	}
	name, ok := p.readIdent()
	if !ok {
		return Property{}, p.errorf(nameLine, nameCol, "expected property name")
	}
	// From here on every failure belongs to this declaration, so attach
	// the property name to each error.
	propErr := func(line, col int, format string, args ...any) *Error {
		e := p.errorf(line, col, format, args...)
		e.Property = name
		return e
	}
	if err := p.skipSpaceComments(); err != nil {
		return Property{}, attachProperty(err, name)
	}
	if r, ok := p.peek(); !ok || r != ':' {
		return Property{}, propErr(nameLine, nameCol, "expected ':' after property name %q", name)
	}
	p.advance()

	value, err := p.readValue()
	if err != nil {
		return Property{}, attachProperty(err, name)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return Property{}, propErr(nameLine, nameCol, "missing value")
	}
	value, important, err := extractImportant(value)
	if err != nil {
		return Property{}, propErr(nameLine, nameCol, "%s", err.Error())
	}
	if strings.HasPrefix(name, "--") {
		// Custom properties take any value; a var() reference inside them
		// resolves when the property is substituted.
		return Property{Name: name, Value: value, Important: important, Line: nameLine, Column: nameCol}, nil
	}
	// Values containing var() references cannot be validated before
	// substitution; an unresolvable reference drops the declaration at
	// resolve time, matching CSS invalid-at-computed-value-time behavior.
	if !strings.Contains(value, "var(") {
		value, err = validateValue(name, value)
		if err != nil {
			return Property{}, propErr(nameLine, nameCol, "%s", err.Error())
		}
	}
	return Property{Name: name, Value: value, Important: important, Line: nameLine, Column: nameCol}, nil
}

// extractImportant strips a trailing !important flag and reports it. The
// flag may be separated by whitespace ("! important") and is
// case-insensitive; any other '!' outside a quoted string is rejected.
func extractImportant(value string) (string, bool, error) {
	rs := []rune(strings.TrimSpace(value))
	suffix := []rune("important")
	if len(rs) >= len(suffix) && strings.EqualFold(string(rs[len(rs)-len(suffix):]), "important") {
		end := len(rs) - len(suffix)
		for end > 0 && (rs[end-1] == ' ' || rs[end-1] == '\t') {
			end--
		}
		if end > 0 && rs[end-1] == '!' {
			cleaned := strings.TrimSpace(string(rs[:end-1]))
			if cleaned == "" {
				return "", false, fmt.Errorf("!important needs a value before it")
			}
			if hasBangOutsideQuotes(cleaned) {
				return "", false, fmt.Errorf("!important must be the final declaration flag")
			}
			return cleaned, true, nil
		}
	}
	trimmed := string(rs)
	if hasBangOutsideQuotes(trimmed) {
		return "", false, fmt.Errorf("unexpected '!': only a trailing !important flag is supported")
	}
	return trimmed, false, nil
}

// attachProperty adds a property name to a parse error that does not
// carry one yet, so declaration errors always name their property.
func attachProperty(err error, name string) error {
	if e, ok := err.(*Error); ok && e.Property == "" {
		e.Property = name
	}
	return err
}

// hasBangOutsideQuotes reports whether value contains '!' outside string
// literals. Inside a quoted font-family name any '!' is legal, including
// escaped quotes and escaped backslashes, which never change the quote
// state; a real bang only counts when it appears outside quotes.
func hasBangOutsideQuotes(value string) bool {
	rs := []rune(value)
	var quote rune
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if quote != 0 {
			if r == '\\' && i+1 < len(rs) {
				i++ // skip the escaped rune entirely
				continue
			}
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == '!' {
			return true
		}
	}
	return false
}

// readValue consumes a declaration value up to (but not including) the
// next ';' or '}' outside quotes. Comments are replaced by a space. The
// value is kept as raw source: quotes stay and escape backslashes stay, so
// downstream scans can tell an escaped quote from a real closing quote;
// validateValue later resolves escapes for font-family. The error location
// is the start of the value.
func (p *parser) readValue() (string, error) {
	startLine, startCol := p.line, p.col
	var b strings.Builder
	var quote rune
	for {
		r, ok := p.peek()
		if !ok {
			if quote != 0 {
				return "", p.errorf(startLine, startCol, "unterminated string literal")
			}
			return b.String(), nil
		}
		if quote != 0 {
			switch {
			case r == '\\':
				// Keep the escape verbatim ("\_" stays two runes) so
				// downstream scans can tell an escaped quote from a real
				// closing quote; either way the quote state must not
				// change here.
				b.WriteRune(r)
				p.advance()
				if n, ok := p.peek(); ok {
					b.WriteRune(n)
					p.advance()
				}
			case r == quote:
				quote = 0
				b.WriteRune(r)
				p.advance()
			default:
				b.WriteRune(r)
				p.advance()
			}
			continue
		}
		switch {
		case r == ';' || r == '}':
			return b.String(), nil
		case r == '\'' || r == '"':
			quote = r
			b.WriteRune(r)
			p.advance()
		case r == '/':
			if n, ok := p.peekAt(1); ok && n == '*' {
				if err := p.skipComment(); err != nil {
					return "", err
				}
				b.WriteByte(' ')
			} else {
				b.WriteRune(r)
				p.advance()
			}
		default:
			b.WriteRune(r)
			p.advance()
		}
	}
}

func (p *parser) readIdent() (string, bool) {
	var b strings.Builder
	for {
		r, ok := p.peek()
		if !ok || !isIdentChar(r) {
			break
		}
		b.WriteRune(r)
		p.advance()
	}
	return b.String(), b.Len() > 0
}

// readName reads a class or id name. The first rune must be a letter, '_'
// or '-'; a leading '-' must be followed by another name character, never
// a digit or the end. Later runes may also be digits. This keeps '.123'
// and '#-' out while allowing '-lead' and 'primary-2'.
func (p *parser) readName() (string, bool) {
	r, ok := p.peek()
	if !ok {
		return "", false
	}
	var b strings.Builder
	switch {
	case isIdentStart(r):
		b.WriteRune(r)
		p.advance()
	case r == '-':
		n, ok := p.peekAt(1)
		if !ok || !isIdentStart(n) && n != '-' {
			return "", false
		}
		b.WriteRune(r)
		p.advance()
	default:
		return "", false
	}
	for {
		r, ok := p.peek()
		if !ok || !isIdentChar(r) {
			break
		}
		b.WriteRune(r)
		p.advance()
	}
	return b.String(), true
}

// validateValue checks a declaration value against the property's value
// grammar. The property name itself is validated here as well. It returns
// the value to store, which differs from the raw text only for
// font-family, where quotes are removed and escapes resolved.
func validateValue(name, value string) (string, error) {
	switch name {
	case "color", "background", "background-color", "border-color", "header-background", "header-color":
		// background: none means no background fill, mapped to the fully
		// transparent color so downstream consumers stay uniform.
		if strings.EqualFold(strings.TrimSpace(value), "none") && name == "background" {
			return "transparent", nil
		}
		_, err := ParseColor(value)
		return value, err
	case "font-size", "border-width", "border-radius", "width", "height", "gap",
		"min-width", "min-height", "max-width", "max-height":
		_, err := ParseDimension(value)
		return value, err
	case "line-height":
		if strings.EqualFold(strings.TrimSpace(value), "normal") {
			return "normal", nil
		}
		if _, err := ParseDimension(value); err == nil {
			return value, nil
		}
		// A unitless number is a multiple of the component's font size.
		if multiplier, ok := parseNumber(strings.TrimSpace(value)); ok && multiplier > 0 {
			return value, nil
		}
		return "", fmt.Errorf("invalid line-height %q: use px, a positive number, or normal", value)
	case "text-align":
		_, err := ParseTextAlignment(value)
		return value, err
	case "text-decoration":
		_, err := ParseTextDecoration(value)
		return value, err
	case "font-weight":
		_, err := ParseFontWeight(value)
		return value, err
	case "font-style":
		_, err := ParseFontStyle(value)
		return value, err
	case "opacity":
		_, err := ParseOpacity(value)
		return value, err
	case "padding":
		_, err := ParsePadding(value)
		return value, err
	case "padding-top", "padding-right", "padding-bottom", "padding-left":
		_, err := ParseDimension(value)
		return value, err
	case "margin":
		_, err := ParseMargin(value)
		return value, err
	case "margin-top", "margin-right", "margin-bottom", "margin-left":
		_, err := ParseMarginWidth(value)
		return value, err
	case "align-items", "align-self":
		_, err := ParseCrossAlignment(value)
		return value, err
	case "justify-content":
		_, err := ParseJustifyContent(value)
		return value, err
	case "border":
		_, err := ParseBorder(value)
		return value, err
	case "border-style":
		_, err := ParseBorderStyle(value)
		return value, err
	case "caret-color":
		if strings.EqualFold(strings.TrimSpace(value), "auto") {
			return "auto", nil
		}
		_, err := ParseColor(value)
		return value, err
	case "cursor":
		_, err := ParseCursor(value)
		return value, err
	case "font-family":
		return validateFontFamily(value)
	default:
		return "", fmt.Errorf("unsupported property %q", name)
	}
}

// validateFontFamily accepts a single unquoted identifier or a single
// quoted string in single or double quotes. Font lists are not supported.
// The value is raw source, so escapes are honoured while scanning: only an
// unescaped quote closes the string, and the closing quote must be the
// last rune of the value (anything after it is rejected). On success it
// returns the family name with quotes removed and escapes resolved, which
// is the name a font registry should see.
// validateFontFamily accepts one or more comma-separated families: a
// browser-style fallback list. Each entry is a single unquoted identifier
// or a single quoted string; on load the list resolves to the first
// registered family. Quotes are removed, escapes resolved, and the
// normalized names joined with ", ".
func validateFontFamily(value string) (string, error) {
	parts := splitFontList(value)
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		name, err := validateFontFamilyEntry(strings.TrimSpace(part))
		if err != nil {
			return "", err
		}
		names = append(names, name)
	}
	return strings.Join(names, ", "), nil
}

// splitFontList splits a font-family value on commas outside quoted
// strings; escapes inside quotes pass through to the entry validator.
func splitFontList(value string) []string {
	var parts []string
	var current strings.Builder
	var quote rune
	rs := []rune(value)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if quote != 0 {
			current.WriteRune(r)
			if r == '\\' && i+1 < len(rs) {
				i++
				current.WriteRune(rs[i])
				continue
			}
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
			current.WriteRune(r)
		case ',':
			parts = append(parts, current.String())
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}
	return append(parts, current.String())
}

// validateFontFamilyEntry validates one list entry: a single unquoted
// identifier or a single quoted string. The value is raw source, so escapes
// are honoured while scanning; on success it returns the family name with
// quotes removed and escapes resolved.
func validateFontFamilyEntry(value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("empty font-family")
	}
	rs := []rune(value)
	first := rs[0]
	if first == '\'' || first == '"' {
		var name []rune
		for i := 1; i < len(rs); i++ {
			r := rs[i]
			if r == '\\' && i+1 < len(rs) {
				name = append(name, rs[i+1])
				i++
				continue
			}
			if r == first {
				if i != len(rs)-1 {
					return "", fmt.Errorf("font-family %q must be a single quoted string or identifier", value)
				}
				if len(name) == 0 {
					return "", fmt.Errorf("empty font-family name")
				}
				return string(name), nil
			}
			name = append(name, r)
		}
		return "", fmt.Errorf("unterminated font-family string %q", value)
	}
	if !isIdentStart(first) {
		return "", fmt.Errorf("invalid font-family %q: use an identifier or a quoted string", value)
	}
	for _, r := range rs[1:] {
		if !isIdentChar(r) {
			return "", fmt.Errorf("font-family %q must be a single quoted string or identifier", value)
		}
	}
	return value, nil
}

func isSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\f', '\v':
		return true
	}
	return false
}

func isIdentStart(r rune) bool {
	return r == '_' || isLetter(r)
}

func isIdentChar(r rune) bool {
	return r == '_' || r == '-' || isLetter(r) || r >= '0' && r <= '9'
}

func isLetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f
}
