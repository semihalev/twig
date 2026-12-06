package twig

import (
	"fmt"
)

func (p *Parser) parseDo(parser *Parser) (Node, error) {
	// Get the line number for error reporting
	doLine := parser.tokens[parser.tokenIndex-2].Line

	// Check if we have an empty do tag ({% do %})
	if parser.tokenIndex < len(parser.tokens) && isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		// Empty do tag is not valid
		return nil, fmt.Errorf("do tag cannot be empty at line %d", doLine)
	}

	// Parse the expression to be executed; {% do x = 1 %} is an assignment
	// expression
	expr, err := parser.parseExpression()
	if err != nil {
		return nil, fmt.Errorf("error parsing expression in do tag at line %d: %w", doLine, err)
	}

	// Make sure we have the closing tag
	if parser.tokenIndex >= len(parser.tokens) || !isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expecting end of do tag at line %d", doLine)
	}
	parser.tokenIndex++

	// Create and return the DoNode
	return NewDoNode(expr, doLine), nil
}
