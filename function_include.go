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

	template, err := ctx.loadTemplate(args[0])
	if err != nil {
		if ignoreMissing && errors.Is(err, ErrTemplateNotFound) {
			return SafeString(""), nil
		}
		return nil, err
	}

	var includeCtx *RenderContext
	if withContext && !sandboxed {
		includeCtx = ctx.Clone()
		includeCtx.clearBlocks()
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
		if err := includeCtx.checkTags(template); err != nil {
			return nil, err
		}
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

// callSourceFunction returns the source of a template, as Twig's
// source(name, ignore_missing = false)
func (ctx *RenderContext) callSourceFunction(args []interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("source function requires a template name")
	}
	if ctx.engine == nil {
		return nil, errors.New("no template engine available to load a template")
	}
	template, err := ctx.loadTemplate(args[0])
	if err != nil {
		if len(args) > 1 && toBool(args[1]) && errors.Is(err, ErrTemplateNotFound) {
			return SafeString(""), nil
		}
		return nil, err
	}
	return SafeString(template.source), nil
}

// callTemplateFromString parses a template from a string, as Twig's
// template_from_string(template, name = null): include, extends and embed
// take it as a template
func (ctx *RenderContext) callTemplateFromString(args []interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("template_from_string function requires a template")
	}
	if ctx.engine == nil {
		return nil, errors.New("no template engine available to create a template")
	}
	source := ctx.ToString(args[0])
	name := "__string_template__"
	if len(args) > 1 && args[1] != nil {
		name = ctx.ToString(args[1])
	}
	nodes, err := (&Parser{env: ctx.engine.environment}).Parse(source)
	if err != nil {
		return nil, err
	}
	return &Template{name: name, source: source, nodes: nodes, env: ctx.engine.environment, engine: ctx.engine}, nil
}

// callBlockFunction renders a block, as Twig's block(name, template = null).
// Without a template, the block is the one the current template renders,
// with the blocks of templates extending it.
func (ctx *RenderContext) callBlockFunction(args []interface{}) (interface{}, error) {
	blockCtx := ctx.Clone()
	defer blockCtx.Release()
	name, content, template, inChain, ok, err := blockCtx.findBlock(args)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("block %q is not defined", name)
	}
	blockCtx.lastLoadedTemplate = template
	blockCtx.currentBlock, blockCtx.blockLevel = "", 0
	if inChain {
		blockCtx.currentBlock = name
	}
	return renderToString(blockCtx, content...)
}

// maxExtendsDepth bounds the chain registerBlockChain follows, so templates
// extending each other fail
const maxExtendsDepth = 64

// registerBlockChain sets ctx's blocks to those template renders: its own
// and those of the templates it extends, as RootNode.Render registers them
func (ctx *RenderContext) registerBlockChain(template *Template) error {
	clear(ctx.blocks)
	clear(ctx.parentBlocks)
	ctx.extending = true
	for depth := 0; ; depth++ {
		if depth >= maxExtendsDepth {
			return fmt.Errorf("extends is nested too deeply in template %q", template.name)
		}
		root, ok := template.nodes.(*RootNode)
		if !ok {
			return nil
		}
		ctx.lastLoadedTemplate = template
		if err := root.registerBlocks(ctx); err != nil {
			return err
		}
		ext := root.extendsNode()
		if ext == nil {
			return nil
		}
		parent, err := ctx.EvaluateExpression(ext.parent)
		if err != nil {
			return err
		}
		if template, err = ctx.loadTemplate(parent); err != nil {
			return err
		}
	}
}

// findBlock finds the block block(args...) renders: its name, body and
// template, whether it is in the chain of this render (parent() in it
// works), and whether it is defined. With a template, ctx's blocks become
// those the template renders, with the blocks of the templates it extends:
// parent() and block() in it work as in the template.
func (ctx *RenderContext) findBlock(args []interface{}) (name string, content []Node, template *Template, inChain, ok bool, err error) {
	if len(args) == 0 {
		return "", nil, nil, false, false, errors.New("block function requires a block name")
	}
	name = ctx.ToString(args[0])

	template = ctx.lastLoadedTemplate
	def, ok := ctx.blocks[name]
	content = def.body
	if ok && def.template != nil {
		template = def.template
	}
	inChain = ok
	if len(args) > 1 && args[1] != nil {
		if ctx.engine == nil {
			return name, nil, nil, false, false, errors.New("no template engine available to load a template")
		}
		template, err = ctx.loadTemplate(args[1])
		if err != nil {
			return name, nil, nil, false, false, err
		}
		if err := ctx.registerBlockChain(template); err != nil {
			return name, nil, nil, false, false, err
		}
		def, ok := ctx.blocks[name]
		return name, def.body, def.template, ok, ok, nil
	}
	if !ok && template != nil {
		if root, isRoot := template.nodes.(*RootNode); isRoot {
			content, ok = root.templateBlocks()[name]
		}
	}
	return name, content, template, inChain, ok, nil
}

// blockDefined reports whether the block of a block() call exists, for
// block('name'[, template]) is defined. A missing template is an error, as
// in Twig.
func (ctx *RenderContext) blockDefined(call *FunctionNode) (bool, error) {
	args, err := ctx.evaluateArgs(call.args, false)
	if err != nil {
		return false, err
	}
	if len(args) > 1 && args[1] != nil {
		// findBlock sets the blocks of the context it looks in
		ctx = ctx.Clone()
		defer ctx.Release()
	}
	_, _, _, _, ok, err := ctx.findBlock(args)
	return ok, err
}

// missingBlock reports whether node is a block() call whose block does not
// exist, or a constant() call whose constant does not: block('x') ?? 'd' is
// then d, as Twig's ?? tests it is defined
func (ctx *RenderContext) missingBlock(node Node) (bool, error) {
	call, ok := node.(*FunctionNode)
	if !ok || call.moduleExpr != nil {
		return false, nil
	}
	var defined bool
	var err error
	switch call.name {
	case "block":
		defined, err = ctx.blockDefined(call)
	case "constant":
		defined, err = ctx.constantDefined(call)
	default:
		return false, nil
	}
	return !defined, err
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
