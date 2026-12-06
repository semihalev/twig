package twig

import (
	"fmt"
	"io"
)

// WithNode is {% with vars [only] %}...{% endwith %}: its body runs in an
// inner scope, so variables set inside do not leak out
type WithNode struct {
	vars Node // A mapping, or nil
	only bool // Hide the outer variables
	body []Node
	line int
}

func (n *WithNode) Type() NodeType {
	return NodeWith
}

func (n *WithNode) Line() int {
	return n.line
}

// Render renders the body in a child context
func (n *WithNode) Render(w io.Writer, ctx *RenderContext) error {
	var vars interface{}
	if n.vars != nil {
		var err error
		if vars, err = ctx.EvaluateExpression(n.vars); err != nil {
			return err
		}
	}

	child := ctx.Clone()
	defer child.Release()
	if n.only {
		child.parent = nil
	}

	if n.vars != nil {
		if err := setVariables(child, vars, "the with tag", n.line); err != nil {
			return err
		}
	}

	for _, node := range n.body {
		if err := node.Render(w, child); err != nil {
			return err
		}
	}
	return nil
}

// setVariables sets the keys and values of the variables of a with, include
// or embed tag in ctx. As Twig, a sequence or a mapping will do.
func setVariables(ctx *RenderContext, vars interface{}, tag string, line int) error {
	_, err := eachItem(vars, func(key, val interface{}) (bool, error) {
		ctx.SetVariable(fmt.Sprint(key), val)
		return true, nil
	})
	if err != nil || vars == nil {
		return fmt.Errorf("variables passed to %s must be a mapping at line %d", tag, line)
	}
	return nil
}

func (p *Parser) parseWith(parser *Parser) (Node, error) {
	withLine := parser.tokens[parser.tokenIndex-2].Line
	node := &WithNode{line: withLine}

	if parser.tokenIndex < len(parser.tokens) && !isBlockEndToken(parser.tokens[parser.tokenIndex].Type) &&
		!(parser.tokens[parser.tokenIndex].Type == TOKEN_NAME && parser.tokens[parser.tokenIndex].Value == "only") {
		vars, err := parser.parseExpression()
		if err != nil {
			return nil, err
		}
		node.vars = vars
	}
	if parser.tokenIndex < len(parser.tokens) && parser.tokens[parser.tokenIndex].Type == TOKEN_NAME &&
		parser.tokens[parser.tokenIndex].Value == "only" {
		node.only = true
		parser.tokenIndex++
	}
	if parser.tokenIndex >= len(parser.tokens) || !isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expected block end token after with at line %d, found %s", withLine, parser.describeToken())
	}
	parser.tokenIndex++

	body, err := parser.parseOuterTemplate()
	if err != nil {
		return nil, err
	}
	if parser.tokenIndex+2 >= len(parser.tokens) ||
		!isBlockStartToken(parser.tokens[parser.tokenIndex].Type) ||
		parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex+1].Value != "endwith" ||
		!isBlockEndToken(parser.tokens[parser.tokenIndex+2].Type) {
		return nil, fmt.Errorf("missing endwith tag for with at line %d", withLine)
	}
	parser.tokenIndex += 3
	node.body = body
	return node, nil
}
