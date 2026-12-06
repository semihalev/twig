package twig

import (
	"fmt"
	"strings"
)

// parseSandbox parses {% sandbox %}...{% endsandbox %}, as Twig's
// (deprecated) sandbox tag: only include tags, which render sandboxed, and
// blank text may be inside
func (p *Parser) parseSandbox(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line
	if err := parser.expectBlockEnd("sandbox", line); err != nil {
		return nil, err
	}
	body, err := parser.parseOuterTemplate()
	if err != nil {
		return nil, err
	}
	tag, err := parser.endTagName(line)
	if err != nil {
		return nil, err
	}
	if tag != "endsandbox" {
		return nil, fmt.Errorf("expected endsandbox, got %s at line %d", tag, line)
	}
	if err := parser.expectBlockEnd("endsandbox", line); err != nil {
		return nil, err
	}

	for _, node := range body {
		switch node := node.(type) {
		case *IncludeNode:
			node.sandboxed = true
		case *TextNode:
			if strings.TrimSpace(node.content) != "" {
				return nil, fmt.Errorf(`only "include" tags are allowed within a "sandbox" section at line %d`, node.Line())
			}
		default:
			return nil, fmt.Errorf(`only "include" tags are allowed within a "sandbox" section at line %d`, node.Line())
		}
	}
	return NewIfNode([]Node{NewLiteralNode(true, line)}, [][]Node{body}, nil, line), nil
}
