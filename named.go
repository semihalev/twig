package twig

import (
	"fmt"
	"io"
	"strings"
)

// NamedArgNode is a named argument of a call, name=value or name: value.
// The parser puts the named arguments of a core filter or function in their
// positions; those of other calls, which may be macros, evaluate to a
// namedArg that the macro binds by name.
type NamedArgNode struct {
	ExpressionNode
	name  string
	value Node
}

// Render reports an error: a named argument cannot be printed
func (n *NamedArgNode) Render(w io.Writer, ctx *RenderContext) error {
	return fmt.Errorf("a named argument cannot be printed at line %d", n.line)
}

// SpreadArgNode is a spread argument of a call, ...value: the items of a
// sequence are positional arguments, those of a hash named arguments
type SpreadArgNode struct {
	ExpressionNode
	value Node
}

// Render reports an error: a spread argument cannot be printed
func (n *SpreadArgNode) Render(w io.Writer, ctx *RenderContext) error {
	return fmt.Errorf("a spread argument cannot be printed at line %d", n.line)
}

// evaluateArgs evaluates the arguments of a call, expanding its spread
// arguments. A hash spreads named arguments, which only a function or a
// macro call (named) takes.
func (ctx *RenderContext) evaluateArgs(nodes []Node, named bool) ([]interface{}, error) {
	args := make([]interface{}, len(nodes))
	for i, node := range nodes {
		if _, ok := node.(*SpreadArgNode); ok {
			return ctx.spreadArgs(args[:i], nodes[i:], named)
		}
		val, err := ctx.EvaluateExpression(node)
		if err != nil {
			return nil, err
		}
		args[i] = val
	}
	return args, nil
}

// spreadArgs appends the arguments nodes, from the first spread one on, to
// args
func (ctx *RenderContext) spreadArgs(args []interface{}, nodes []Node, named bool) ([]interface{}, error) {
	add := func(val interface{}, line int) error {
		_, isNamed := val.(namedArg)
		if !isNamed && len(args) > 0 {
			if _, ok := args[len(args)-1].(namedArg); ok {
				return fmt.Errorf("a positional argument follows a named one at line %d", line)
			}
		}
		args = append(args, val)
		return nil
	}

	for _, node := range nodes {
		spread, ok := node.(*SpreadArgNode)
		if !ok {
			val, err := ctx.EvaluateExpression(node)
			if err != nil {
				return nil, err
			}
			if err := add(val, node.Line()); err != nil {
				return nil, err
			}
			continue
		}

		value, err := ctx.EvaluateExpression(spread.value)
		if err != nil {
			return nil, err
		}
		if _, isString := value.(string); isString || !isIterable(value) {
			return nil, fmt.Errorf("only a sequence or a hash can be spread in a call, not %T, at line %d", value, spread.line)
		}
		_, err = eachItem(value, func(key, val interface{}) (bool, error) {
			if name, ok := key.(string); ok {
				if !named {
					return false, fmt.Errorf("a hash spreads named arguments, which a filter or a test does not take, at line %d", spread.line)
				}
				val = namedArg{name, val}
			}
			return true, add(val, spread.line)
		})
		if err != nil {
			return nil, err
		}
	}
	return args, nil
}

// namedArg is the value of a named argument
type namedArg struct {
	name  string
	value interface{}
}

// required marks a parameter without a default value
type required struct{}

// param is a parameter of a core filter or function and its default value
type param struct {
	name string
	def  interface{}
}

// The parameters of the core filters, after the filtered value, as in Twig
var filterParams = map[string][]param{
	"default":          {{"default", ""}},
	"escape":           {{"strategy", "html"}, {"charset", nil}},
	"e":                {{"strategy", "html"}, {"charset", nil}},
	"trim":             {{"character_mask", nil}, {"side", "both"}},
	"join":             {{"glue", ""}, {"and", nil}},
	"split":            {{"delimiter", required{}}, {"limit", nil}},
	"date":             {{"format", nil}, {"timezone", nil}},
	"date_modify":      {{"modifier", required{}}},
	"convert_encoding": {{"to", required{}}, {"from", required{}}},
	"slice":            {{"start", required{}}, {"length", nil}, {"preserve_keys", false}},
	"batch":            {{"size", required{}}, {"fill", nil}, {"preserve_keys", true}},
	"column":           {{"name", required{}}, {"index", nil}},
	"reverse":          {{"preserve_keys", false}},
	"sort":             {{"arrow", nil}},
	"map":              {{"arrow", required{}}},
	"filter":           {{"arrow", required{}}},
	"find":             {{"arrow", required{}}},
	"reduce":           {{"arrow", required{}}, {"initial", nil}},
	"replace":          {{"from", required{}}},
	"number_format":    {{"decimal", 0}, {"decimal_point", "."}, {"thousand_sep", ","}},
	"round":            {{"precision", 0}, {"method", "common"}},
}

// The parameters of the core functions, as in Twig
var functionParams = map[string][]param{
	"range":                {{"low", required{}}, {"high", required{}}, {"step", 1}},
	"date":                 {{"date", nil}, {"timezone", nil}},
	"cycle":                {{"values", required{}}, {"position", required{}}},
	"constant":             {{"constant", required{}}, {"object", nil}},
	"attribute":            {{"variable", required{}}, {"attribute", required{}}, {"arguments", nil}},
	"include":              {{"template", required{}}, {"variables", nil}, {"with_context", true}, {"ignore_missing", false}, {"sandboxed", false}},
	"include_only":         {{"template", required{}}, {"variables", nil}, {"ignore_missing", false}},
	"block":                {{"name", required{}}, {"template", nil}},
	"source":               {{"name", required{}}, {"ignore_missing", false}},
	"template_from_string": {{"template", required{}}, {"name", nil}},
	"max":                  {{"value", required{}}},
	"min":                  {{"value", required{}}},
}

// bindCall binds the arguments of a call of the filter or function name as
// bindNamed, when name is the core one: not a macro a from tag imports as
// name, nor a filter or function Go code added
func (p *Parser) bindCall(kind, name string, args []Node, line int) ([]Node, error) {
	if kind == "function" && p.imported[name] {
		return args, nil
	}
	if p.env != nil && (kind == "filter" && p.env.customFilters[name] || kind == "function" && p.env.customFunctions[name]) {
		return args, nil
	}
	return bindNamed(kind, name, args, line)
}

// bindNamed puts the named arguments of a call of the core filter or
// function name in the positions of its parameters, and the defaults of the
// parameters it skips. It returns args unchanged when there are none, or when
// the function is not a core one: a macro binds them when it is called.
func bindNamed(kind, name string, args []Node, line int) ([]Node, error) {
	first := -1
	for i, arg := range args {
		if _, ok := arg.(*NamedArgNode); ok {
			first = i
			break
		}
	}
	if first < 0 {
		return args, checkRequired(kind, name, args, line)
	}

	var params []param
	ok := false
	switch kind {
	case "filter":
		params, ok = filterParams[name]
	case "function":
		params, ok = functionParams[name]
		if !ok {
			return args, nil
		}
	}
	if !ok {
		return nil, fmt.Errorf("the %s %s does not take named arguments at line %d", name, kind, line)
	}
	// The positions of the named arguments are unknown after a spread
	for _, arg := range args[:first] {
		if _, ok := arg.(*SpreadArgNode); ok {
			return nil, fmt.Errorf("a named argument follows a spread one in the %s %s at line %d", name, kind, line)
		}
	}

	bound := make([]Node, first, max(first, len(params)))
	copy(bound, args[:first])
	for _, arg := range args[first:] {
		named := arg.(*NamedArgNode)
		pos := -1
		for i, p := range params {
			if argName(p.name) == argName(named.name) {
				pos = i
				break
			}
		}
		if pos < 0 {
			return nil, fmt.Errorf("unknown argument %q for the %s %s at line %d", named.name, name, kind, line)
		}
		if pos >= len(bound) {
			bound = bound[:pos+1]
		} else if bound[pos] != nil {
			return nil, fmt.Errorf("argument %q for the %s %s is given twice at line %d", named.name, name, kind, line)
		}
		bound[pos] = named.value
	}

	// The skipped parameters get their default values
	for i, arg := range bound {
		if arg != nil {
			continue
		}
		if _, ok := params[i].def.(required); ok {
			return nil, fmt.Errorf("missing argument %q for the %s %s at line %d", params[i].name, name, kind, line)
		}
		bound[i] = NewLiteralNode(params[i].def, line)
	}
	return bound, checkRequired(kind, name, bound, line)
}

// checkRequired reports a call of the core filter or function name whose
// positional args leave a required parameter without a value, as Twig's
// "Value for argument is required"; the length of a spread is unknown
func checkRequired(kind, name string, args []Node, line int) error {
	var params []param
	switch kind {
	case "filter":
		params = filterParams[name]
	case "function":
		params = functionParams[name]
	}
	for _, arg := range args {
		if _, ok := arg.(*SpreadArgNode); ok {
			return nil
		}
	}
	for i := len(args); i < len(params); i++ {
		if _, ok := params[i].def.(required); ok {
			return fmt.Errorf("value for argument %q is required for %s %q at line %d", params[i].name, kind, name, line)
		}
	}
	return nil
}

// argName normalises an argument name as Twig does: case and underscores do
// not count, so preserveKeys is preserve_keys
func argName(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "_", ""))
}

// noVarargs is the varargs of a macro call without extra arguments, boxed
// once so that a call does not allocate it
var noVarargs interface{} = []interface{}{}

// namedValue returns the value of the named argument name of a call
func namedValue(named []interface{}, name string) (interface{}, bool) {
	for _, arg := range named {
		if arg := arg.(namedArg); arg.name == name {
			return arg.value, true
		}
	}
	return nil, false
}

// noNamed reports an error when args has a named argument, for a call of
// something other than a macro
func noNamed(name string, args []interface{}) error {
	for _, arg := range args {
		if named, ok := arg.(namedArg); ok {
			return fmt.Errorf("%s does not take named arguments (%s)", name, named.name)
		}
	}
	return nil
}
