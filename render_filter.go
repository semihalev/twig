package twig

import (
	"fmt"
	"strings"
)

// ApplyFilter applies a filter to a value
func (ctx *RenderContext) ApplyFilter(name string, value interface{}, args ...interface{}) (interface{}, error) {
	// Every filter of a chain (and of the apply tag) passes here, so the
	// sandbox is checked here, not only on the outermost filter node
	if ctx.sandboxed && ctx.env != nil && ctx.env.securityPolicy != nil && !ctx.env.securityPolicy.IsFilterAllowed(name) {
		return nil, NewFilterViolation(name)
	}

	// Twig's string filters cannot take a Closure
	if isArrowFunc(value) && arrowStringFilters[name] {
		return nil, errArrowString
	}
	// nor can format's arguments and replace's mapping values
	if name == "format" || name == "replace" {
		for _, arg := range args {
			if isArrowFunc(arg) {
				return nil, errArrowString
			}
		}
		if name == "replace" && len(args) > 0 {
			arrow := false
			eachItem(args[0], func(_, v interface{}) (bool, error) {
				arrow = isArrowFunc(v)
				return !arrow, nil
			})
			if arrow {
				return nil, errArrowString
			}
		}
	}

	// Filters see safe strings as plain strings: only the filters in
	// safeFilters make their output safe again
	_, wasSafe := value.(SafeString)
	if s, ok := value.(SafeString); ok {
		value = string(s)
	} else if name == "nl2br" || name == "spaceless" {
		// They escape their input first, in any strategy (Twig's pre_escape)
		value = htmlEscaper.Replace(ctx.ToString(value))
	}
	for i, arg := range args {
		if s, ok := arg.(SafeString); ok {
			args[i] = string(s)
		}
	}

	// Look for the filter in the environment
	if ctx.env != nil {
		if filter, ok := ctx.env.filters[name]; ok {
			result, err := filter(value, args...)
			if err != nil {
				return nil, err
			}

			// A safe string trimmed of the default characters stays safe,
			// as Twig's trim
			trimSafe := wasSafe && name == "trim" && (len(args) == 0 || args[0] == nil || args[0] == " \t\n\r\x00\x0B")
			if s, ok := result.(string); ok && (filterIsSafe(name, args, ctx.autoescape) || trimSafe) {
				return SafeString(s), nil
			}
			return result, nil
		}
	}

	// Handle built-in filters for macro compatibility
	switch name {
	case "e", "escape":
		// Optimized HTML escape using a single pass with strings.Builder
		str := ctx.ToString(value)
		if str == "" {
			return "", nil
		}

		// Preallocate with a reasonable estimate (slightly larger than original)
		// This avoids most reallocations
		var b strings.Builder
		b.Grow(len(str) + len(str)/8)

		// Single-pass iteration is much more efficient than nested Replace calls
		for _, c := range str {
			switch c {
			case '&':
				b.WriteString("&amp;")
			case '<':
				b.WriteString("&lt;")
			case '>':
				b.WriteString("&gt;")
			case '"':
				b.WriteString("&quot;")
			case '\'':
				b.WriteString("&#39;")
			default:
				b.WriteRune(c)
			}
		}

		return b.String(), nil
	}

	// A filter whose name has a * matching this one gets the parts it matches
	if ctx.env != nil {
		if dynamic, parts := matchDynamic(ctx.env.dynamicFilters, name); dynamic != "" {
			return ctx.env.filters[dynamic](value, append(parts, args...)...)
		}
	}

	return nil, fmt.Errorf("filter '%s' not found", name)
}

// arrowStringFilters are the core filters whose input Twig converts to a
// string, so an arrow function is an error there
var arrowStringFilters = map[string]bool{
	"capitalize": true, "e": true, "escape": true, "format": true, "join": true,
	"lower": true, "nl2br": true, "replace": true, "reverse": true, "spaceless": true,
	"split": true, "striptags": true, "title": true, "trim": true, "upper": true,
	"url_encode": true,
}

// FilterChainItem represents a single filter in a chain
type FilterChainItem struct {
	name string
	args []interface{}
}

// DetectFilterChain analyzes a filter node and extracts all filters in the chain
// Returns the base node and a slice of all filters to be applied
func (ctx *RenderContext) DetectFilterChain(node Node) (Node, []FilterChainItem, error) {
	// First, count the depth of the filter chain to properly allocate
	depth := 0
	currentNode := node
	for {
		filterNode, isFilter := currentNode.(*FilterNode)
		if !isFilter {
			break
		}
		depth++
		currentNode = filterNode.node
	}

	// Now that we know the depth, allocate the proper size slice
	chain := make([]FilterChainItem, depth)

	// Traverse the chain again, but this time fill the slice in reverse order
	// This avoids the O(n²) complexity of the previous implementation
	currentNode = node
	for i := depth - 1; i >= 0; i-- {
		filterNode := currentNode.(*FilterNode) // Safe because we validated in first pass

		// Evaluate filter arguments
		args, err := ctx.evaluateArgs(filterNode.args, false)
		if err != nil {
			return nil, nil, err
		}

		// Add to the chain in the correct position
		chain[i] = FilterChainItem{
			name: filterNode.filter,
			args: args,
		}

		// Continue with the next node
		currentNode = filterNode.node
	}

	// Return the base node and the chain
	return currentNode, chain, nil
}

// ApplyFilterChain applies a chain of filters to a value
func (ctx *RenderContext) ApplyFilterChain(baseValue interface{}, chain []FilterChainItem) (interface{}, error) {
	_, markup := baseValue.(SafeString)
	return ctx.applyFilterChain(baseValue, markup, chain)
}

// applyFilterChain applies chain to a value that is Twig's runtime Markup
// when markup is set (see applyMarkup)
func (ctx *RenderContext) applyFilterChain(baseValue interface{}, markup bool, chain []FilterChainItem) (interface{}, error) {
	// Start with the base value
	result := baseValue
	var err error

	// Apply each filter in the chain
	for i, filter := range chain {
		if i > 0 {
			result = preEscapeSafe(result, chain[i-1].name, chain[i-1].args)
		}
		result, markup, err = ctx.applyMarkup(filter.name, result, markup, filter.args)
		if err != nil {
			return nil, err
		}
	}

	return result, nil
}

// Override for the original FilterNode evaluation in render.go
// As Twig, raw, escape, nl2br and spaceless make a value safe only where
// it is printed: {% set x = s|raw %}{{ x }} is escaped. Their output is a
// plain string here, and a SafeString only for a print (evaluateLiteral).
func (ctx *RenderContext) evaluateFilterNode(n *FilterNode) (interface{}, error) {
	result, _, markup, err := ctx.filterNodeValue(n)
	if s, ok := result.(SafeString); ok && !markup {
		return string(s), err
	}
	return result, err
}

// applyMarkup applies a filter of a chain whose input is Twig's runtime
// Markup when markup is set, and reports whether its output is: raw passes
// its input on, as default does, and trim keeps a Markup safe, while escape, nl2br and
// spaceless are safe only at compile time, so x|raw|trim is escaped
func (ctx *RenderContext) applyMarkup(name string, value interface{}, markup bool, args []interface{}) (interface{}, bool, error) {
	if s, ok := value.(SafeString); ok && name == "trim" && !markup {
		value = string(s)
	}
	result, err := ctx.ApplyFilter(name, value, args...)
	_, safe := result.(SafeString)
	switch name {
	case "raw":
		safe = markup
	case "default":
		// A Markup that is not empty is default's own value
		if s, ok := value.(SafeString); ok && markup && result == string(s) {
			result, safe = s, true
		}
	case "escape", "e", "nl2br", "spaceless":
		safe = false
	}
	return result, safe, err
}

// filterNodeValue evaluates a filter node as Twig's nested calls: the base
// value first, then each filter's arguments, innermost filter first. It
// returns n's arguments too, which tell whether its output is safe, and
// whether the output is Twig's runtime Markup (see applyMarkup).
func (ctx *RenderContext) filterNodeValue(n *FilterNode) (interface{}, []interface{}, bool, error) {
	var value interface{}
	var markup bool
	var err error
	if inner, ok := n.node.(*FilterNode); ok {
		var innerArgs []interface{}
		if value, innerArgs, markup, err = ctx.filterNodeValue(inner); err != nil {
			return nil, nil, false, err
		}
		value = preEscapeSafe(value, inner.filter, innerArgs)
	} else {
		// The value of default may be undefined, even with strict variables
		lenient := n.filter == "default" && isVariableChain(n.node)
		if lenient {
			ctx.lenient++
		}
		value, err = ctx.EvaluateExpression(n.node)
		if lenient {
			ctx.lenient--
		}
		if err != nil {
			return nil, nil, false, err
		}
		_, markup = value.(SafeString)
		// Pre-escape skips a string literal (Twig's constant); only there,
		// as it is no safe string: '<a>'|trim is escaped
		if s, ok := value.(string); ok && (n.filter == "nl2br" || n.filter == "spaceless") {
			if _, ok := n.node.(*LiteralNode); ok {
				value = SafeString(s)
			}
		}
	}

	args, err := ctx.evaluateArgs(n.args, false)
	if err != nil {
		return nil, nil, false, err
	}
	if value, markup, err = ctx.applyMarkup(n.filter, value, markup, args); err != nil {
		return nil, nil, false, err
	}
	return value, args, markup, nil
}
