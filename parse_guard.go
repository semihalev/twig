package twig

import (
	"fmt"
	"io"
)

// GuardNode is the condition of a guard tag: whether the function, filter
// or test name exists
type GuardNode struct {
	ExpressionNode
	kind, name string
}

// Render reports an error: a guard condition cannot be printed
func (n *GuardNode) Render(w io.Writer, ctx *RenderContext) error {
	return fmt.Errorf("a guard condition cannot be printed at line %d", n.line)
}

// exists reports whether the guarded callable exists
func (n *GuardNode) exists(ctx *RenderContext) bool {
	var ok bool
	switch n.kind {
	case "function":
		if ctx.env != nil {
			_, ok = ctx.env.functions[n.name]
		}
		ok = ok || n.name == "parent" || n.name == "include" || n.name == "block"
	case "filter":
		if ctx.env != nil {
			_, ok = ctx.env.filters[n.name]
		}
	case "test":
		if ctx.env != nil {
			_, ok = ctx.env.tests[n.name]
		}
		ok = ok || n.name == "defined"
	}
	return ok
}

// parseGuard parses {% guard function|filter|test name %}...{% else %}...
// {% endguard %}: the body renders when the callable exists, the else body
// when it does not, as in Twig
func (p *Parser) parseGuard(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line

	if parser.tokenIndex+1 >= len(parser.tokens) ||
		parser.tokens[parser.tokenIndex].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME {
		return nil, fmt.Errorf("expected a type and a name after guard at line %d", line)
	}
	kind := parser.tokens[parser.tokenIndex].Value
	if kind != "function" && kind != "filter" && kind != "test" {
		return nil, fmt.Errorf("guard type must be function, filter or test, not %q at line %d", kind, line)
	}
	name := parser.tokens[parser.tokenIndex+1].Value
	parser.tokenIndex += 2
	// Two word tests: same as, divisible by
	if kind == "test" && parser.tokenIndex < len(parser.tokens) &&
		parser.tokens[parser.tokenIndex].Type == TOKEN_NAME {
		name += "_" + parser.tokens[parser.tokenIndex].Value
		parser.tokenIndex++
	}
	if err := parser.expectBlockEnd("guard", line); err != nil {
		return nil, err
	}

	body, err := parser.parseOuterTemplate()
	if err != nil {
		return nil, err
	}

	var elseBody []Node
	tag, err := parser.endTagName(line)
	if err != nil {
		return nil, err
	}
	if tag == "else" {
		if err := parser.expectBlockEnd("else", line); err != nil {
			return nil, err
		}
		if elseBody, err = parser.parseOuterTemplate(); err != nil {
			return nil, err
		}
		if tag, err = parser.endTagName(line); err != nil {
			return nil, err
		}
	}
	if tag != "endguard" {
		return nil, fmt.Errorf("expected else or endguard, got %s at line %d", tag, line)
	}
	if err := parser.expectBlockEnd("endguard", line); err != nil {
		return nil, err
	}

	condition := &GuardNode{ExpressionNode: ExpressionNode{line: line}, kind: kind, name: name}
	return NewIfNode([]Node{condition}, [][]Node{body}, elseBody, line), nil
}

// endTagName reads the name of the tag that ended a body
func (p *Parser) endTagName(line int) (string, error) {
	if p.tokenIndex+1 >= len(p.tokens) || !isBlockStartToken(p.tokens[p.tokenIndex].Type) ||
		p.tokens[p.tokenIndex+1].Type != TOKEN_NAME {
		return "", fmt.Errorf("unclosed tag at line %d", line)
	}
	p.tokenIndex += 2
	return p.tokens[p.tokenIndex-1].Value, nil
}

// expectBlockEnd skips the %} ending the tag
func (p *Parser) expectBlockEnd(tag string, line int) error {
	if p.tokenIndex >= len(p.tokens) || !isBlockEndToken(p.tokens[p.tokenIndex].Type) {
		return fmt.Errorf("expected block end after %s at line %d", tag, line)
	}
	p.tokenIndex++
	return nil
}
