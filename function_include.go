package twig

import (
	"errors"
	"fmt"
)

// callIncludeFunction renders a template, as Twig's
// include(template, variables = {}, with_context = true,
// ignore_missing = false, sandboxed = false)
func (ctx *RenderContext) callIncludeFunction(args []interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("include function requires a template name")
	}
	if ctx.engine == nil {
		return nil, errors.New("no template engine available to include a template")
	}
	withContext := len(args) < 3 || toBool(args[2])
	ignoreMissing := len(args) > 3 && toBool(args[3])
	sandboxed := len(args) > 4 && toBool(args[4])

	template, err := ctx.engine.loadRelative(ctx.lastLoadedTemplate, ctx.ToString(args[0]))
	if err != nil {
		if ignoreMissing && errors.Is(err, ErrTemplateNotFound) {
			return SafeString(""), nil
		}
		return nil, err
	}

	var includeCtx *RenderContext
	if withContext && !sandboxed {
		includeCtx = ctx.Clone()
	} else {
		var vars map[string]interface{}
		if withContext {
			vars = ctx.Variables()
		}
		includeCtx = NewRenderContext(ctx.env, vars, ctx.engine)
		includeCtx.sandboxed = ctx.sandboxed
	}
	defer includeCtx.Release()
	includeCtx.lastLoadedTemplate = template

	if sandboxed {
		if ctx.env.securityPolicy == nil {
			return nil, errors.New("cannot use sandboxed include without a security policy")
		}
		includeCtx.sandboxed = true
	}

	if len(args) > 1 && args[1] != nil {
		if _, err := eachItem(args[1], func(key, val interface{}) (bool, error) {
			includeCtx.SetVariable(ctx.ToString(key), val)
			return true, nil
		}); err != nil {
			return nil, fmt.Errorf("include function variables: %w", err)
		}
	}

	return renderToString(includeCtx, template.nodes)
}

// callBlockFunction renders a block, as Twig's block(name, template = null).
// Without a template, the block is the one the current template renders,
// with the blocks of templates extending it.
func (ctx *RenderContext) callBlockFunction(args []interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("block function requires a block name")
	}
	name := ctx.ToString(args[0])

	template := ctx.lastLoadedTemplate
	def, ok := ctx.blocks[name]
	content := def.body
	if ok && def.template != nil {
		template = def.template
	}
	inChain := ok // The block of this render: parent() in it works
	if len(args) > 1 && args[1] != nil {
		if ctx.engine == nil {
			return nil, errors.New("no template engine available to load a template")
		}
		var err error
		template, err = ctx.engine.loadRelative(ctx.lastLoadedTemplate, ctx.ToString(args[1]))
		if err != nil {
			return nil, err
		}
		ok, inChain = false, false
	}
	if !ok && template != nil {
		if root, isRoot := template.nodes.(*RootNode); isRoot {
			content, ok = root.templateBlocks()[name]
		}
	}
	if !ok {
		return nil, fmt.Errorf("block %q is not defined", name)
	}

	blockCtx := ctx.Clone()
	defer blockCtx.Release()
	blockCtx.lastLoadedTemplate = template
	blockCtx.currentBlock, blockCtx.blockLevel = "", 0
	if inChain {
		blockCtx.currentBlock = name
	}
	return renderToString(blockCtx, content...)
}

// renderToString renders nodes into a string that is already escaped
func renderToString(ctx *RenderContext, nodes ...Node) (interface{}, error) {
	buf := NewStringBuffer()
	defer buf.Release()
	for _, node := range nodes {
		if err := node.Render(buf, ctx); err != nil {
			return nil, err
		}
	}
	return SafeString(buf.String()), nil
}
