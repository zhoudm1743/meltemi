// Package style implements a small CSS subset used to theme Meltemi widgets.
// A sheet is a list of rules; each rule carries one or more complex
// selectors and a fixed set of declarations. Compound selectors combine a
// type, classes and an id on one element; descendant (whitespace) and child
// ('>') combinators match ancestor chains. Anything outside the subset is
// rejected with a source location.
package style

import (
	"fmt"
	"strings"
)

// SelectorKind identifies which part of a component a simple selector
// matches.
type SelectorKind uint8

const (
	TypeSelector SelectorKind = iota
	IDSelector
	ClassSelector
)

// State is the interactive state a selector targets.
type State uint8

const (
	StateNone State = iota
	StateHover
	StateFocus
	StateDisabled
	StateChecked
	StatePressed
	StateEnabled
)

// SimpleSelector is one type, class or id test inside a compound selector.
type SimpleSelector struct {
	Kind SelectorKind
	Name string
}

// CompoundSelector matches one element: an optional type, at most one id,
// any number of classes, and an optional state. An empty compound never
// matches; the parser only produces compounds with at least one part.
type CompoundSelector struct {
	Simples []SimpleSelector
	State   State
}

// Combinator joins two compounds in a complex selector.
type Combinator uint8

const (
	// Descendant matches when the right compound is anywhere below the
	// left one.
	Descendant Combinator = iota
	// Child matches when the right compound is a direct child of the left
	// one.
	Child
)

// Selector is a complex selector: compounds joined left to right, where
// Combinators[i] joins Compounds[i] and Compounds[i+1]. The rightmost
// compound is the subject the declarations apply to.
type Selector struct {
	Compounds   []CompoundSelector
	Combinators []Combinator
}

// Specificity is the CSS specificity triple: id count, class/state count,
// type count, compared lexicographically.
type Specificity [3]int

// compare returns -1, 0 or 1 ordering s before, equal to, or after other.
func (s Specificity) compare(other Specificity) int {
	for i := range s {
		switch {
		case s[i] < other[i]:
			return -1
		case s[i] > other[i]:
			return 1
		}
	}
	return 0
}

// Specificity sums the compounds of the selector the way CSS does: ids,
// classes plus pseudo-classes (states), then types.
func (sel Selector) Specificity() Specificity {
	var spec Specificity
	for _, compound := range sel.Compounds {
		if compound.State != StateNone {
			spec[1]++
		}
		for _, simple := range compound.Simples {
			switch simple.Kind {
			case IDSelector:
				spec[0]++
			case ClassSelector:
				spec[1]++
			case TypeSelector:
				spec[2]++
			}
		}
	}
	return spec
}

// Match reports whether the selector matches subject, given its ancestors
// ordered root first (the parent last).
func (sel Selector) Match(subject Meta, ancestors []Meta) bool {
	return sel.matchAt(len(sel.Compounds)-1, subject, ancestors)
}

// matchAt matches compound index against subject and, when the compound is
// not the leftmost, walks the ancestors leftward according to the
// combinator, backtracking through descendant chains.
func (sel Selector) matchAt(index int, subject Meta, ancestors []Meta) bool {
	if !matchCompound(sel.Compounds[index], subject) {
		return false
	}
	if index == 0 {
		return true
	}
	switch sel.Combinators[index-1] {
	case Child:
		if len(ancestors) == 0 {
			return false
		}
		return sel.matchAt(index-1, ancestors[len(ancestors)-1], ancestors[:len(ancestors)-1])
	default:
		for i := len(ancestors) - 1; i >= 0; i-- {
			if sel.matchAt(index-1, ancestors[i], ancestors[:i]) {
				return true
			}
		}
		return false
	}
}

// matchCompound reports whether meta satisfies every part of the compound.
func matchCompound(compound CompoundSelector, meta Meta) bool {
	if compound.State != StateNone && !stateActive(compound.State, meta) {
		return false
	}
	for _, simple := range compound.Simples {
		switch simple.Kind {
		case TypeSelector:
			if meta.Type != simple.Name {
				return false
			}
		case ClassSelector:
			if !hasClassToken(meta.Class, simple.Name) {
				return false
			}
		case IDSelector:
			if meta.ID == "" || meta.ID != simple.Name {
				return false
			}
		}
	}
	return true
}

// Property is a single declaration with its source location. Line and
// Column are 1-based and point at the property name. Important marks a
// trailing !important flag, which outranks every normal declaration
// regardless of specificity.
type Property struct {
	Name      string
	Value     string
	Important bool
	Line      int
	Column    int
}

// MediaCondition is one feature test of an @media block. All conditions of
// a rule must hold for the rule to participate in the cascade.
type MediaCondition struct {
	Feature string // "min-width", "max-width", "min-height" or "max-height"
	Value   float64
}

// Viewport is the content size @media queries evaluate against.
type Viewport struct {
	Width, Height float64
}

// Rule is one selector list block. Grouped selectors (comma separated)
// share one set of declarations; the rule matches at the highest
// specificity among its matching selectors. Media holds the enclosing
// @media conditions (nil for unconditional rules). Properties keep
// declaration order.
type Rule struct {
	Selectors  []Selector
	Properties []Property
	Media      []MediaCondition
	Line       int
}

// Sheet is a parsed style sheet. Rules keep document order so that later
// rules override earlier ones at the same specificity.
type Sheet struct {
	Rules []Rule
}

// Error describes a parse failure at a source location. Property is set
// when the failure belongs to a specific declaration.
type Error struct {
	File     string
	Line     int
	Column   int
	Property string
	Message  string
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("css: ")
	if e.File != "" {
		b.WriteString(e.File)
		b.WriteByte(':')
	}
	fmt.Fprintf(&b, "%d:%d", e.Line, e.Column)
	if e.Property != "" {
		fmt.Fprintf(&b, " (property %q)", e.Property)
	}
	b.WriteString(": ")
	b.WriteString(e.Message)
	return b.String()
}

// WithFile returns a copy of e annotated with the source file name, so
// callers that read from a named file can attach it to parse errors.
func (e *Error) WithFile(name string) *Error {
	c := *e
	c.File = name
	return &c
}
