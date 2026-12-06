package twig

import (
	"fmt"
	"io"
	"strings"
)

// SafeString is a string that is already escaped (or trusted) for output:
// autoescaping prints it as is. The raw and escape filters return it, and a
// Go value of this type passed in the context is printed unescaped too.
type SafeString string

// safeFilters are the filters whose output autoescaping prints as is, as Twig
// marks them is_safe, with the strategy it is safe for ("all" for every one);
// escape and e are safe for their own strategy (see filterIsSafe)
var safeFilters = map[string]string{
	"raw":       "all",
	"nl2br":     "html",
	"spaceless": "html",
}

// filterIsSafe reports whether the output of the filter name with args needs
// no escaping for strategy, as Twig's is_safe; html_attr output is safe for
// html_attr_relaxed and html, and html_attr_relaxed output for html
func filterIsSafe(name string, args []interface{}, want string) bool {
	strategy := safeFilters[name]
	if name == "escape" || name == "e" {
		strategy = "html"
		if len(args) > 0 && args[0] != nil {
			strategy = toString(args[0])
		}
	}
	return strategy == "all" || (strategy != "" && strategy == want) ||
		strategy == "html_attr" && (want == "html" || want == "html_attr_relaxed") ||
		strategy == "html_attr_relaxed" && want == "html"
}

// preEscapeSafe marks value safe when the filter name with args made it safe
// for html, so the next filter's pre-escape skips it whatever the autoescape
// strategy, as Twig decides it statically
func preEscapeSafe(value interface{}, name string, args []interface{}) interface{} {
	if s, ok := value.(string); ok && filterIsSafe(name, args, "html") {
		return SafeString(s)
	}
	return value
}

// safeFunctions are the functions whose output autoescaping prints as is
var safeFunctions = map[string]bool{
	"include": true,
	"dump":    true,
	"source":  true,
}

// htmlSpecialChars are the characters the html strategy escapes
const htmlSpecialChars = "&<>\"'"

// htmlEscaper escapes the way Twig's html strategy (htmlspecialchars) does
var htmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&#039;",
)

// escapeString escapes s for the strategy of an autoescape context
func (ctx *RenderContext) escapeString(s, strategy string) (string, error) {
	if strategy == "html" {
		if !strings.ContainsAny(s, htmlSpecialChars) {
			return s, nil
		}
		return htmlEscaper.Replace(s), nil
	}

	escaped, err := ctx.ApplyFilter("escape", s, strategy)
	if err != nil {
		return "", err
	}
	return ctx.ToString(escaped), nil
}

// writeValue writes a printed value, escaped when autoescaping is on and the
// value is not a SafeString
func (ctx *RenderContext) writeValue(w io.Writer, value interface{}) error {
	var s string
	switch v := value.(type) {
	case SafeString:
		_, err := WriteString(w, string(v))
		return err
	case string:
		s = v
	case nil:
		return nil
	case func(args ...interface{}) (interface{}, error):
		// As Twig's Closure, which has no string form
		return fmt.Errorf("an arrow function cannot be printed")
	case int, int64, float64, bool:
		// Numbers and booleans never need escaping
		_, err := WriteString(w, ctx.ToString(v))
		return err
	default:
		s = ctx.ToString(value)
	}

	if ctx.autoescape != "" {
		var err error
		if s, err = ctx.escapeString(s, ctx.autoescape); err != nil {
			return err
		}
	}
	_, err := WriteString(w, s)
	return err
}

// AutoescapeNode renders its body with another autoescape strategy:
// {% autoescape %}, {% autoescape 'js' %} or {% autoescape false %}
type AutoescapeNode struct {
	strategy string // "" turns escaping off
	body     []Node
	line     int
}

// NewAutoescapeNode creates an AutoescapeNode
func NewAutoescapeNode(strategy string, body []Node, line int) *AutoescapeNode {
	return &AutoescapeNode{strategy: strategy, body: body, line: line}
}

func (n *AutoescapeNode) Type() NodeType { return NodeAutoescape }

func (n *AutoescapeNode) Line() int { return n.line }

// Render renders the body with the node's strategy, then restores the outer one
func (n *AutoescapeNode) Render(w io.Writer, ctx *RenderContext) error {
	outer := ctx.autoescape
	ctx.autoescape = n.strategy
	defer func() { ctx.autoescape = outer }()

	for _, node := range n.body {
		if err := node.Render(w, ctx); err != nil {
			return err
		}
	}
	return nil
}
