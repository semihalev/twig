package twig

import (
	"fmt"
	"io"
	"maps"
)

// GuardNode is the condition of a guard tag: whether the function, filter
// or test name exists
type GuardNode struct {
	ExpressionNode
	kind, name string
}

// Render reports an error: a guard condition cannot be printed
func (n *GuardNode) Render(w io.Writer, ctx *RenderContext) error {
	return fmt.Errorf("a guard condition cannot be printed at line %d", n.line)
}

// exists reports whether the guarded callable exists in env
func (n *GuardNode) exists(env *Environment) bool {
	var ok bool
	switch n.kind {
	case "function":
		if env != nil {
			_, ok = env.functions[n.name]
			ok = ok || hasDynamic(env.dynamicFunctions, n.name)
		}
		switch n.name {
		case "parent", "include", "include_only", "block", "source", "template_from_string":
			ok = true
		}
	case "filter":
		if env != nil {
			_, ok = env.filters[n.name]
			ok = ok || hasDynamic(env.dynamicFilters, n.name)
		}
	case "test":
		if env != nil {
			_, ok = env.tests[n.name]
			ok = ok || hasDynamic(env.dynamicTests, n.name)
		}
		ok = ok || n.name == "defined"
	}
	return ok
}

// parseGuard parses {% guard function|filter|test name %}...{% else %}...
// {% endguard %}: the body renders when the callable exists, the else body
// when it does not, as in Twig
func (p *Parser) parseGuard(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line

	if parser.tokenIndex+1 >= len(parser.tokens) ||
		parser.tokens[parser.tokenIndex].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME {
		return nil, fmt.Errorf("expected a type and a name after guard at line %d", line)
	}
	kind := parser.tokens[parser.tokenIndex].Value
	if kind != "function" && kind != "filter" && kind != "test" {
		return nil, fmt.Errorf("guard type must be function, filter or test, not %q at line %d", kind, line)
	}
	name := parser.tokens[parser.tokenIndex+1].Value
	parser.tokenIndex += 2
	// Two word tests: same as, divisible by
	if kind == "test" && parser.tokenIndex < len(parser.tokens) &&
		parser.tokens[parser.tokenIndex].Type == TOKEN_NAME {
		name += " " + parser.tokens[parser.tokenIndex].Value
		parser.tokenIndex++
	}
	if err := parser.expectBlockEnd("guard", line); err != nil {
		return nil, err
	}

	// With an environment the guard is decided now, as Twig: the discarded
	// branch is parsed for its syntax only, and the blocks it defines do not
	// count
	condition := &GuardNode{ExpressionNode: ExpressionNode{line: line}, kind: kind, name: name}
	exists := parser.env == nil || condition.exists(parser.env)
	body, err := parser.parseGuardBranch(exists)
	if err != nil {
		return nil, err
	}

	var elseBody []Node
	tag, err := parser.endTagName(line)
	if err != nil {
		return nil, err
	}
	if tag == "else" {
		if err := parser.expectBlockEnd("else", line); err != nil {
			return nil, err
		}
		if elseBody, err = parser.parseGuardBranch(parser.env == nil || !exists); err != nil {
			return nil, err
		}
		if tag, err = parser.endTagName(line); err != nil {
			return nil, err
		}
	}
	if tag != "endguard" {
		return nil, fmt.Errorf("expected else or endguard, got %s at line %d", tag, line)
	}
	if err := parser.expectBlockEnd("endguard", line); err != nil {
		return nil, err
	}

	if parser.env != nil {
		if !exists {
			body = elseBody
		}
		return NewIfNode([]Node{NewLiteralNode(true, line)}, [][]Node{body}, nil, line), nil
	}
	return NewIfNode([]Node{condition}, [][]Node{body}, elseBody, line), nil
}

// parseGuardBranch parses a branch of a guard; one not kept is checked for
// its syntax and dropped, with the blocks and macros it defines and the tags
// it uses
func (p *Parser) parseGuardBranch(keep bool) ([]Node, error) {
	if keep {
		return p.parseOuterTemplate()
	}
	blocks := maps.Clone(p.scope.blocks)
	extends := p.scope.extends
	tags, macros := len(p.tags), len(p.scope.macros)
	p.dropping++
	_, err := p.parseOuterTemplate()
	p.dropping--
	p.scope.blocks, p.scope.extends, p.tags = blocks, extends, p.tags[:tags]
	p.scope.macros = p.scope.macros[:macros]
	return nil, err
}

// endTagName reads the name of the tag that ended a body
func (p *Parser) endTagName(line int) (string, error) {
	if p.tokenIndex+1 >= len(p.tokens) || !isBlockStartToken(p.tokens[p.tokenIndex].Type) ||
		p.tokens[p.tokenIndex+1].Type != TOKEN_NAME {
		return "", fmt.Errorf("unclosed tag at line %d", line)
	}
	p.tokenIndex += 2
	return p.tokens[p.tokenIndex-1].Value, nil
}

// expectBlockEnd skips the %} ending the tag
func (p *Parser) expectBlockEnd(tag string, line int) error {
	if p.tokenIndex >= len(p.tokens) || !isBlockEndToken(p.tokens[p.tokenIndex].Type) {
		return fmt.Errorf("expected block end after %s at line %d", tag, line)
	}
	p.tokenIndex++
	return nil
}
