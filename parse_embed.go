package twig

import (
	"errors"
	"fmt"
	"io"
)

// EmbedNode is {% embed 'x' [ignore missing] [with vars] [only] %} with
// block overrides, up to {% endembed %}. It renders like an include of an
// anonymous template that extends 'x' with those blocks.
type EmbedNode struct {
	template      Node
	root          *RootNode // {% extends template %} and the body's blocks
	vars          Node      // A mapping, or nil
	ignoreMissing bool
	only          bool
	line          int
}

func (n *EmbedNode) Type() NodeType {
	return NodeEmbed
}

func (n *EmbedNode) Line() int {
	return n.line
}

// Render renders the embedded template with the embed's blocks. The outer
// template's blocks are not visible to it, so they cannot override them.
func (n *EmbedNode) Render(w io.Writer, ctx *RenderContext) error {
	if n.ignoreMissing {
		name, err := ctx.EvaluateExpression(n.template)
		if err != nil {
			return err
		}
		if ctx.engine == nil {
			return fmt.Errorf("no template engine available to load embedded template: %v", name)
		}
		if _, err := ctx.loadTemplate(name); err != nil {
			if errors.Is(err, ErrTemplateNotFound) {
				return nil
			}
			return err
		}
	}

	var vars interface{}
	if n.vars != nil {
		var err error
		if vars, err = ctx.EvaluateExpression(n.vars); err != nil {
			return err
		}
	}

	embedCtx := ctx.Clone()
	defer embedCtx.Release()
	clear(embedCtx.blocks)
	if n.only {
		embedCtx.parent = nil
	}

	if vars != nil {
		isMap, err := eachItem(vars, func(key, val interface{}) (bool, error) {
			embedCtx.SetVariable(fmt.Sprint(key), val)
			return true, nil
		})
		if err == nil && !isMap {
			err = fmt.Errorf("variables passed to embed must be a mapping at line %d", n.line)
		}
		if err != nil {
			return err
		}
	}

	return n.root.Render(w, embedCtx)
}

func (p *Parser) parseEmbed(parser *Parser) (Node, error) {
	embedLine := parser.tokens[parser.tokenIndex-2].Line

	template, err := parser.parseExpression()
	if err != nil {
		return nil, err
	}
	node := &EmbedNode{template: template, line: embedLine}

	// Options, in Twig's order: ignore missing, with vars, only
	if parser.isName("ignore") {
		parser.tokenIndex++
		if !parser.isName("missing") {
			return nil, fmt.Errorf("expected 'missing' after 'ignore' at line %d, found %s", embedLine, parser.describeToken())
		}
		parser.tokenIndex++
		node.ignoreMissing = true
	}
	if parser.isName("with") {
		parser.tokenIndex++
		if node.vars, err = parser.parseExpression(); err != nil {
			return nil, err
		}
	}
	if parser.isName("only") {
		parser.tokenIndex++
		node.only = true
	}
	if parser.tokenIndex >= len(parser.tokens) || !isBlockEndToken(parser.tokens[parser.tokenIndex].Type) {
		return nil, fmt.Errorf("expected block end token after embed at line %d, found %s", embedLine, parser.describeToken())
	}
	parser.tokenIndex++

	// The body holds block overrides; as in a child template, nothing
	// outside them is rendered. It is a template of its own that extends
	// the embedded one.
	outer := parser.scope
	parser.scope = templateScope{extends: true}
	body, err := parser.parseOuterTemplate()
	parser.scope = outer
	if err != nil {
		return nil, err
	}
	if parser.tokenIndex+2 >= len(parser.tokens) ||
		!isBlockStartToken(parser.tokens[parser.tokenIndex].Type) ||
		parser.tokens[parser.tokenIndex+1].Type != TOKEN_NAME ||
		parser.tokens[parser.tokenIndex+1].Value != "endembed" ||
		!isBlockEndToken(parser.tokens[parser.tokenIndex+2].Type) {
		return nil, fmt.Errorf("missing endembed tag for embed at line %d", embedLine)
	}
	parser.tokenIndex += 3
	parser.takeTopLevelUses(body)

	children := append([]Node{NewExtendsNode(template, embedLine)}, body...)
	node.root = NewRootNode(children, embedLine)
	return node, nil
}

// isName reports whether the current token is the name value
func (p *Parser) isName(value string) bool {
	return p.tokenIndex < len(p.tokens) &&
		p.tokens[p.tokenIndex].Type == TOKEN_NAME &&
		p.tokens[p.tokenIndex].Value == value
}
