package twig

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Token types
const (
	TOKEN_TEXT          = iota
	TOKEN_VAR_START     // {{
	TOKEN_VAR_END       // }}
	TOKEN_BLOCK_START   // {%
	TOKEN_BLOCK_END     // %}
	TOKEN_COMMENT_START // {#
	TOKEN_COMMENT_END   // #}
	TOKEN_NAME
	TOKEN_NUMBER
	TOKEN_STRING
	TOKEN_OPERATOR
	TOKEN_PUNCTUATION
	TOKEN_EOF

	// Whitespace control token types
	TOKEN_VAR_START_TRIM   // {{-
	TOKEN_VAR_END_TRIM     // -}}
	TOKEN_BLOCK_START_TRIM // {%-
	TOKEN_BLOCK_END_TRIM   // -%}
)

// Parser handles parsing Twig templates into node trees
type Parser struct {
	source     string
	tokens     []Token
	tokenIndex int
	filename   string
	cursor     int
	line       int
	uses       []*UseNode // The use tags parsed and not yet found at a template's top level
	scope      templateScope
	tags       []string        // The tags the template uses, each once, for the sandbox
	env        *Environment    // The callables a guard tag checks; nil: guard decides when it renders
	dropping   int             // Inside a guard branch that is dropped, where unknown callables are allowed
	imported   map[string]bool // The names a from tag imports macros as: a call of one is the macro's
}

// templateScope is what the parser tracks of the template it is in (an
// embed body is a template of its own) to report Twig's errors: a block
// defined twice, extends twice or extends inside a block or a macro
type templateScope struct {
	blocks     map[string]int // block name to the line it is defined at
	depth      int            // nesting of tag bodies; 1 at the top level
	blockDepth int
	macroDepth int
	extends    bool
	macros     []*MacroNode // every macro defined, at any depth, in order
}

// Token represents a lexical token
type Token struct {
	Type  int
	Value string
	Line  int
}

// Parse parses a template source into a node tree
func (p *Parser) Parse(source string) (Node, error) {
	p.source = source
	p.cursor = 0
	p.line = 1
	p.tokenIndex = 0
	p.uses = nil
	p.scope = templateScope{}
	p.tags = nil

	// The tokens live in the pooled tokenizer's buffer, so the tokenizer
	// goes back to the pool only after parsing is done with them
	tokenizer := GetTokenizer(p.source, 0)
	defer ReleaseTokenizer(tokenizer)

	var err error
	p.tokens, err = tokenizer.TokenizeHtmlPreserving()
	if err != nil {
		return nil, fmt.Errorf("tokenization error: %w", err)
	}
	tokenizer.ApplyWhitespaceControl()

	nodes, err := p.parseOuterTemplate()
	// parseOuterTemplate stops before an end tag only for an enclosing
	// block, and there is none at the top: the tag has no opening one
	if err == nil && p.tokenIndex < len(p.tokens) && p.tokens[p.tokenIndex].Type != TOKEN_EOF {
		tag := p.tokens[p.tokenIndex+1]
		err = fmt.Errorf("unexpected %q tag at line %d", tag.Value, tag.Line)
	}
	p.tokens = nil
	if err != nil {
		return nil, fmt.Errorf("parsing error: %w", err)
	}
	if p.scope.extends {
		if err := checkChildBody(nodes); err != nil {
			return nil, fmt.Errorf("parsing error: %w", err)
		}
	}
	p.takeTopLevelUses(nodes)
	if len(p.uses) > 0 {
		line := p.uses[0].line
		p.uses = nil
		return nil, fmt.Errorf("parsing error: use must be a top-level tag at line %d", line)
	}

	root := NewRootNode(nodes, 1)
	root.tags = p.tags
	root.macroDefs = p.scope.macros
	return root, nil
}

// blockHandlers maps a block tag name to its parser. It is filled in init
// because the handlers refer back to it through parseOuterTemplate.
var blockHandlers map[string]func(*Parser, *Parser) (Node, error)

func init() {
	blockHandlers = map[string]func(*Parser, *Parser) (Node, error){
		"if":         (*Parser).parseIf,
		"for":        (*Parser).parseFor,
		"block":      (*Parser).parseBlock,
		"extends":    (*Parser).parseExtends,
		"include":    (*Parser).parseInclude,
		"set":        (*Parser).parseSet,
		"do":         (*Parser).parseDo,
		"macro":      (*Parser).parseMacro,
		"import":     (*Parser).parseImport,
		"from":       (*Parser).parseFrom,
		"spaceless":  (*Parser).parseSpaceless,
		"verbatim":   (*Parser).parseVerbatim,
		"apply":      (*Parser).parseApply,
		"with":       (*Parser).parseWith,
		"autoescape": (*Parser).parseAutoescape,
		"embed":      (*Parser).parseEmbed,
		"guard":      (*Parser).parseGuard,
		"use":        (*Parser).parseUse,
		"sandbox":    (*Parser).parseSandbox,
		// Tags with no effect here: output is not buffered per tag,
		// deprecations are not reported, types are for static analysis
		"flush":      (*Parser).parseFlush,
		"deprecated": (*Parser).parseDeprecated,
		"types":      (*Parser).parseTypes,
	}
}

// isEndTagName reports whether name closes or continues an enclosing block;
// parseOuterTemplate hands these back to the block's parser
func isEndTagName(name string) bool {
	switch name {
	case "endif", "endfor", "endblock", "endmacro", "else", "elseif",
		"endspaceless", "endapply", "endverbatim", "endset", "endwith", "endautoescape",
		"endembed", "endguard", "endsandbox":
		return true
	}
	return false
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// processEscapeSequences handles escape sequences in string literals
func processEscapeSequences(s string) string {
	if strings.IndexByte(s, '\\') == -1 {
		return s
	}

	var result strings.Builder
	result.Grow(len(s))

	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				result.WriteByte('\n')
			case 'r':
				result.WriteByte('\r')
			case 't':
				result.WriteByte('\t')
			case 'f':
				result.WriteByte('\f')
			case 'v':
				result.WriteByte('\v')
			case 'x':
				// \xH or \xHH, as Twig's lexer; \x alone is x
				v, n := 0, 0
				for ; n < 2 && i+1+n < len(s); n++ {
					d := unhex(s[i+1+n])
					if d < 0 {
						break
					}
					v = v*16 + d
				}
				if n == 0 {
					result.WriteByte('x')
				} else {
					result.WriteByte(byte(v))
					i += n
				}
			case '0', '1', '2', '3', '4', '5', '6', '7':
				// Octal \N, \NN or \NNN
				v, n := 0, 0
				for ; n < 3 && i+n < len(s) && s[i+n] >= '0' && s[i+n] <= '7'; n++ {
					v = v*8 + int(s[i+n]-'0')
				}
				result.WriteByte(byte(v))
				i += n - 1
			default:
				// \\, \", \', \{, \} and unknown escapes keep the escaped character
				result.WriteByte(s[i])
			}
		} else {
			result.WriteByte(s[i])
		}
	}
	return result.String()
}

// unhex returns the value of the hex digit c, or -1
func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// Parse the outer level of a template (text, print tags, blocks)
func (p *Parser) parseOuterTemplate() ([]Node, error) {
	var nodes []Node
	p.scope.depth++
	defer func() { p.scope.depth-- }()

	for p.tokenIndex < len(p.tokens) && p.tokens[p.tokenIndex].Type != TOKEN_EOF {
		token := p.tokens[p.tokenIndex]

		switch token.Type {
		case TOKEN_TEXT:
			nodes = append(nodes, NewTextNode(token.Value, token.Line))
			p.tokenIndex++

		case TOKEN_VAR_START, TOKEN_VAR_START_TRIM:
			p.tokenIndex++
			expr, err := p.parseExpression()
			if err != nil {
				return nil, err
			}

			nodes = append(nodes, NewPrintNode(expr, token.Line))

			if p.tokenIndex >= len(p.tokens) || !isVarEndToken(p.tokens[p.tokenIndex].Type) {
				return nil, fmt.Errorf("expected }} or -}} at line %d, found %s", token.Line, p.describeToken())
			}
			p.tokenIndex++

		case TOKEN_BLOCK_START, TOKEN_BLOCK_START_TRIM:
			p.tokenIndex++

			if p.tokenIndex >= len(p.tokens) || p.tokens[p.tokenIndex].Type != TOKEN_NAME {
				return nil, fmt.Errorf("expected block name at line %d", token.Line)
			}

			blockName := p.tokens[p.tokenIndex].Value
			p.tokenIndex++

			// An end tag belongs to the parser of the enclosing block:
			// step back to the start of the tag and return to it
			if isEndTagName(blockName) {
				p.tokenIndex -= 2
				return nodes, nil
			}

			handler, ok := blockHandlers[blockName]
			if !ok {
				return nil, fmt.Errorf("unknown block type '%s' at line %d", blockName, token.Line)
			}
			if !slices.Contains(p.tags, blockName) {
				p.tags = append(p.tags, blockName)
			}

			node, err := handler(p, p)
			if err != nil {
				return nil, err
			}

			nodes = append(nodes, node)

		case TOKEN_COMMENT_START:
			// Skip comments
			p.tokenIndex++
			for p.tokenIndex < len(p.tokens) && p.tokens[p.tokenIndex].Type != TOKEN_COMMENT_END {
				p.tokenIndex++
			}
			if p.tokenIndex >= len(p.tokens) {
				return nil, fmt.Errorf("unclosed comment starting at line %d", token.Line)
			}
			p.tokenIndex++

		default:
			return nil, fmt.Errorf("unexpected token %v at line %d", token.Type, token.Line)
		}
	}

	return nodes, nil
}

// describeToken describes the current token for error messages
func (p *Parser) describeToken() string {
	if p.tokenIndex >= len(p.tokens) {
		return "end of template"
	}
	tok := p.tokens[p.tokenIndex]
	switch tok.Type {
	case TOKEN_NAME, TOKEN_NUMBER, TOKEN_OPERATOR, TOKEN_PUNCTUATION:
		return fmt.Sprintf("%q", tok.Value)
	case TOKEN_STRING:
		return fmt.Sprintf("string %q", tok.Value)
	case TOKEN_VAR_END, TOKEN_VAR_END_TRIM, TOKEN_BLOCK_END, TOKEN_BLOCK_END_TRIM:
		return "end of tag"
	case TOKEN_EOF:
		return "end of template"
	}
	return fmt.Sprintf("token %d", tok.Type)
}

// isPunct reports whether the current token is the punctuation value
func (p *Parser) isPunct(value string) bool {
	return p.tokenIndex < len(p.tokens) &&
		p.tokens[p.tokenIndex].Type == TOKEN_PUNCTUATION &&
		p.tokens[p.tokenIndex].Value == value
}

// isOperatorToken reports whether the current token is the operator value
func (p *Parser) isOperatorToken(value string) bool {
	return p.tokenIndex < len(p.tokens) &&
		p.tokens[p.tokenIndex].Type == TOKEN_OPERATOR &&
		p.tokens[p.tokenIndex].Value == value
}

// expectPunct consumes the punctuation value or returns an error
func (p *Parser) expectPunct(value, context string, line int) error {
	if !p.isPunct(value) {
		return fmt.Errorf("expected '%s' %s at line %d, found %s", value, context, line, p.describeToken())
	}
	p.tokenIndex++
	return nil
}

// Operator precedence levels (higher number = higher precedence), as in Twig
const (
	PREC_LOWEST   = 0
	PREC_OR       = 10  // or, ||
	PREC_XOR      = 12  // xor
	PREC_AND      = 15  // and, &&
	PREC_BOR      = 16  // b-or
	PREC_BXOR     = 17  // b-xor
	PREC_BAND     = 18  // b-and
	PREC_COMPARE  = 20  // ==, !=, <, >, <=, >=, <=>, in, not in, matches, starts with, ends with, has some, has every
	PREC_RANGE    = 25  // ..
	PREC_SUM      = 30  // +, -
	PREC_CONCAT   = 40  // ~
	PREC_NOT      = 50  // not (unary)
	PREC_PRODUCT  = 60  // *, /, //, %
	PREC_TEST     = 100 // is, is not
	PREC_POWER    = 200 // **, ^
	PREC_COALESCE = 300 // ??
	PREC_PREFIX   = 500 // -, + (unary)
)

// getOperatorPrecedence returns the precedence of a binary operator, or -1
// if operator is not one
func getOperatorPrecedence(operator string) int {
	switch operator {
	case "or", "||":
		return PREC_OR
	case "xor":
		return PREC_XOR
	case "and", "&&":
		return PREC_AND
	case "b-or":
		return PREC_BOR
	case "b-xor":
		return PREC_BXOR
	case "b-and":
		return PREC_BAND
	case "==", "!=", "===", "!==", "<", ">", "<=", ">=", "<=>", "in", "not in", "matches", "starts with", "ends with",
		"has some", "has every":
		return PREC_COMPARE
	case "..":
		return PREC_RANGE
	case "+", "-":
		return PREC_SUM
	case "~":
		return PREC_CONCAT
	case "*", "/", "//", "%":
		return PREC_PRODUCT
	case "is", "is not", "not defined":
		return PREC_TEST
	case "**", "^":
		return PREC_POWER
	case "??":
		return PREC_COALESCE
	}
	return -1
}

// peekBinaryOperator returns the binary operator at the current token and
// the number of tokens it spans, or "" if the expression ends here
func (p *Parser) peekBinaryOperator() (string, int) {
	if p.tokenIndex >= len(p.tokens) {
		return "", 0
	}
	tok := p.tokens[p.tokenIndex]

	switch tok.Type {
	case TOKEN_OPERATOR:
		if getOperatorPrecedence(tok.Value) >= 0 {
			return tok.Value, 1
		}

	case TOKEN_NAME:
		next := ""
		if p.tokenIndex+1 < len(p.tokens) && p.tokens[p.tokenIndex+1].Type == TOKEN_NAME {
			next = p.tokens[p.tokenIndex+1].Value
		}
		switch tok.Value {
		case "and", "or", "xor", "in", "matches":
			return tok.Value, 1
		case "has":
			switch next {
			case "some":
				return "has some", 2
			case "every":
				return "has every", 2
			}
		case "is":
			if next == "not" {
				return "is not", 2
			}
			return "is", 1
		case "not":
			switch next {
			case "in":
				return "not in", 2
			case "defined":
				return "not defined", 2
			}
		case "starts":
			if next == "with" {
				return "starts with", 2
			}
		case "ends":
			if next == "with" {
				return "ends with", 2
			}
		case "b":
			// b-and, b-or and b-xor are read as b, -, and
			if p.tokenIndex+2 < len(p.tokens) && p.tokens[p.tokenIndex+1].Value == "-" &&
				p.tokens[p.tokenIndex+2].Type == TOKEN_NAME {
				switch op := "b-" + p.tokens[p.tokenIndex+2].Value; op {
				case "b-and", "b-or", "b-xor":
					return op, 3
				}
			}
		}
	}

	return "", 0
}

// parseExpression parses a full expression, including the ternary operators
func (p *Parser) parseExpression() (Node, error) {
	expr, err := p.parseElvis()
	if err != nil {
		return nil, err
	}

	if p.isOperatorToken("=") {
		return p.parseAssignment(expr)
	}

	if p.isPunct("?") {
		return p.parseConditionalExpression(expr)
	}

	return expr, nil
}

// parseElvis parses a ?: b, also written "? :", which is a ? a : b. As
// Twig's, it is right associative and binds tighter than ? : and =, so
// 1 ?: 0 ? 'a' : 'b' is (1 ?: 0) ? 'a' : 'b'
func (p *Parser) parseElvis() (Node, error) {
	start := p.tokenIndex

	expr, err := p.parseBinary(PREC_LOWEST)
	if err != nil {
		return nil, err
	}

	elvis := p.isOperatorToken("?:")
	end := p.tokenIndex
	if p.isPunct("?") && p.tokenIndex+1 < len(p.tokens) &&
		p.tokens[p.tokenIndex+1].Type == TOKEN_PUNCTUATION && p.tokens[p.tokenIndex+1].Value == ":" {
		elvis = true
		end++
	}
	if !elvis {
		return expr, nil
	}

	// The condition is parsed again so that the node tree stays a tree
	line := p.tokens[p.tokenIndex].Line
	p.tokenIndex = start
	trueExpr, err := p.parseBinary(PREC_LOWEST)
	if err != nil {
		return nil, err
	}
	p.tokenIndex = end + 1

	falseExpr, err := p.parseElvis()
	if err != nil {
		return nil, err
	}
	return NewConditionalNode(expr, trueExpr, falseExpr, line), nil
}

// Parse ternary conditional expression (condition ? true_expr : false_expr);
// without ": false_expr" the false value is an empty string
func (p *Parser) parseConditionalExpression(condition Node) (Node, error) {
	line := p.tokens[p.tokenIndex].Line

	// Skip the "?" token
	p.tokenIndex++

	trueExpr, err := p.parseExpression()
	if err != nil {
		return nil, err
	}

	var falseExpr Node
	if p.isPunct(":") {
		p.tokenIndex++
		falseExpr, err = p.parseExpression()
		if err != nil {
			return nil, err
		}
	} else {
		falseExpr = NewLiteralNode("", line)
	}

	return NewConditionalNode(condition, trueExpr, falseExpr, line), nil
}

// parseBinary parses binary operations whose operators have at least
// minPrec precedence (precedence climbing)
func (p *Parser) parseBinary(minPrec int) (Node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}

	for {
		op, width := p.peekBinaryOperator()
		if op == "" {
			return left, nil
		}
		prec := getOperatorPrecedence(op)
		if prec < minPrec {
			return left, nil
		}

		line := p.tokens[p.tokenIndex].Line
		p.tokenIndex += width

		switch op {
		case "is", "is not", "not defined":
			left, err = p.parseTest(left, op, line)
			if err != nil {
				return nil, err
			}
			continue
		}

		// Right associative operators bind their right side at the same level
		nextMin := prec + 1
		if op == "**" || op == "^" || op == "??" {
			nextMin = prec
		}

		right, err := p.parseBinary(nextMin)
		if err != nil {
			return nil, err
		}

		// a ?? b tests that a is defined, as Twig's NullCoalesceBinary
		if op == "??" {
			if err := checkDefinedTest(left, line); err != nil {
				return nil, err
			}
		}

		left = NewBinaryNode(op, left, right, line)
	}
}

// checkDefinedTest fails as Twig's DefinedTest: only names, attributes,
// items, calls, literals and arrays can be tested
func checkDefinedTest(node Node, line int) error {
	switch node.(type) {
	case *VariableNode, *GetAttrNode, *GetItemNode, *FunctionNode,
		*LiteralNode, *ArrayNode, *HashNode, *nullSafeNode:
		return nil
	}
	return fmt.Errorf(`the "defined" test only works with simple variables at line %d`, line)
}

// parseTest parses the test after "is", "is not" or "not defined"
func (p *Parser) parseTest(node Node, op string, line int) (Node, error) {
	test := "defined"
	var args []Node

	if op != "not defined" {
		if p.tokenIndex >= len(p.tokens) || p.tokens[p.tokenIndex].Type != TOKEN_NAME {
			return nil, fmt.Errorf("expected test name after '%s' at line %d, found %s", op, line, p.describeToken())
		}
		test = p.tokens[p.tokenIndex].Value
		p.tokenIndex++

		// A name after the test name, not an operator, is its second word
		// when the environment has that two-word test, as Twig: same as,
		// divisible by. In a dropped guard branch any test is allowed.
		if p.tokenIndex < len(p.tokens) && p.tokens[p.tokenIndex].Type == TOKEN_NAME &&
			p.tokens[p.tokenIndex].Value != "not" {
			two := test + " " + p.tokens[p.tokenIndex].Value
			if op, _ := p.peekBinaryOperator(); op == "" &&
				(p.env == nil || p.dropping > 0 || p.env.tests[two] != nil ||
					hasDynamic(p.env.dynamicTests, two)) {
				test = two
				p.tokenIndex++
			}
		}

		if p.isPunct("(") {
			var err error
			args, err = p.parseArguments("test arguments", line)
			if err != nil {
				return nil, err
			}
			if args, err = bindNamed("test", test, args, line); err != nil {
				return nil, err
			}
		} else if test == "divisible by" || test == "same as" {
			// As in Twig, their one argument may be given without
			// parentheses: an expression of the test's precedence
			arg, err := p.parseBinary(PREC_TEST)
			if err != nil {
				return nil, err
			}
			args = []Node{arg}
		}
	}

	if test == "defined" {
		if err := checkDefinedTest(node, line); err != nil {
			return nil, err
		}
	}

	var result Node = NewTestNode(node, test, args, line)
	if op != "is" {
		result = NewUnaryNode("not", result, line)
	}
	return result, nil
}

// parseUnary parses a unary operation or a primary expression with its
// postfix operations
func (p *Parser) parseUnary() (Node, error) {
	if p.tokenIndex >= len(p.tokens) {
		return nil, fmt.Errorf("unexpected end of template")
	}

	token := p.tokens[p.tokenIndex]
	if (token.Type == TOKEN_NAME && token.Value == "not") ||
		(token.Type == TOKEN_OPERATOR && (token.Value == "-" || token.Value == "+")) {
		p.tokenIndex++

		prec := PREC_PREFIX
		if token.Value == "not" {
			prec = PREC_NOT
		}

		operand, err := p.parseBinary(prec)
		if err != nil {
			return nil, err
		}
		// As Twig, which compiles to PHP: ** binds tighter than a unary
		// minus or plus, so -1 ** 0 is -(1 ** 0); (-1) ** 0 is not
		if token.Value != "not" {
			for {
				op, width := p.peekBinaryOperator()
				if op != "**" && op != "^" {
					break
				}
				line := p.tokens[p.tokenIndex].Line
				p.tokenIndex += width
				right, err := p.parseBinary(PREC_POWER)
				if err != nil {
					return nil, err
				}
				operand = NewBinaryNode(op, operand, right, line)
			}
		}
		return NewUnaryNode(token.Value, operand, token.Line), nil
	}

	primary, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	return p.parsePostfix(primary)
}

// parsePrimary parses a literal, variable, function call, array, hash or
// parenthesized expression
func (p *Parser) parsePrimary() (Node, error) {
	token := p.tokens[p.tokenIndex]

	if params, end := p.arrowParams(); end > 0 {
		for _, param := range params {
			if err := assignable(param, token.Line); err != nil {
				return nil, err
			}
		}
		p.tokenIndex = end + 1 // Skip "=>"
		body, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return NewArrowNode(params, body, token.Line), nil
	}

	switch token.Type {
	case TOKEN_STRING:
		p.tokenIndex++
		return NewLiteralNode(processEscapeSequences(token.Value), token.Line), nil

	case TOKEN_NUMBER:
		p.tokenIndex++
		number := token.Value
		if strings.IndexByte(number, '_') >= 0 {
			number = strings.ReplaceAll(number, "_", "")
		}
		if strings.IndexAny(number, ".eE") == -1 {
			if val, err := strconv.Atoi(number); err == nil {
				return NewLiteralNode(val, token.Line), nil
			}
		}
		val, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid number %q at line %d", token.Value, token.Line)
		}
		return NewLiteralNode(val, token.Line), nil

	case TOKEN_NAME:
		p.tokenIndex++

		switch token.Value {
		case "true", "TRUE":
			return NewLiteralNode(true, token.Line), nil
		case "false", "FALSE":
			return NewLiteralNode(false, token.Line), nil
		case "null", "NULL", "nil", "none", "NONE":
			return NewLiteralNode(nil, token.Line), nil
		}

		// Function call
		if p.isPunct("(") {
			args, err := p.parseArguments("function arguments", token.Line)
			if err != nil {
				return nil, err
			}
			if args, err = p.bindCall("function", token.Value, args, token.Line); err != nil {
				return nil, err
			}
			// attribute(obj, name) is obj.name, as Twig's GetAttrExpression:
			// is defined, ?? and strict variables treat it the same
			if token.Value == "attribute" && len(args) == 2 {
				return NewGetAttrNode(args[0], args[1], token.Line), nil
			}
			fn := NewFunctionNode(token.Value, args, token.Line)
			fn.moduleExpr = nil
			return fn, nil
		}

		return NewVariableNode(token.Value, token.Line), nil

	case TOKEN_PUNCTUATION:
		switch token.Value {
		case "[":
			return p.parseArrayExpression()
		case "{":
			return p.parseMapExpression()
		case "(":
			p.tokenIndex++
			expr, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")", "to close parenthesis", token.Line); err != nil {
				return nil, err
			}
			return expr, nil
		}
	}

	return nil, fmt.Errorf("unexpected %s in expression at line %d", p.describeToken(), token.Line)
}

// assignable is an error for a name a tag or an arrow function cannot
// assign a value to, as Twig: one that is a literal
func assignable(name string, line int) error {
	switch strings.ToLower(name) {
	case "true", "false", "none", "null":
		return fmt.Errorf("you cannot assign a value to %q at line %d", name, line)
	}
	return nil
}

// arrowParams looks for the parameters of an arrow function, x => or
// (x, y) =>, at the current token. It returns them and the index of the
// "=>" token, or 0 when there is no arrow function here.
func (p *Parser) arrowParams() ([]string, int) {
	i := p.tokenIndex
	if p.tokens[i].Type == TOKEN_NAME {
		if i+1 < len(p.tokens) && p.tokens[i+1].Type == TOKEN_OPERATOR && p.tokens[i+1].Value == "=>" {
			return []string{p.tokens[i].Value}, i + 1
		}
		return nil, 0
	}
	if !p.isPunct("(") {
		return nil, 0
	}
	for i++; i+1 < len(p.tokens) && p.tokens[i].Type == TOKEN_NAME; i += 2 {
		next := p.tokens[i+1]
		if next.Type != TOKEN_PUNCTUATION || (next.Value != "," && next.Value != ")") {
			return nil, 0
		}
		if next.Value == ")" {
			if i+2 >= len(p.tokens) || p.tokens[i+2].Type != TOKEN_OPERATOR || p.tokens[i+2].Value != "=>" {
				return nil, 0
			}
			var params []string
			for j := p.tokenIndex + 1; j <= i; j += 2 {
				params = append(params, p.tokens[j].Value)
			}
			return params, i + 2
		}
	}
	return nil, 0
}

// parsePostfix parses attribute access, method calls, subscripts and
// filters that follow an expression
func (p *Parser) parsePostfix(node Node) (Node, error) {
	// A ?. makes its attribute chain null when its object is null: the
	// chain ends at a filter or at the end of the postfix expression
	nullSafe := false
	endChain := func() {
		if nullSafe {
			node = &nullSafeNode{ExpressionNode{line: node.Line()}, node}
			nullSafe = false
		}
	}
	for p.tokenIndex < len(p.tokens) && (p.tokens[p.tokenIndex].Type == TOKEN_PUNCTUATION || p.isOperatorToken("?.")) {
		token := p.tokens[p.tokenIndex]

		switch token.Value {
		case ".", "?.":
			if lit, ok := node.(*LiteralNode); ok {
				switch lit.value.(type) {
				case int, float64:
					return nil, fmt.Errorf("a number has no attributes at line %d", token.Line)
				}
			}
			if token.Value == "?." {
				node = &nullCheckNode{ExpressionNode{line: token.Line}, node}
				nullSafe = true
			}
			p.tokenIndex++
			if p.tokenIndex < len(p.tokens) && p.tokens[p.tokenIndex].Type == TOKEN_NUMBER {
				// arr.1 (and arr.1.2, which the tokenizer reads as one number)
				num := p.tokens[p.tokenIndex]
				p.tokenIndex++
				for _, part := range strings.Split(num.Value, ".") {
					node = NewGetAttrNode(node, NewLiteralNode(part, num.Line), token.Line)
				}
				continue
			}
			if p.isPunct("(") {
				// obj.(expr) and obj.(expr)(args): a dynamic attribute
				p.tokenIndex++
				name, err := p.parseExpression()
				if err != nil {
					return nil, err
				}
				if err := p.expectPunct(")", "after dynamic attribute", token.Line); err != nil {
					return nil, err
				}
				if p.isPunct("(") {
					args, err := p.parseArguments("method arguments", token.Line)
					if err != nil {
						return nil, err
					}
					fn := NewFunctionNode("", args, token.Line)
					fn.moduleExpr = node
					fn.nameExpr = name
					node = fn
				} else {
					node = NewGetAttrNode(node, name, token.Line)
				}
				continue
			}
			if p.tokenIndex >= len(p.tokens) || p.tokens[p.tokenIndex].Type != TOKEN_NAME {
				return nil, fmt.Errorf("expected attribute name at line %d, found %s", token.Line, p.describeToken())
			}
			attr := p.tokens[p.tokenIndex]
			p.tokenIndex++

			if p.isPunct("(") {
				// Method call like module.method()
				args, err := p.parseArguments("method arguments", token.Line)
				if err != nil {
					return nil, err
				}
				fn := NewFunctionNode(attr.Value, args, token.Line)
				fn.moduleExpr = node
				node = fn
			} else {
				node = NewGetAttrNode(node, NewLiteralNode(attr.Value, attr.Line), token.Line)
			}

		case "[":
			p.tokenIndex++

			// x[a:b] is x|slice(a, b), with b a length as in Twig
			var start Node
			if !p.isPunct(":") {
				index, err := p.parseExpression()
				if err != nil {
					return nil, err
				}
				if !p.isPunct(":") {
					if err := p.expectPunct("]", "after array index", token.Line); err != nil {
						return nil, err
					}
					node = NewGetItemNode(node, index, token.Line)
					continue
				}
				start = index
			}
			p.tokenIndex++ // Skip ":"

			if start == nil {
				start = NewLiteralNode(0, token.Line)
			}
			args := []Node{start}
			if !p.isPunct("]") {
				length, err := p.parseExpression()
				if err != nil {
					return nil, err
				}
				args = append(args, length)
			}
			if err := p.expectPunct("]", "after slice", token.Line); err != nil {
				return nil, err
			}
			endChain()
			node = NewFilterNode(node, "slice", args, token.Line)

		case "|":
			endChain()
			p.tokenIndex++
			if p.tokenIndex >= len(p.tokens) || p.tokens[p.tokenIndex].Type != TOKEN_NAME {
				return nil, fmt.Errorf("expected filter name at line %d, found %s", token.Line, p.describeToken())
			}
			filterName := p.tokens[p.tokenIndex].Value
			p.tokenIndex++

			var args []Node
			if p.isPunct("(") {
				var err error
				args, err = p.parseArguments("filter arguments", token.Line)
				if err != nil {
					return nil, err
				}
			}
			args, err := p.bindCall("filter", filterName, args, token.Line)
			if err != nil {
				return nil, err
			}
			node = NewFilterNode(node, filterName, args, token.Line)

		default:
			endChain()
			return node, nil
		}
	}
	endChain()

	return node, nil
}

// parseArguments parses a parenthesized, comma separated argument list
func (p *Parser) parseArguments(what string, line int) ([]Node, error) {
	p.tokenIndex++ // Skip "("

	var args []Node
	named := false
	for !p.isPunct(")") {
		arg, err := p.parseArgument()
		if err != nil {
			return nil, err
		}
		if _, ok := arg.(*NamedArgNode); ok {
			named = true
		} else if named {
			return nil, fmt.Errorf("a positional argument follows a named one in %s at line %d", what, line)
		}
		args = append(args, arg)

		if !p.isPunct(",") {
			break
		}
		p.tokenIndex++
	}

	if err := p.expectPunct(")", "after "+what, line); err != nil {
		return nil, err
	}
	return args, nil
}

// parseArgument parses an argument of a call, an expression, a named
// argument, name=value or name: value, or a spread argument, ...value
func (p *Parser) parseArgument() (Node, error) {
	if p.isOperatorToken("...") {
		line := p.tokens[p.tokenIndex].Line
		p.tokenIndex++
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &SpreadArgNode{ExpressionNode: ExpressionNode{line: line}, value: value}, nil
	}
	if p.tokenIndex+1 < len(p.tokens) && p.tokens[p.tokenIndex].Type == TOKEN_NAME {
		next := p.tokens[p.tokenIndex+1]
		if next.Type == TOKEN_OPERATOR && next.Value == "=" || next.Type == TOKEN_PUNCTUATION && next.Value == ":" {
			name := p.tokens[p.tokenIndex]
			p.tokenIndex += 2
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			return &NamedArgNode{
				ExpressionNode: ExpressionNode{line: name.Line},
				name:           name.Value,
				value:          value,
			}, nil
		}
	}
	return p.parseExpression()
}

// Parse array expression [item1, item2, ...]
func (p *Parser) parseArrayExpression() (Node, error) {
	start := p.tokenIndex
	line := p.tokens[p.tokenIndex].Line
	p.tokenIndex++ // Skip "["

	var items []Node
	empty := false
	for !p.isPunct("]") {
		if p.isOperatorToken("...") {
			// Parsed again from the start, so that items does not escape
			// here and its growth stays cheap
			p.tokenIndex = start + 1
			return p.parseArraySpread(line)
		}
		if p.isPunct(",") {
			// An empty item, as in [a, , b] = value
			items = append(items, nil)
			empty = true
			p.tokenIndex++
			continue
		}
		item, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		items = append(items, item)

		if !p.isPunct(",") {
			break
		}
		p.tokenIndex++
	}

	if err := p.expectPunct("]", "after array items", line); err != nil {
		return nil, err
	}
	if empty && !p.isOperatorToken("=") {
		return nil, fmt.Errorf("empty array elements are only allowed in destructuring assignments at line %d", line)
	}

	return NewArrayNode(items, line), nil
}

// parseArraySpread parses the items of an array literal with a ...value
func (p *Parser) parseArraySpread(line int) (Node, error) {
	var spread Node // The items before the last ...value, joined
	var items []Node
	for !p.isPunct("]") {
		if p.isOperatorToken("...") {
			p.tokenIndex++
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			spread = joinSpread(spread, NewArrayNode(items, line), len(items) > 0, value, line)
			items = nil
		} else {
			item, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}

		if !p.isPunct(",") {
			break
		}
		p.tokenIndex++
	}

	if err := p.expectPunct("]", "after array items", line); err != nil {
		return nil, err
	}

	return joinSpread(spread, NewArrayNode(items, line), len(items) > 0, nil, line), nil
}

// parseFlush parses {% flush %}, which takes no arguments
func (p *Parser) parseFlush(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line
	if err := parser.expectBlockEnd("flush", line); err != nil {
		return nil, err
	}
	return NewTextNode("", line), nil
}

// parseDeprecated parses {% deprecated message package='x' version='1' %}.
// The deprecation is not reported, but as in Twig the message is evaluated.
func (p *Parser) parseDeprecated(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line
	message, err := parser.parseExpression()
	if err != nil {
		return nil, err
	}
	for parser.tokenIndex < len(parser.tokens) && parser.tokens[parser.tokenIndex].Type == TOKEN_NAME {
		option := parser.tokens[parser.tokenIndex].Value
		if option != "package" && option != "version" {
			return nil, fmt.Errorf("unknown %q option of deprecated at line %d", option, line)
		}
		parser.tokenIndex++
		if !parser.isOperatorToken("=") {
			return nil, fmt.Errorf("expected '=' after %s at line %d, found %s", option, line, parser.describeToken())
		}
		parser.tokenIndex++
		if _, err := parser.parseExpression(); err != nil {
			return nil, err
		}
	}
	if err := parser.expectBlockEnd("deprecated", line); err != nil {
		return nil, err
	}
	return NewDoNode(message, line), nil
}

// parseTypes parses {% types {name: 'type', optional?: 'type'} %}, for
// static analysis only: the braces are optional and a type is a string
func (p *Parser) parseTypes(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line
	enclosed := parser.isPunct("{")
	if enclosed {
		parser.tokenIndex++
	}
	for first := true; !parser.isPunct("}") && !parser.atBlockEnd(); first = false {
		if !first {
			if err := parser.expectPunct(",", "between types", line); err != nil {
				return nil, err
			}
			if parser.isPunct("}") || parser.atBlockEnd() {
				break
			}
		}
		if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
			return nil, fmt.Errorf("expected a variable name in types at line %d, found %s", line, parser.describeToken())
		}
		parser.tokenIndex++
		if parser.isOperatorToken("?:") {
			parser.tokenIndex++
		} else {
			if parser.isOperatorToken("?") {
				parser.tokenIndex++
			}
			if err := parser.expectPunct(":", "after a variable name in types", line); err != nil {
				return nil, err
			}
		}
		if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_STRING {
			return nil, fmt.Errorf("expected a type string in types at line %d, found %s", line, parser.describeToken())
		}
		parser.tokenIndex++
	}
	if enclosed {
		if err := parser.expectPunct("}", "closing types", line); err != nil {
			return nil, err
		}
	}
	if err := parser.expectBlockEnd("types", line); err != nil {
		return nil, err
	}
	return NewTextNode("", line), nil
}

// atBlockEnd reports whether the current token is the %} ending a tag
func (p *Parser) atBlockEnd() bool {
	return p.tokenIndex < len(p.tokens) && isBlockEndToken(p.tokens[p.tokenIndex].Type)
}

// joinSpread joins the literal items before a ...value in an array or hash
// literal, then value (when not nil), to what is joined so far (nil at the
// start). The "..." binary operator, which templates cannot write, adds the
// items of its right side to its left side, a fresh list or hash.
func joinSpread(joined, literal Node, hasItems bool, value Node, line int) Node {
	switch {
	case joined == nil:
		joined = literal
	case hasItems:
		joined = NewBinaryNode("...", joined, literal, line)
	}
	if value != nil {
		joined = NewBinaryNode("...", joined, value, line)
	}
	return joined
}

// parseMapExpression parses a hash/map literal expression, like {'key': value}.
// A bare name as key is a string, as in Twig: {key: value}.
func (p *Parser) parseMapExpression() (Node, error) {
	line := p.tokens[p.tokenIndex].Line
	p.tokenIndex++ // Skip "{"

	var spread Node // The items before the last ...value, joined
	var items []hashItem
	for !p.isPunct("}") {
		if p.isOperatorToken("...") {
			p.tokenIndex++
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			spread = joinSpread(spread, NewHashNode(items, line), len(items) > 0, value, line)
			items = nil
			if !p.isPunct(",") {
				break
			}
			p.tokenIndex++
			continue
		}

		// The shorthand {a, b} is {a: a, b: b}
		if p.tokenIndex+1 < len(p.tokens) &&
			p.tokens[p.tokenIndex].Type == TOKEN_NAME &&
			p.tokens[p.tokenIndex+1].Type == TOKEN_PUNCTUATION &&
			(p.tokens[p.tokenIndex+1].Value == "," || p.tokens[p.tokenIndex+1].Value == "}") {
			name := p.tokens[p.tokenIndex]
			items = append(items, hashItem{NewLiteralNode(name.Value, name.Line), NewVariableNode(name.Value, name.Line)})
			p.tokenIndex++
			if !p.isPunct(",") {
				break
			}
			p.tokenIndex++
			continue
		}

		var key Node
		if p.tokenIndex+1 < len(p.tokens) &&
			p.tokens[p.tokenIndex].Type == TOKEN_NAME &&
			p.tokens[p.tokenIndex+1].Type == TOKEN_PUNCTUATION &&
			p.tokens[p.tokenIndex+1].Value == ":" {
			key = NewLiteralNode(p.tokens[p.tokenIndex].Value, p.tokens[p.tokenIndex].Line)
			p.tokenIndex++
		} else {
			// As Twig, a key is a name, a string, a number or an expression
			// in parentheses: {1 + 1: 2} is an error
			var err error
			switch tok := p.tokens[p.tokenIndex]; {
			case tok.Type == TOKEN_STRING || tok.Type == TOKEN_NUMBER:
				key, err = p.parsePrimary()
			case p.isPunct("("):
				key, err = p.parseExpression()
			default:
				err = fmt.Errorf("a hash key must be a quoted string, a number, a name, or an expression enclosed in parentheses at line %d, found %s", tok.Line, p.describeToken())
			}
			if err != nil {
				return nil, err
			}
		}

		if err := p.expectPunct(":", "after hash key", line); err != nil {
			return nil, err
		}

		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		items = append(items, hashItem{key, value})

		if !p.isPunct(",") {
			break
		}
		p.tokenIndex++
	}

	if err := p.expectPunct("}", "after hash items", line); err != nil {
		return nil, err
	}

	if spread != nil {
		return joinSpread(spread, NewHashNode(items, line), len(items) > 0, nil, line), nil
	}
	return NewHashNode(items, line), nil
}

// parseSpaceless parses a spaceless block
func (p *Parser) parseSpaceless(parser *Parser) (Node, error) {
	// Get the line number of the spaceless token
	spacelessLine := parser.tokens[parser.tokenIndex-2].Line

	// Expect the block end token
	if parser.tokenIndex >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END_TRIM) {
		return nil, fmt.Errorf("expected block end token after spaceless at line %d", spacelessLine)
	}
	parser.tokenIndex++

	// Parse the spaceless body
	spacelessBody, err := parser.parseOuterTemplate()
	if err != nil {
		return nil, err
	}

	// Expect endspaceless tag
	if parser.tokenIndex >= len(parser.tokens) || !isBlockStartToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expected endspaceless tag at line %d", spacelessLine)
	}
	parser.tokenIndex++

	// Expect the endspaceless token
	if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex].Value != "endspaceless" {
		return nil, fmt.Errorf("expected endspaceless token at line %d", parser.tokens[parser.tokenIndex].Line)
	}
	parser.tokenIndex++

	// Expect the block end token
	if parser.tokenIndex >= len(parser.tokens) ||
		(parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END &&
			parser.tokens[parser.tokenIndex].Type != TOKEN_BLOCK_END_TRIM) {
		return nil, fmt.Errorf("expected block end token after endspaceless at line %d", parser.tokens[parser.tokenIndex].Line)
	}
	parser.tokenIndex++

	// Create and return the spaceless node
	return NewSpacelessNode(spacelessBody, spacelessLine), nil
}

// HtmlPreservingTokenize tokenizes the parser's source and returns a copy
// of the tokens
func (p *Parser) HtmlPreservingTokenize() ([]Token, error) {
	tokenizer := GetTokenizer(p.source, 0)
	defer ReleaseTokenizer(tokenizer)
	tokens, err := tokenizer.TokenizeHtmlPreserving()
	return append([]Token(nil), tokens...), err
}

// SetSource sets the source for parsing - used for testing
func (p *Parser) SetSource(source string) {
	p.source = source
}
