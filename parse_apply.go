package twig

import (
	"fmt"
)

func (p *Parser) parseApply(parser *Parser) (Node, error) {
	// Get the line number of the apply token
	applyLine := parser.tokens[parser.tokenIndex-2].Line

	// Parse the filters, a chain with arguments as in an expression:
	// {% apply lower|replace({'a': 'b'}) %}. The first one is the node's
	// filter; the rest are a filter chain on no base node.
	var filterName string
	var filterArgs []Node
	var chain Node
	for {
		if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
			return nil, fmt.Errorf("expected filter name in apply tag at line %d, found %s", applyLine, parser.describeToken())
		}
		name := parser.tokens[parser.tokenIndex].Value
		parser.tokenIndex++

		var args []Node
		if parser.isPunct("(") {
			var err error
			if args, err = parser.parseArguments("filter arguments", applyLine); err != nil {
				return nil, err
			}
		}
		args, err := parser.bindCall("filter", name, args, applyLine)
		if err != nil {
			return nil, err
		}
		if filterName == "" {
			filterName, filterArgs = name, args
		} else {
			chain = NewFilterNode(chain, name, args, applyLine)
		}

		if !parser.isPunct("|") {
			break
		}
		parser.tokenIndex++
	}

	// Expect the block end token
	if parser.tokenIndex >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END_TRIM) {
		return nil, fmt.Errorf("expected block end token after apply filter at line %d", applyLine)
	}
	parser.tokenIndex++

	// Parse the apply body
	applyBody, err := parser.parseOuterTemplate()
	if err != nil {
		return nil, err
	}

	// Expect endapply tag
	if parser.tokenIndex >= len(parser.tokens) || !isBlockStartToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expected endapply tag at line %d", applyLine)
	}
	parser.tokenIndex++

	// Expect 'endapply' token
	if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME || parser.tokens[parser.tokenIndex].Value != "endapply" {
		return nil, fmt.Errorf("expected 'endapply' at line %d", applyLine)
	}
	parser.tokenIndex++

	// Expect block end token
	if parser.tokenIndex >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END_TRIM) {
		return nil, fmt.Errorf("expected block end token after endapply at line %d", applyLine)
	}
	parser.tokenIndex++

	node := NewApplyNode(applyBody, filterName, filterArgs, applyLine)
	node.chain = chain
	return node, nil
}
