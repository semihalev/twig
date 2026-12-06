package twig

import (
	"fmt"
	"slices"
)

func (p *Parser) parseMacro(parser *Parser) (Node, error) {
	// Get the line number of the macro token
	macroLine := parser.tokens[parser.tokenIndex-2].Line

	// Get the macro name
	if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
		return nil, fmt.Errorf("expected macro name after macro keyword at line %d", macroLine)
	}
	macroName := parser.tokens[parser.tokenIndex].Value
	parser.tokenIndex++

	// Expect opening parenthesis for parameters
	if parser.tokenIndex >= len(parser.tokens) ||
		parser.tokens[parser.tokenIndex].Type != TOKEN_PUNCTUATION ||
		parser.tokens[parser.tokenIndex].Value != "(" {
		return nil, fmt.Errorf("expected '(' after macro name at line %d", macroLine)
	}
	parser.tokenIndex++

	// Parse parameters
	var params []string
	var variadic string
	defaults := make(map[string]Node)

	// If we don't have a closing parenthesis immediately, we have parameters
	if parser.tokenIndex < len(parser.tokens) &&
		(parser.tokens[parser.tokenIndex].Type != TOKEN_PUNCTUATION ||
			parser.tokens[parser.tokenIndex].Value != ")") {

		for !parser.isPunct(")") { // a trailing comma ends the list
			// ...name takes the extra arguments, and is the last one
			if parser.isOperatorToken("...") {
				parser.tokenIndex++
				if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
					return nil, fmt.Errorf("a variadic argument must be a name at line %d", macroLine)
				}
				variadic = parser.tokens[parser.tokenIndex].Value
				if err := assignable(variadic, macroLine); err != nil {
					return nil, err
				}
				parser.tokenIndex++
				if parser.isOperatorToken("=") {
					return nil, fmt.Errorf("the variadic argument %q in macro %q cannot have a default value at line %d", variadic, macroName, macroLine)
				}
				if slices.Contains(params, variadic) {
					return nil, fmt.Errorf("the variadic argument %q in macro %q cannot have the same name as another argument at line %d", variadic, macroName, macroLine)
				}
				if parser.isPunct(",") {
					parser.tokenIndex++
				}
				if !parser.isPunct(")") {
					return nil, fmt.Errorf("the variadic argument %q in macro %q must be the last one at line %d", variadic, macroName, macroLine)
				}
				break
			}

			// Get parameter name
			if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
				return nil, fmt.Errorf("expected parameter name at line %d", macroLine)
			}

			paramName := parser.tokens[parser.tokenIndex].Value
			if paramName == "varargs" {
				return nil, fmt.Errorf("the argument \"varargs\" in macro %q cannot be defined because the variable \"varargs\" is reserved for arbitrary arguments at line %d", macroName, macroLine)
			}
			if err := assignable(paramName, macroLine); err != nil {
				return nil, err
			}
			if slices.Contains(params, paramName) {
				return nil, fmt.Errorf("argument %q is defined twice for macro %q at line %d", paramName, macroName, macroLine)
			}
			params = append(params, paramName)
			parser.tokenIndex++

			// Check for default value
			if parser.tokenIndex < len(parser.tokens) &&
				parser.tokens[parser.tokenIndex].Type == TOKEN_OPERATOR &&
				parser.tokens[parser.tokenIndex].Value == "=" {
				parser.tokenIndex++ // Skip =

				// Parse default value expression
				defaultExpr, err := parser.parseExpression()
				if err != nil {
					return nil, err
				}

				defaults[paramName] = defaultExpr
			}

			// Check if we have more parameters
			if parser.tokenIndex < len(parser.tokens) &&
				parser.tokens[parser.tokenIndex].Type == TOKEN_PUNCTUATION &&
				parser.tokens[parser.tokenIndex].Value == "," {
				parser.tokenIndex++ // Skip comma
				continue
			}

			break
		}
	}

	// Expect closing parenthesis
	if parser.tokenIndex >= len(parser.tokens) ||
		parser.tokens[parser.tokenIndex].Type != TOKEN_PUNCTUATION ||
		parser.tokens[parser.tokenIndex].Value != ")" {
		return nil, fmt.Errorf("expected ')' after macro parameters at line %d", macroLine)
	}
	parser.tokenIndex++

	// Expect block end
	if parser.tokenIndex >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END_TRIM) {
		return nil, fmt.Errorf("expected block end token after macro declaration at line %d", macroLine)
	}
	parser.tokenIndex++

	// Parse the macro body
	parser.scope.macroDepth++
	bodyNodes, err := parser.parseOuterTemplate()
	parser.scope.macroDepth--
	if err != nil {
		return nil, err
	}

	// Expect endmacro tag
	if parser.tokenIndex+1 >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_START &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_START_TRIM) ||
		parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex+1].Value != "endmacro" {
		return nil, fmt.Errorf("missing endmacro tag for macro '%s' at line %d",
			macroName, macroLine)
	}

	// Skip {% endmacro %}
	parser.tokenIndex += 2 // Skip {% endmacro

	// Twig allows the macro name after endmacro
	if parser.tokenIndex < len(parser.tokens) &&
		parser.tokens[parser.tokenIndex].Type == TOKEN_NAME &&
		parser.tokens[parser.tokenIndex].Value == macroName {
		parser.tokenIndex++
	}

	// Expect block end
	if parser.tokenIndex >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END_TRIM) {
		return nil, fmt.Errorf("expected block end token after endmacro at line %d", parser.tokens[parser.tokenIndex].Line)
	}
	parser.tokenIndex++

	macro := NewMacroNode(macroName, params, defaults, bodyNodes, macroLine)
	macro.variadic = variadic
	parser.scope.macros = append(parser.scope.macros, macro)
	return macro, nil
}
