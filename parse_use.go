package twig

import (
	"fmt"
	"io"
)

// UseNode is {% use 'x' [with a as b, ...] %}: the blocks of template x are
// this template's too, under their own names or the aliases, unless it
// defines them itself; then parent() in its own block renders x's
// (horizontal reuse, as Twig's use)
type UseNode struct {
	template Node
	aliases  map[string]string // A block's name in x → its name here
	line     int
}

func (n *UseNode) Type() NodeType {
	return NodeUse
}

func (n *UseNode) Line() int {
	return n.line
}

// Render prints nothing: the root registers the used blocks
func (n *UseNode) Render(w io.Writer, ctx *RenderContext) error {
	return nil
}

// maxUseDepth bounds templates using templates, so one using itself fails
const maxUseDepth = 16

// usedBlocks adds to blocks those of the templates n, the root of template
// from, uses: each its definitions, nearest first, for parent(). A later
// use replaces an earlier one's blocks.
func (n *RootNode) usedBlocks(ctx *RenderContext, from *Template, blocks map[string][]blockDef, depth int) error {
	n.templateBlocks() // Collects n.uses
	for _, use := range n.uses {
		if depth >= maxUseDepth {
			return fmt.Errorf("use is nested too deeply at line %d", use.line)
		}
		name, err := ctx.EvaluateExpression(use.template)
		if err != nil {
			return err
		}
		if ctx.engine == nil {
			return fmt.Errorf("no template engine available to load used template: %v", name)
		}
		template, err := ctx.loadRelative(from, ctx.ToString(name))
		if err != nil {
			return err
		}
		root, ok := template.nodes.(*RootNode)
		if !ok {
			continue
		}

		// Its own blocks come before those it uses
		used := make(map[string][]blockDef)
		if err := root.usedBlocks(ctx, template, used, depth+1); err != nil {
			return err
		}
		for block, body := range root.templateBlocks() {
			used[block] = append([]blockDef{{body, template}}, used[block]...)
		}

		for block, alias := range use.aliases {
			def, ok := used[block]
			if !ok {
				return fmt.Errorf("block %q is not defined in used template %q at line %d", block, ctx.ToString(name), use.line)
			}
			// As Twig: set the alias, then unset the block, so that
			// "with foo" (foo as foo) leaves foo out
			used[alias] = def
			delete(used, block)
		}
		for block, def := range used {
			blocks[block] = def
		}
	}
	return nil
}

func (p *Parser) parseUse(parser *Parser) (Node, error) {
	line := parser.tokens[parser.tokenIndex-2].Line

	template, err := parser.parseExpression()
	if err != nil {
		return nil, err
	}
	node := &UseNode{template: template, line: line}

	if parser.isName("with") {
		parser.tokenIndex++
		node.aliases = make(map[string]string)
		for {
			// block, or block as alias, as Twig
			if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
				return nil, fmt.Errorf("expected a block name in use at line %d, found %s", line, parser.describeToken())
			}
			block := parser.tokens[parser.tokenIndex].Value
			parser.tokenIndex++
			alias := block
			if parser.isName("as") {
				parser.tokenIndex++
				if parser.tokenIndex >= len(parser.tokens) || parser.tokens[parser.tokenIndex].Type != TOKEN_NAME {
					return nil, fmt.Errorf("expected an alias after 'as' in use at line %d, found %s", line, parser.describeToken())
				}
				alias = parser.tokens[parser.tokenIndex].Value
				parser.tokenIndex++
			}
			node.aliases[block] = alias
			if !parser.isPunct(",") {
				break
			}
			parser.tokenIndex++
		}
	}

	if err := parser.expectBlockEnd("use", line); err != nil {
		return nil, err
	}
	parser.uses = append(parser.uses, node)
	return node, nil
}

// takeTopLevelUses takes the use tags among the top-level nodes of a
// template (or an embed) off the parsed ones. Once the template is parsed,
// any left were elsewhere, where Twig does not allow use.
func (p *Parser) takeTopLevelUses(nodes []Node) {
	for _, node := range nodes {
		for i, use := range p.uses {
			if node == Node(use) {
				p.uses = append(p.uses[:i], p.uses[i+1:]...)
				break
			}
		}
	}
}
