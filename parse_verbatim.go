package twig

import (
	"fmt"
)

// parseVerbatim parses a verbatim tag and its content. The tokenizer keeps
// the body of a verbatim block as a single raw TEXT token.
func (p *Parser) parseVerbatim(parser *Parser) (Node, error) {
	// Get the line number of the verbatim token
	verbatimLine := parser.tokens[parser.tokenIndex-2].Line

	// Expect the block end token
	if parser.tokenIndex >= len(parser.tokens) || !isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expected block end after verbatim tag at line %d", verbatimLine)
	}
	parser.tokenIndex++

	var content string
	if parser.tokenIndex < len(parser.tokens) && parser.tokens[parser.tokenIndex].Type == TOKEN_TEXT {
		content = parser.tokens[parser.tokenIndex].Value
		parser.tokenIndex++
	}

	// Expect {% endverbatim %}
	if parser.tokenIndex+2 >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_START && parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_START_TRIM) ||
		parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex+1].Value != "endverbatim" {
		return nil, fmt.Errorf("unclosed verbatim tag at line %d", verbatimLine)
	}
	if !isBlockEndToken(parser.tokens[parser.tokenIndex+2].Type) {
		return nil, fmt.Errorf("expected block end after endverbatim at line %d", parser.tokens[parser.tokenIndex].Line)
	}
	parser.tokenIndex += 3

	return NewVerbatimNode(content, verbatimLine), nil
}
