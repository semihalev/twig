package twig

import "fmt"

func (p *Parser) parseExtends(parser *Parser) (Node, error) {
	// Get the line number of the extends token
	extendsLine := parser.tokens[parser.tokenIndex-2].Line

	switch {
	case parser.scope.blockDepth > 0:
		return nil, fmt.Errorf("cannot use extends in a block at line %d", extendsLine)
	case parser.scope.macroDepth > 0:
		return nil, fmt.Errorf("cannot use extends in a macro at line %d", extendsLine)
	case parser.scope.depth > 1:
		// Twig takes it as if it were at the top level whatever the
		// condition; a conditional parent is {% extends a ? 'x' : 'y' %}
		return nil, fmt.Errorf("extends must be a top-level tag at line %d", extendsLine)
	case parser.scope.extends:
		return nil, fmt.Errorf("multiple extends tags are forbidden at line %d", extendsLine)
	}
	parser.scope.extends = true

	// Get the parent template expression
	parentExpr, err := parser.parseExpression()
	if err != nil {
		return nil, err
	}

	// Expect the block end token
	if parser.tokenIndex >= len(parser.tokens) || !isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expected block end token after extends at line %d", extendsLine)
	}
	parser.tokenIndex++

	// Create the extends node
	extendsNode := &ExtendsNode{
		parent: parentExpr,
		line:   extendsLine,
	}

	return extendsNode, nil
}
