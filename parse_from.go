package twig

import (
	"fmt"
)

// parseFrom handles the from tag which imports macros from another template
// Example: {% from "macros.twig" import input, button %}
// Example: {% from "macros.twig" import input as field, button as btn %}
// The template is an expression, as in Twig.
func (p *Parser) parseFrom(parser *Parser) (Node, error) {
	// Get the line number of the from token
	fromLine := parser.tokens[parser.tokenIndex-1].Line

	templateExpr, err := parser.parseExpression()
	if err != nil {
		return nil, err
	}

	if parser.tokenIndex >= len(parser.tokens) ||
		parser.tokens[parser.tokenIndex].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex].Value != "import" {
		return nil, fmt.Errorf("expected 'import' after template path at line %d", fromLine)
	}
	parser.tokenIndex++

	// Macro names, each with an optional alias, separated by commas
	macros := []string{}
	aliases := map[string]string{}
	for {
		if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
			return nil, fmt.Errorf("expected macro name in from tag at line %d", fromLine)
		}
		macroName := parser.tokens[parser.tokenIndex].Value
		macros = append(macros, macroName)
		parser.tokenIndex++

		if parser.tokenIndex < len(parser.tokens) &&
			parser.tokens[parser.tokenIndex].Type == TOKEN_NAME &&
			parser.tokens[parser.tokenIndex].Value == "as" {
			parser.tokenIndex++
			if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
				return nil, fmt.Errorf("expected identifier after 'as' at line %d", fromLine)
			}
			aliases[macroName] = parser.tokens[parser.tokenIndex].Value
			parser.tokenIndex++
		}
		alias, ok := aliases[macroName]
		if !ok {
			alias = macroName
		}
		if err := assignable(alias, fromLine); err != nil {
			return nil, err
		}
		if parser.imported == nil {
			parser.imported = map[string]bool{}
		}
		parser.imported[alias] = true

		if parser.tokenIndex < len(parser.tokens) &&
			parser.tokens[parser.tokenIndex].Type == TOKEN_PUNCTUATION &&
			parser.tokens[parser.tokenIndex].Value == "," {
			parser.tokenIndex++
			continue
		}
		break
	}

	if parser.tokenIndex >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END_TRIM) {
		return nil, fmt.Errorf("expected block end token after from statement at line %d", fromLine)
	}
	parser.tokenIndex++

	return NewFromImportNode(templateExpr, macros, aliases, fromLine), nil
}
