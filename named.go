package twig

import (
	"fmt"
	"io"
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
	"default":       {{"default", ""}},
	"escape":        {{"strategy", "html"}, {"charset", nil}},
	"e":             {{"strategy", "html"}, {"charset", nil}},
	"trim":          {{"character_mask", nil}, {"side", "both"}},
	"join":          {{"glue", ""}, {"and", nil}},
	"split":         {{"delimiter", required{}}, {"limit", nil}},
	"date":          {{"format", nil}, {"timezone", nil}},
	"slice":         {{"start", required{}}, {"length", nil}},
	"sort":          {{"arrow", required{}}},
	"map":           {{"arrow", required{}}},
	"filter":        {{"arrow", required{}}},
	"find":          {{"arrow", required{}}},
	"reduce":        {{"arrow", required{}}, {"initial", nil}},
	"replace":       {{"from", required{}}},
	"number_format": {{"decimal", 0}, {"decimal_point", "."}, {"thousand_sep", ","}},
	"round":         {{"precision", 0}, {"method", "common"}},
}

// The parameters of the core functions, as in Twig
var functionParams = map[string][]param{
	"range":     {{"low", required{}}, {"high", required{}}, {"step", 1}},
	"date":      {{"date", nil}, {"timezone", nil}},
	"cycle":     {{"values", required{}}, {"position", required{}}},
	"constant":  {{"constant", required{}}, {"object", nil}},
	"attribute": {{"object", required{}}, {"attribute", required{}}, {"arguments", nil}},
	"include":   {{"template", required{}}, {"variables", nil}, {"with_context", true}, {"ignore_missing", false}, {"sandboxed", false}},
	"block":     {{"name", required{}}, {"template", nil}},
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
		return args, nil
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

	bound := make([]Node, first, max(first, len(params)))
	copy(bound, args[:first])
	for _, arg := range args[first:] {
		named := arg.(*NamedArgNode)
		pos := -1
		for i, p := range params {
			if p.name == named.name {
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
	return bound, nil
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
