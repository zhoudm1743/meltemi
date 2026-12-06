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
// descendant and child selectors cannot match past a root and @media
// queries evaluate against a zero viewport. It is ResolveChainAt with an
// empty ancestry and zero viewport.
func (s *Sheet) Resolve(meta Meta, inherited Resolved) Resolved {
	return s.ResolveChainAt(nil, meta, inherited, Viewport{})
}

// ResolveChain computes the style for a component with no ancestor context
// and a zero viewport; it is ResolveChainAt with a zero viewport.
func (s *Sheet) ResolveChain(ancestors []Meta, meta Meta, inherited Resolved) Resolved {
	return s.ResolveChainAt(ancestors, meta, inherited, Viewport{})
}

// ResolveChainAt computes the style for a component described by meta with
// its ancestors ordered root first and the viewport @media queries
// evaluate against. Matching rules cascade per property in ascending
// specificity: a more specific rule overrides only the properties it
// declares, while properties it does not declare keep the value from the
// least specific matching rule that set them; rules at equal specificity
// apply in document order, later winning. Declarations marked !important
// form a second cascade pass after every normal declaration, so they
// outrank specificity. Rules whose @media conditions do not hold for the
// viewport do not participate. The shorthand declarations background,
// border, padding and margin clear the longhands they replace at the
// moment they apply, so a lower-specificity longhand does not leak through
// a higher-specificity shorthand; a higher-specificity longhand overrides
// just that component of a shorthand and leaves the rest in place.
//
// Custom properties (--name) cascade and inherit like normal declarations.
// After the cascade every var() reference in a normal declaration is
// substituted from the custom properties; an unresolvable reference
// without a fallback drops that declaration. Values no rule sets fall back
// to inherited, but only the properties in inheritedProperties (and the
// custom properties) are inherited. Opacity is deliberately excluded: the
// UI multiplies it while drawing the child subtree instead. Inherited
// entries are copied so the result never aliases the inherited map. ID and
// class selectors never match an empty name. The returned Values map is
// always non-nil.
func (s *Sheet) ResolveChainAt(ancestors []Meta, meta Meta, inherited Resolved, viewport Viewport) Resolved {
	values := make(map[string]string)
	for k, v := range inherited.Values {
		if inheritedProperties[k] || strings.HasPrefix(k, "--") {
			values[k] = v
		}
	}

	type matchedRule struct {
		specificity Specificity
		index       int
	}
	var matches []matchedRule
	for i := range s.Rules {
		if !mediaMatches(s.Rules[i].Media, viewport) {
			continue
		}
		if specificity, ok := matchRule(s.Rules[i], meta, ancestors); ok {
			matches = append(matches, matchedRule{specificity: specificity, index: i})
		}
	}
	// Stable sort keeps equal-specificity rules in document order.
	sort.SliceStable(matches, func(a, b int) bool {
		return matches[a].specificity.compare(matches[b].specificity) < 0
	})
	for _, match := range matches {
		applyDeclarations(values, s.Rules[match.index].Properties, false)
	}
	for _, match := range matches {
		applyDeclarations(values, s.Rules[match.index].Properties, true)
	}
	resolveVariables(values)
	return Resolved{Values: values}
}

// mediaMatches reports whether every @media condition holds for viewport.
// An empty condition list is unconditional.
func mediaMatches(conditions []MediaCondition, viewport Viewport) bool {
	for _, condition := range conditions {
		switch condition.Feature {
		case "min-width":
			if viewport.Width < condition.Value {
				return false
			}
		case "max-width":
			if viewport.Width > condition.Value {
				return false
			}
		case "min-height":
			if viewport.Height < condition.Value {
				return false
			}
		case "max-height":
			if viewport.Height > condition.Value {
				return false
			}
		}
	}
	return true
}

// resolveVariables substitutes var() references in every non-custom
// declaration from the custom properties in values. A reference that
// cannot be resolved and has no fallback deletes its declaration.
func resolveVariables(values map[string]string) {
	for name, value := range values {
		if strings.HasPrefix(name, "--") || !strings.Contains(value, "var(") {
			continue
		}
		expanded, ok := expandVariables(value, values, 0)
		if !ok {
			delete(values, name)
			continue
		}
		values[name] = expanded
	}
}

// expandVariables replaces every var(--name[, fallback]) reference in value
// recursively. The depth guard turns reference cycles into failures.
func expandVariables(value string, vars map[string]string, depth int) (string, bool) {
	if depth > 16 {
		return "", false
	}
	var out strings.Builder
	for {
		index := strings.Index(value, "var(")
		if index < 0 {
			out.WriteString(value)
			return out.String(), true
		}
		out.WriteString(value[:index])
		name, fallback, consumed, ok := parseVarReference(value[index+len("var("):])
		if !ok {
			return "", false
		}
		substitute, found := vars[name]
		if !found {
			if fallback == "" {
				return "", false
			}
			substitute = fallback
		}
		expanded, ok := expandVariables(substitute, vars, depth+1)
		if !ok {
			return "", false
		}
		out.WriteString(expanded)
		value = value[index+len("var(")+consumed:]
	}
}

// parseVarReference parses the body of a var() reference after "var(": a
// custom property name and an optional fallback separated by the first
// top-level comma. It returns the number of runes consumed through the
// closing parenthesis.
func parseVarReference(body string) (name, fallback string, consumed int, ok bool) {
	depth := 1
	comma := -1
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				head := body[:i]
				if comma >= 0 {
					name = strings.TrimSpace(body[:comma])
					fallback = strings.TrimSpace(body[comma+1 : i])
				} else {
					name = strings.TrimSpace(head)
				}
				if !strings.HasPrefix(name, "--") || len(name) == 2 {
					return "", "", 0, false
				}
				return name, fallback, i + 1, true
			}
		case ',':
			if depth == 1 && comma < 0 {
				comma = i
			}
		}
	}
	return "", "", 0, false
}

// applyDeclarations folds one rule's properties into values in declaration
// order, keeping only declarations whose importance matches importantOnly.
// A plain assignment overwrites the same property, while a shorthand
// additionally evicts the longhands it replaces, matching the
// shorthand-reset rule of the subset. The padding and margin shorthands
// reset their four side longhands; a surviving longhand overrides just its
// side and is read together with the shorthand by consumers.
func applyDeclarations(values map[string]string, properties []Property, importantOnly bool) {
	for _, prop := range properties {
		if prop.Important != importantOnly {
			continue
		}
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
