package twig

import "fmt"

// parseAutoescape parses {% autoescape %}, {% autoescape 'strategy' %} and
// {% autoescape false %} ... {% endautoescape %}
func (p *Parser) parseAutoescape(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line

	isBlockEnd := func() bool {
		return parser.tokenIndex < len(parser.tokens) &&
			(parser.tokens[parser.tokenIndex].Type == TOKEN_BLOCK_END ||
				parser.tokens[parser.tokenIndex].Type == TOKEN_BLOCK_END_TRIM)
	}

	// Without an argument the strategy is html
	strategy := "html"
	if !isBlockEnd() {
		expr, err := parser.parseExpression()
		if err != nil {
			return nil, err
		}
		lit, ok := expr.(*LiteralNode)
		if !ok {
			return nil, fmt.Errorf("autoescape takes a string or false at line %d", line)
		}
		switch v := lit.value.(type) {
		case bool:
			if v {
				strategy = "html"
			} else {
				strategy = ""
			}
		case string:
			strategy = v
		default:
			return nil, fmt.Errorf("autoescape takes a string or false at line %d", line)
		}
	}

	if !isBlockEnd() {
		return nil, fmt.Errorf("expected block end after autoescape at line %d", line)
	}
	parser.tokenIndex++

	body, err := parser.parseOuterTemplate()
	if err != nil {
		return nil, err
	}

	// Expect {% endautoescape %}
	if parser.tokenIndex+1 >= len(parser.tokens) || !isBlockStartToken(parser.tokens[parser.tokenIndex].Type) ||
		parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME || parser.tokens[parser.tokenIndex+1].Value != "endautoescape" {
		return nil, fmt.Errorf("missing endautoescape tag for autoescape at line %d", line)
	}
	parser.tokenIndex += 2

	if !isBlockEnd() {
		return nil, fmt.Errorf("expected block end after endautoescape at line %d", line)
	}
	parser.tokenIndex++

	return NewAutoescapeNode(strategy, body, line), nil
}
