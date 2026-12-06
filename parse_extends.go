package twig

import (
	"fmt"
	"strings"
)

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

// checkChildBody checks the body of a template that extends another, as
// Twig's CorrectnessNodeVisitor: outside its blocks it outputs nothing, and
// no block is under an if, for, with or autoescape tag
func checkChildBody(nodes []Node) error {
	for _, n := range nodes {
		if !emptyOutput(n) {
			return fmt.Errorf("a template that extends another one cannot include content outside Twig blocks; did you forget to put the content inside a {%% block %%} tag? at line %d", n.Line())
		}
	}
	return checkBlockNesting(nodes, "", 0)
}

// ctypeSpace is the blank of Twig's TextNode::isBlank, PHP's ctype_space
const ctypeSpace = " \t\n\r\v\f"

// emptyOutput reports whether a node outputs nothing or only blank text
func emptyOutput(n Node) bool {
	switch n := n.(type) {
	case *TextNode:
		// A file saved with a UTF-8 BOM may have it before {% extends %}
		return strings.Trim(strings.TrimPrefix(n.content, "\xEF\xBB\xBF"), ctypeSpace) == ""
	case *VerbatimNode:
		return strings.Trim(n.content, ctypeSpace) == ""
	case *PrintNode, *IncludeNode, *EmbedNode, *ApplyNode, *SpacelessNode:
		return false
	case *IfNode:
		for _, body := range n.bodies {
			if !allEmptyOutput(body) {
				return false
			}
		}
		return allEmptyOutput(n.elseBranch)
	case *ForNode:
		return allEmptyOutput(n.body) && allEmptyOutput(n.elseBranch)
	case *WithNode:
		return allEmptyOutput(n.body)
	case *AutoescapeNode:
		return allEmptyOutput(n.body)
	}
	// A block, a capture, a macro and the tags that output nothing
	return true
}

func allEmptyOutput(nodes []Node) bool {
	for _, n := range nodes {
		if !emptyOutput(n) {
			return false
		}
	}
	return true
}

// checkBlockNesting reports a block under the tag tag (at line tagLine),
// which defines it for the whole template whatever the tag
func checkBlockNesting(nodes []Node, tag string, tagLine int) error {
	for _, n := range nodes {
		var err error
		switch n := n.(type) {
		case *BlockNode:
			if tag != "" {
				return fmt.Errorf(`a "block" tag cannot be under a "%s" tag (line %d) at line %d`, tag, tagLine, n.line)
			}
		case *IfNode:
			for _, body := range n.bodies {
				if err = checkBlockNesting(body, "if", n.line); err != nil {
					return err
				}
			}
			err = checkBlockNesting(n.elseBranch, "if", n.line)
		case *ForNode:
			if err = checkBlockNesting(n.body, "for", n.line); err == nil {
				err = checkBlockNesting(n.elseBranch, "for", n.line)
			}
		case *WithNode:
			err = checkBlockNesting(n.body, "with", n.line)
		case *AutoescapeNode:
			err = checkBlockNesting(n.body, "autoescape", n.line)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
