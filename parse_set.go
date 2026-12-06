package twig

import "fmt"

func (p *Parser) parseSet(parser *Parser) (Node, error) {
	// Get the line number of the set token
	setLine := parser.tokens[parser.tokenIndex-2].Line

	// Get the variable names: {% set a, b = ... %}
	var names []string
	for {
		if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
			return nil, fmt.Errorf("expected variable name after set at line %d", setLine)
		}
		if err := assignable(parser.tokens[parser.tokenIndex].Value, setLine); err != nil {
			return nil, err
		}
		names = append(names, parser.tokens[parser.tokenIndex].Value)
		parser.tokenIndex++
		if !parser.isPunct(",") {
			break
		}
		parser.tokenIndex++
	}

	// Block form: {% set x %}...{% endset %}
	if len(names) == 1 && parser.tokenIndex < len(parser.tokens) && isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		parser.tokenIndex++
		body, err := parser.parseOuterTemplate()
		if err != nil {
			return nil, err
		}
		if parser.tokenIndex+2 >= len(parser.tokens) ||
			!isBlockStartToken(parser.tokens[parser.tokenIndex].Type) ||
			parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME ||
			parser.tokens[parser.tokenIndex+1].Value != "endset" ||
			!isBlockEndToken(parser.tokens[parser.tokenIndex+2].Type) {
			return nil, fmt.Errorf("missing endset tag for set at line %d", setLine)
		}
		parser.tokenIndex += 3
		node := NewSetNode(names[0], nil, setLine)
		node.body = body
		if node.body == nil {
			node.body = []Node{}
		}
		return node, nil
	}

	// Expect '='
	if parser.tokenIndex >= len(parser.tokens) ||
		parser.tokens[parser.tokenIndex].Type != TOKEN_OPERATOR ||
		parser.tokens[parser.tokenIndex].Value != "=" {
		return nil, fmt.Errorf("expected '=' after variable name at line %d", setLine)
	}
	parser.tokenIndex++

	// Parse the value expressions
	var values []Node
	for {
		value, err := parser.parseExpression()
		if err != nil {
			return nil, err
		}
		values = append(values, value)
		if !parser.isPunct(",") {
			break
		}
		parser.tokenIndex++
	}
	if len(values) != len(names) {
		return nil, fmt.Errorf("when using set, you must have the same number of variables and assignments at line %d", setLine)
	}

	// Expect the block end token
	if parser.tokenIndex >= len(parser.tokens) || !isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expected block end token after set expression at line %d", setLine)
	}
	parser.tokenIndex++

	if len(names) == 1 {
		return NewSetNode(names[0], values[0], setLine), nil
	}
	node := NewSetNode("", nil, setLine)
	node.names = names
	node.values = values
	return node, nil
}
