package style

import (
	"sort"
	"strings"
)

// Meta describes the identity and interactive state of a component so a
// sheet can be resolved against it. Type is the component type name
// (Column, Label, ...), ID is the optional id name and Class is a
// whitespace-separated list of class names. The state flags report which
// interactive states are currently active.
type Meta struct {
	Type, ID, Class                          string
	Hover, Focus, Disabled, Checked, Pressed bool
}

// Resolved is the outcome of resolving a sheet for one component: the
// winning value of every property that applies to it.
type Resolved struct {
	Values map[string]string
}

// inheritedProperties lists the only properties a child picks up from its
// parent's resolved style. Everything else (background, border, padding,
// ...) is per-component and never inherited. text-align, line-height and
// the font properties join color because they describe how text flows
// inside a subtree rather than the box chrome of one component.
var inheritedProperties = map[string]bool{
	"font-family": true,
	"font-size":   true,
	"font-weight": true,
	"font-style":  true,
	"color":       true,
	"text-align":  true,
	"line-height": true,
	"cursor":      true,
	"caret-color": true,
}

// Resolve computes the style for a component with no ancestor context:
// descendant and child selectors cannot match past a root. It is
// ResolveChain with an empty ancestry.
func (s *Sheet) Resolve(meta Meta, inherited Resolved) Resolved {
	return s.ResolveChain(nil, meta, inherited)
}

// ResolveChain computes the style for a component described by meta with
// its ancestors ordered root first. Matching rules cascade per property in
// ascending specificity: a more specific rule overrides only the properties
// it declares, while properties it does not declare keep the value from the
// least specific matching rule that set them; rules at equal specificity
// apply in document order, later winning. The shorthand declarations
// background, border, padding and margin clear the longhands they replace
// at the moment they apply, so a lower-specificity longhand does not leak
// through a higher-specificity shorthand; a higher-specificity longhand
// overrides just that component of a shorthand and leaves the rest in
// place. Values for properties no rule sets fall back to inherited, but
// only the properties in inheritedProperties are inherited. Opacity is
// deliberately excluded: the UI multiplies it while drawing the child
// subtree instead. Inherited entries are copied so the result never
// aliases the inherited map. ID and class selectors never match an empty
// name. The returned Values map is always non-nil.
func (s *Sheet) ResolveChain(ancestors []Meta, meta Meta, inherited Resolved) Resolved {
	values := make(map[string]string)
	for k, v := range inherited.Values {
		if inheritedProperties[k] {
			values[k] = v
		}
	}

	type matchedRule struct {
		specificity Specificity
		index       int
	}
	var matches []matchedRule
	for i := range s.Rules {
		if specificity, ok := matchRule(s.Rules[i], meta, ancestors); ok {
			matches = append(matches, matchedRule{specificity: specificity, index: i})
		}
	}
	// Stable sort keeps equal-specificity rules in document order.
	sort.SliceStable(matches, func(a, b int) bool {
		return matches[a].specificity.compare(matches[b].specificity) < 0
	})
	for _, match := range matches {
		applyDeclarations(values, s.Rules[match.index].Properties)
	}
	return Resolved{Values: values}
}

// applyDeclarations folds one rule's properties into values in declaration
// order: a plain assignment overwrites the same property, while a shorthand
// additionally evicts the longhands it replaces, matching the
// shorthand-reset rule of the subset. The padding and margin shorthands
// reset their four side longhands; a surviving longhand overrides just its
// side and is read together with the shorthand by consumers.
func applyDeclarations(values map[string]string, properties []Property) {
	for _, prop := range properties {
		switch prop.Name {
		case "background":
			delete(values, "background-color")
		case "border":
			delete(values, "border-color")
			delete(values, "border-width")
			delete(values, "border-style")
		case "padding":
			delete(values, "padding-top")
			delete(values, "padding-right")
			delete(values, "padding-bottom")
			delete(values, "padding-left")
		case "margin":
			delete(values, "margin-top")
			delete(values, "margin-right")
			delete(values, "margin-bottom")
			delete(values, "margin-left")
		}
		values[prop.Name] = prop.Value
	}
}

// matchRule reports whether any selector of the rule matches meta with the
// given ancestry, and the highest specificity among the matching selectors.
func matchRule(rule Rule, meta Meta, ancestors []Meta) (Specificity, bool) {
	var best Specificity
	matched := false
	for _, sel := range rule.Selectors {
		if !sel.Match(meta, ancestors) {
			continue
		}
		specificity := sel.Specificity()
		if !matched || specificity.compare(best) > 0 {
			best = specificity
		}
		matched = true
	}
	return best, matched
}

// hasClassToken reports whether the whitespace-separated class list
// contains name. An empty list never matches, mirroring the old empty
// single-class rule.
func hasClassToken(classList, name string) bool {
	for _, token := range strings.Fields(classList) {
		if token == name {
			return true
		}
	}
	return false
}

// stateActive reports whether the state a selector targets is active in
// meta.
func stateActive(state State, meta Meta) bool {
	switch state {
	case StateHover:
		return meta.Hover
	case StateFocus:
		return meta.Focus
	case StateDisabled:
		return meta.Disabled
	case StateChecked:
		return meta.Checked
	case StatePressed:
		return meta.Pressed
	case StateEnabled:
		return !meta.Disabled
	}
	return false
}
