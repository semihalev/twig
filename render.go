// Revert to backup file and use the content with our changes
package twig

import (
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// RenderContext holds the state during template rendering
type RenderContext struct {
	env                *Environment
	data               map[string]interface{} // Caller's variables, read only (never written to)
	context            map[string]interface{} // Variables set while rendering; shadow data
	blocks             map[string]blockDef
	parentBlocks       map[string][]blockDef // The definitions a block's rendered one overrides, nearest first
	macros             map[string]Node
	parent             *RenderContext
	engine             *Engine           // Reference to engine for loading templates
	extending          bool              // Whether this template extends another
	currentBlock       string            // Name of the block being rendered, "" outside blocks (for parent())
	blockLevel         int               // parentBlocks[currentBlock] index parent() renders
	sandboxed          bool              // Flag indicating if this context is sandboxed
	autoescape         string            // Escaping strategy for printed values, "" for none
	lastLoadedTemplate *Template         // The template that created this context (for resolving relative paths)
	loopDepth          int               // The for loops being rendered
	loopSet            []string          // Variables first set inside them, removed when their loop ends
	blockSaved         []savedVar        // Variables as they were before a block set them, restored when it ends
	blockMark          int               // blockSaved index where the block being rendered starts
	blockDepth         int               // The blocks being rendered
	imports            []Node            // A macro's template's top-level imports, not resolved yet
	modules            map[string]string // The variables import set: the template each names
	importsOf          *Template         // The template whose top-level imports are in effect
	lenient            int               // Evaluating the operand of ?? or default: strict variables do not fail
}

// strict reports whether a missing variable, attribute or item is an error
func (ctx *RenderContext) strict() bool {
	return ctx.env != nil && ctx.env.strictVars && ctx.lenient == 0
}

// evaluateKey evaluates the key of an attribute or item, which ?? and
// default do not make lenient, as in Twig: v[nope] ?? 'd' fails
func (ctx *RenderContext) evaluateKey(node Node) (interface{}, error) {
	lenient := ctx.lenient
	ctx.lenient = 0
	value, err := ctx.EvaluateExpression(node)
	ctx.lenient = lenient
	return value, err
}

// evaluateLenient evaluates node as the operand of ??: a missing variable,
// attribute or item is null even with strict variables
func (ctx *RenderContext) evaluateLenient(node Node) (interface{}, error) {
	ctx.lenient++
	value, err := ctx.EvaluateExpression(node)
	ctx.lenient--
	return value, err
}

// isVariableChain reports whether node is a variable or an attribute or item
// of one: Twig's ?? and default do not fail on it with strict variables
func isVariableChain(node Node) bool {
	switch node.(type) {
	case *VariableNode, *GetAttrNode, *GetItemNode, *nullSafeNode:
		return true
	}
	return false
}

// missingError is the strict variables error for reading what (an
// attribute, a key or a method) name of obj, which does not have it, as
// Twig's getAttribute
func (ctx *RenderContext) missingError(obj interface{}, name, what string, line int) error {
	verb := "access"
	if what == "a method" {
		verb = "invoke"
	}
	v := reflect.ValueOf(obj)
	if obj == nil || v.Kind() == reflect.Pointer && v.IsNil() {
		return fmt.Errorf("impossible to %s %s (%q) on a null variable at line %d", verb, what, name, line)
	}
	// A scalar is named as PHP's get_debug_type names it
	scalar := ""
	switch v.Kind() {
	case reflect.String:
		scalar = "string"
	case reflect.Bool:
		scalar = "bool"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		scalar = "int"
	case reflect.Float32, reflect.Float64:
		scalar = "float"
	}
	if scalar != "" {
		return fmt.Errorf("impossible to %s %s (%q) on a %s variable (%q) at line %d", verb, what, name, scalar, ctx.ToString(obj), line)
	}
	if _, ok := obj.(*Hash); !ok && v.Kind() != reflect.Map && v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return fmt.Errorf("%s %q does not exist on %T at line %d", what, name, obj, line)
	}
	if what == "a method" {
		return fmt.Errorf("impossible to invoke a method (%q) on a sequence/mapping at line %d", name, line)
	}
	keys, _ := (&CoreExtension{}).filterKeys(obj)
	if n, _ := length(keys); n == 0 {
		return fmt.Errorf("key %q does not exist as the sequence/mapping is empty at line %d", name, line)
	}
	joined, _ := (&CoreExtension{}).filterJoin(keys, ", ")
	return fmt.Errorf("key %q for sequence/mapping with keys %q does not exist at line %d", name, ctx.ToString(joined), line)
}

// templateName is the name of the template being rendered
func (ctx *RenderContext) templateName() string {
	if ctx.lastLoadedTemplate != nil {
		return ctx.lastLoadedTemplate.name
	}
	return "_self"
}

// macroModule reports the template whose macros an imported variable holds,
// if v is still that import's
func (ctx *RenderContext) macroModule(module Node, v interface{}) (string, bool) {
	name, ok := module.(*VariableNode)
	if !ok {
		return "", false
	}
	if name.name == "_self" {
		return ctx.templateName(), true
	}
	m, ok := v.(map[string]interface{})
	if !ok {
		return "", false
	}
	for _, macro := range m {
		if _, ok := macro.(*MacroNode); !ok {
			return "", false
		}
	}
	for c := ctx; c != nil; c = c.parent {
		if t, ok := c.modules[name.name]; ok {
			return t, true
		}
	}
	return "", false
}

// resolveImports runs the top-level import and from tags of a macro's
// template in its context, once: on the first name the macro does not find,
// so a macro that does not use them does not load them. It reports whether
// there were any.
func (ctx *RenderContext) resolveImports() bool {
	if len(ctx.imports) == 0 {
		return false
	}
	imports := ctx.imports
	ctx.imports = nil
	// Not variables of a loop that may be running: they stay after it
	loopDepth := ctx.loopDepth
	ctx.loopDepth = 0
	for _, imp := range imports {
		// An argument or a variable set in the macro wins over an import
		if i, ok := imp.(*ImportNode); ok {
			if _, set := ctx.context[i.module]; set {
				continue
			}
		}
		// An import that fails leaves its name undefined
		_ = imp.Render(io.Discard, ctx)
	}
	ctx.loopDepth = loopDepth
	return true
}

// blockDef is a block's definition and the template that defines it, which
// its _self and relative paths refer to
type blockDef struct {
	body     []Node
	template *Template
}

// renderContextPool is a sync.Pool for RenderContext objects. A pooled
// context keeps its (cleared) maps, so reusing it allocates nothing.
var renderContextPool = sync.Pool{
	New: func() interface{} {
		return &RenderContext{
			context:      make(map[string]interface{}, 8),
			blocks:       make(map[string]blockDef, 8),
			parentBlocks: make(map[string][]blockDef, 8),
			macros:       make(map[string]Node, 8),
		}
	},
}

// NewRenderContext gets a RenderContext from the pool and initializes it.
// The context map is used as is, never copied nor modified.
func NewRenderContext(env *Environment, context map[string]interface{}, engine *Engine) *RenderContext {
	ctx := renderContextPool.Get().(*RenderContext)
	ctx.env = env
	ctx.engine = engine
	ctx.data = context
	if env != nil && env.autoescape {
		ctx.autoescape = "html"
	}
	return ctx
}

// Release returns the RenderContext to the pool with proper cleanup
func (ctx *RenderContext) Release() {
	clear(ctx.context)
	clear(ctx.blocks)
	clear(ctx.parentBlocks)
	clear(ctx.macros)
	*ctx = RenderContext{
		context:      ctx.context,
		blocks:       ctx.blocks,
		parentBlocks: ctx.parentBlocks,
		macros:       ctx.macros,
		loopSet:      ctx.loopSet[:0],
		blockSaved:   ctx.blockSaved[:0],
	}
	renderContextPool.Put(ctx)
}

// nameDefined reports whether name is a variable or a macro imported with
// from, for the defined test
func (ctx *RenderContext) nameDefined(name string) bool {
	if _, ok := ctx.lookup(name); ok {
		return true
	}
	for c := ctx; c != nil; c = c.parent {
		if m, ok := c.macros[name]; ok {
			_, undefined := m.(*undefinedMacro)
			return !undefined
		}
	}
	return false
}

// lookup finds a variable: first the variables set while rendering, then the
// caller's data, the globals, and finally the parent context.
func (ctx *RenderContext) lookup(name string) (interface{}, bool) {
	for c := ctx; c != nil; c = c.parent {
		if value, ok := c.context[name]; ok {
			return value, true
		}
		if value, ok := c.data[name]; ok {
			return value, true
		}
		if c.imports != nil && c.resolveImports() {
			if value, ok := c.context[name]; ok {
				return value, true
			}
		}
	}
	if ctx.env != nil {
		if value, ok := ctx.env.globals[name]; ok {
			return value, true
		}
	}

	// Twig's special variables, when no variable has their name
	switch name {
	case "_context":
		vars := ctx.Variables()
		if ctx.env != nil {
			for k, v := range ctx.env.globals {
				if _, ok := vars[k]; !ok {
					vars[k] = v
				}
			}
		}
		return vars, true
	case "_charset":
		return "UTF-8", true
	case "_self":
		if ctx.lastLoadedTemplate != nil {
			return ctx.lastLoadedTemplate.name, true
		}
	}
	return nil, false
}

// Variables returns every variable visible in this context (not the globals)
// as a new map, for handing them on to another context.
func (ctx *RenderContext) Variables() map[string]interface{} {
	vars := make(map[string]interface{}, len(ctx.data)+len(ctx.context))
	var collect func(c *RenderContext)
	collect = func(c *RenderContext) {
		if c == nil {
			return
		}
		collect(c.parent)
		for k, v := range c.data {
			vars[k] = v
		}
		for k, v := range c.context {
			vars[k] = v
		}
	}
	collect(ctx)
	return vars
}

// Error types
var (
	ErrTemplateNotFound = errors.New("template not found")
	ErrUndefinedVar     = errors.New("undefined variable")
	ErrInvalidAttribute = errors.New("invalid attribute access")
	ErrCompilation      = errors.New("compilation error")
	ErrRender           = errors.New("render error")
)

// GetVariable gets a variable from the context
func (ctx *RenderContext) GetVariable(name string) (interface{}, error) {
	if value, ok := ctx.lookup(name); ok {
		return value, nil
	}

	// Twig treats undefined variables as null (empty when printed)
	return nil, nil
}

// GetVariableOrNil gets a variable from the context, returning nil silently if not found
func (ctx *RenderContext) GetVariableOrNil(name string) interface{} {
	value, _ := ctx.GetVariable(name)
	return value
}

// SetVariable sets a variable in the context
func (ctx *RenderContext) SetVariable(name string, value interface{}) {
	if ctx.loopDepth > 0 {
		// Only a name not defined anywhere: Twig keeps the others
		if _, ok := ctx.lookup(name); !ok {
			ctx.loopSet = append(ctx.loopSet, name)
		}
	}
	if ctx.blockDepth > 0 {
		ctx.saveForBlock(name)
	}
	ctx.context[name] = value
}

// GetEnvironment returns the environment
func (ctx *RenderContext) GetEnvironment() *Environment {
	return ctx.env
}

// GetEngine returns the engine
func (ctx *RenderContext) GetEngine() *Engine {
	return ctx.engine
}

// SetParent sets the parent context
func (ctx *RenderContext) SetParent(parent *RenderContext) {
	ctx.parent = parent
}

// EnableSandbox enables sandbox mode on this context
func (ctx *RenderContext) EnableSandbox() {
	ctx.sandboxed = true
}

// IsSandboxed returns whether this context is sandboxed
func (ctx *RenderContext) IsSandboxed() bool {
	return ctx.sandboxed
}

// Clone creates a new context as a child of the current context
func (ctx *RenderContext) Clone() *RenderContext {
	// Get a new context from the pool with empty maps
	newCtx := NewRenderContext(ctx.env, nil, ctx.engine)
	newCtx.parent = ctx

	// Inherit sandbox state and escaping strategy
	newCtx.sandboxed = ctx.sandboxed
	newCtx.autoescape = ctx.autoescape

	// Copy the lastLoadedTemplate reference (crucial for relative path resolution)
	newCtx.lastLoadedTemplate = ctx.lastLoadedTemplate

	// Copy blocks by reference (no need to deep copy)
	for name, def := range ctx.blocks {
		newCtx.blocks[name] = def
	}
	for name, defs := range ctx.parentBlocks {
		newCtx.parentBlocks[name] = defs
	}
	newCtx.currentBlock = ctx.currentBlock
	newCtx.blockLevel = ctx.blockLevel

	// Copy macros by reference (no need to deep copy)
	for name, macro := range ctx.macros {
		newCtx.macros[name] = macro
	}

	return newCtx
}

// clearBlocks drops ctx's blocks: an included template renders only its
// own blocks and those of the templates it extends, as in Twig
func (ctx *RenderContext) clearBlocks() {
	clear(ctx.blocks)
	clear(ctx.parentBlocks)
	ctx.currentBlock, ctx.blockLevel = "", 0
}

// GetMacro gets a macro from the context
func (ctx *RenderContext) GetMacro(name string) (interface{}, bool) {
	// Check local macros first
	if macro, ok := ctx.macros[name]; ok {
		return macro, true
	}

	// Check parent context
	if ctx.parent != nil {
		return ctx.parent.GetMacro(name)
	}

	// The macros of the current template (in a macro, the one defining it)
	// (only its own: finding its parent may call a function, which looks here)
	if t := ctx.lastLoadedTemplate; t != nil {
		if root, ok := t.nodes.(*RootNode); ok {
			if macro, ok := root.templateMacros()[name]; ok {
				return macro, true
			}
		}
	}

	return nil, false
}

// GetMacros returns the macros map
func (ctx *RenderContext) GetMacros() map[string]Node {
	return ctx.macros
}

// InitMacros initializes the macros map if it's nil
func (ctx *RenderContext) InitMacros() {
	if ctx.macros == nil {
		ctx.macros = make(map[string]Node)
	}
}

// SetMacro sets a macro in the context
func (ctx *RenderContext) SetMacro(name string, macro Node) {
	if ctx.macros == nil {
		ctx.macros = make(map[string]Node)
	}
	ctx.macros[name] = macro
}

// CallMacro calls a macro with the given arguments
func (ctx *RenderContext) CallMacro(w io.Writer, name string, args []interface{}) error {
	// Find the macro
	macro, ok := ctx.GetMacro(name)
	if !ok {
		return fmt.Errorf("macro '%s' not found", name)
	}

	// Check if it's a MacroNode
	macroNode, ok := macro.(*MacroNode)
	if !ok {
		return fmt.Errorf("'%s' is not a macro", name)
	}

	// Call the macro
	return macroNode.CallMacro(w, ctx, args...)
}

// CallFunction calls a function with the given arguments
func (ctx *RenderContext) CallFunction(name string, args []interface{}) (interface{}, error) {
	if name == "parent" {
		return ctx.renderParentBlock()
	}

	// Check if it's a function in the environment
	if ctx.env != nil {
		if fn, ok := ctx.env.functions[name]; ok {
			if err := ctx.checkFunction(name); err != nil {
				return nil, err
			}
			if err := noNamed(name, args); err != nil {
				return nil, err
			}
			result, err := fn(args...)
			if s, ok := result.(string); ok && err == nil && safeFunctions[name] {
				return SafeString(s), nil
			}
			return result, err
		}
	}

	// Check if it's a built-in function
	switch name {
	case "include", "include_only", "block", "source", "template_from_string":
		if err := ctx.checkFunction(name); err != nil {
			return nil, err
		}
		switch name {
		case "include":
			return ctx.callIncludeFunction(args)
		case "include_only":
			// include without the context: template, variables, ignore_missing
			if len(args) > 0 {
				only := []interface{}{args[0], nil, false, false}
				copy(only[1:2], args[1:])
				if len(args) > 2 {
					only[3] = args[2]
				}
				args = only
			}
			return ctx.callIncludeFunction(args)
		case "source":
			return ctx.callSourceFunction(args)
		case "template_from_string":
			return ctx.callTemplateFromString(args)
		}
		return ctx.callBlockFunction(args)
	}

	// Check if it's a macro
	if macro, ok := ctx.GetMacro(name); ok {
		return ctx.renderMacro(macro, name, args)
	}
	// In a macro, one its template imports with from
	for c := ctx; c != nil; c = c.parent {
		if c.imports != nil && c.resolveImports() {
			if macro, ok := ctx.GetMacro(name); ok {
				return ctx.renderMacro(macro, name, args)
			}
		}
	}

	// A function whose name has a * matching this one gets the parts it
	// matches
	if ctx.env != nil {
		if dynamic, parts := matchDynamic(ctx.env.dynamicFunctions, name); dynamic != "" {
			if err := ctx.checkFunction(name); err != nil {
				return nil, err
			}
			if err := noNamed(name, args); err != nil {
				return nil, err
			}
			return ctx.env.functions[dynamic](append(parts, args...)...)
		}
	}

	return nil, fmt.Errorf("function '%s' not found", name)
}

// renderMacro calls a macro and returns its output, marked safe as Twig
// marks macro output
func (ctx *RenderContext) renderMacro(macro interface{}, name string, args []interface{}) (interface{}, error) {
	macroNode, ok := macro.(*MacroNode)
	if !ok {
		if undefined, ok := macro.(*undefinedMacro); ok {
			return nil, undefined.err()
		}
		return nil, fmt.Errorf("'%s' is not a macro", name)
	}
	buf := GetBuffer()
	defer buf.Release()
	if err := macroNode.CallMacro(buf, ctx, args...); err != nil {
		return nil, err
	}
	return SafeString(buf.String()), nil
}

// renderParentBlock implements parent(): it renders the definition that the
// one of the current block being rendered overrides, with the current
// variables, and a parent() in it renders the next one up
func (ctx *RenderContext) renderParentBlock() (interface{}, error) {
	if ctx.currentBlock == "" {
		return nil, errors.New("parent() function can only be used within a block")
	}
	name, level := ctx.currentBlock, ctx.blockLevel
	defs := ctx.parentBlocks[name]
	if level >= len(defs) {
		return nil, fmt.Errorf("no parent block content found for block '%s'", name)
	}

	buf := GetBuffer()
	defer buf.Release()
	def, template, imports := defs[level], ctx.lastLoadedTemplate, ctx.importsOf
	ctx.blockLevel = level + 1
	if def.template != nil {
		ctx.lastLoadedTemplate = def.template
	}
	mark := ctx.enterBlock()
	defer func() {
		ctx.leaveBlock(mark)
		ctx.blockLevel, ctx.lastLoadedTemplate, ctx.importsOf = level, template, imports
	}()
	if err := ctx.blockImports(def.template); err != nil {
		return nil, err
	}
	for _, node := range def.body {
		if err := node.Render(buf, ctx); err != nil {
			return nil, err
		}
	}
	return SafeString(buf.String()), nil
}

// EvaluateExpression evaluates an expression node
func (ctx *RenderContext) EvaluateExpression(node Node) (interface{}, error) {
	if node == nil {
		return nil, nil
	}

	// Check sandbox security if enabled
	// (functions are checked where they are called: a macro call is not one)
	if ctx.sandboxed && ctx.env.securityPolicy != nil {
		switch n := node.(type) {
		case *FilterNode:
			if !ctx.env.securityPolicy.IsFilterAllowed(n.filter) {
				return nil, NewFilterViolation(n.filter)
			}
		}
	}

	switch n := node.(type) {
	case *LiteralNode:
		return n.value, nil

	case *GuardNode:
		return n.exists(ctx.env), nil

	case *ArrowNode:
		return n.callable(ctx), nil

	case *nullCheckNode:
		return n.evaluate(ctx)

	case *nullSafeNode:
		return n.evaluate(ctx)

	case *AssignNode:
		return n.evaluate(ctx)

	case *NamedArgNode:
		value, err := ctx.EvaluateExpression(n.value)
		if err != nil {
			return nil, err
		}
		return namedArg{n.name, value}, nil

	case *VariableNode:
		// A variable first: a macro argument or a set variable named like
		// a macro is the variable
		if value, ok := ctx.lookup(n.name); ok {
			return value, nil
		}
		if macro, ok := ctx.GetMacro(n.name); ok {
			return macro, nil
		}
		if ctx.strict() {
			return nil, fmt.Errorf("variable %q does not exist at line %d", n.name, n.line)
		}
		return nil, nil // Undefined is null, as GetVariable

	case *GetAttrNode:
		obj, err := ctx.EvaluateExpression(n.node)
		if err != nil {
			return nil, err
		}

		attrName, err := ctx.evaluateKey(n.attribute)
		if err != nil {
			return nil, err
		}

		attrStr := ctx.ToString(attrName) // obj.(expr) may give a number

		// Check if obj is a map containing macros (from import)
		if moduleMap, ok := obj.(map[string]interface{}); ok {
			if macro, ok := moduleMap[attrStr]; ok {
				return macro, nil
			}
		}

		value, err := ctx.getAttribute(obj, attrStr)
		if err == nil && value == nil && ctx.strict() && !ctx.attrDefined(obj, attrStr) {
			return nil, ctx.missingError(obj, attrStr, "an attribute", n.line)
		}
		return value, err

	case *GetItemNode:
		// Evaluate the container (array, slice, map)
		container, err := ctx.EvaluateExpression(n.node)
		if err != nil {
			return nil, err
		}

		// Evaluate the item index/key
		index, err := ctx.evaluateKey(n.item)
		if err != nil {
			return nil, err
		}

		value, err := ctx.getItem(container, index)
		if err == nil && value == nil && ctx.strict() && !ctx.itemExists(container, index) {
			return nil, ctx.missingError(container, ctx.ToString(index), "a key", n.line)
		}
		return value, err

	case *BinaryNode:
		if n.operator == "??" {
			if missing, err := ctx.missingBlock(n.left); missing || err != nil {
				if err != nil {
					return nil, err
				}
				return ctx.EvaluateExpression(n.right)
			}
		}
		// First, evaluate the left side of the expression; the left of ??
		// may be undefined, even with strict variables
		lenient := n.operator == "??" && isVariableChain(n.left)
		if lenient {
			ctx.lenient++
		}
		left, err := ctx.EvaluateExpression(n.left)
		if lenient {
			ctx.lenient--
		}
		if err != nil {
			return nil, err
		}

		// Implement short-circuit evaluation for logical operators
		if n.operator == "??" {
			// Null coalescing: the right side only when the left is undefined or null
			if left != nil {
				return left, nil
			}
			return ctx.EvaluateExpression(n.right)
		} else if n.operator == "and" || n.operator == "&&" {
			// For "and" operator, if left side is false, return false without evaluating right side
			if !ctx.toBool(left) {
				return false, nil
			}
		} else if n.operator == "or" || n.operator == "||" {
			// For "or" operator, if left side is true, return true without evaluating right side
			if ctx.toBool(left) {
				return true, nil
			}
		}

		// For other operators or if short-circuit condition not met, evaluate right side
		right, err := ctx.EvaluateExpression(n.right)
		if err != nil {
			return nil, err
		}

		return ctx.evaluateBinaryOp(n.operator, left, right)

	case *ConditionalNode:
		// Evaluate the condition
		condResult, err := ctx.EvaluateExpression(n.condition)
		if err != nil {
			// Log error if debug is enabled
			if IsDebugEnabled() {
				LogError(err, "Error evaluating 'if' condition")
			}
			return nil, err
		}

		// Log result if debug is enabled
		conditionResult := ctx.toBool(condResult)
		if IsDebugEnabled() {
			LogDebug("Ternary condition result: %v (type: %T, raw value: %v)", conditionResult, condResult, condResult)
			LogDebug("Branches: true=%T, false=%T", n.trueExpr, n.falseExpr)
		}

		// If condition is true, evaluate the true expression, otherwise evaluate the false expression
		if ctx.toBool(condResult) {
			return ctx.EvaluateExpression(n.trueExpr)
		} else {
			return ctx.EvaluateExpression(n.falseExpr)
		}

	case *ArrayNode:
		// We need to avoid pooling for arrays that might be directly used by filters like merge
		// as those filters return the slice directly to the user
		items := make([]interface{}, 0, len(n.items))

		for i := 0; i < len(n.items); i++ {
			val, err := ctx.EvaluateExpression(n.items[i])
			if err != nil {
				return nil, err
			}
			items = append(items, val)
		}

		// Always return a non-nil slice, even if empty
		if len(items) == 0 {
			return []interface{}{}, nil
		}

		return items, nil

	case *HashNode:
		// A hash keeps its keys in the order written, as in Twig
		result := NewHash(len(n.items))
		for _, item := range n.items {
			keyVal, err := ctx.EvaluateExpression(item.key)
			if err != nil {
				return nil, err
			}
			val, err := ctx.EvaluateExpression(item.value)
			if err != nil {
				return nil, err
			}
			// A literal key is PHP's array key ((false) is 0, (2.5) is 2),
			// any other is cast to a string, as Twig's ArrayExpression
			if _, ok := item.key.(*LiteralNode); ok {
				result.Set(ctx.hashKey(keyVal), val)
			} else {
				result.Set(ctx.ToString(keyVal), val)
			}
		}
		return result, nil

	case *FunctionNode:
		if n.nameExpr != nil {
			name, err := ctx.EvaluateExpression(n.nameExpr)
			if err != nil {
				return nil, err
			}
			call := *n
			call.name, call.nameExpr = ctx.ToString(name), nil
			return ctx.EvaluateExpression(&call)
		}
		// Check if this is a module.function() call (moduleExpr will be non-nil)
		if n.moduleExpr != nil {
			if IsDebugEnabled() && debugger.level >= DebugVerbose {
				LogVerbose("Handling module.function() call with module expression")
			}

			// _self.name(): a macro of the current template
			if v, ok := n.moduleExpr.(*VariableNode); ok && v.name == "_self" {
				if macro, ok := ctx.selfMacro(n.name); ok {
					args, err := ctx.evaluateArgs(n.args, true)
					if err != nil {
						return nil, err
					}
					return ctx.renderMacro(macro, n.name, args)
				}
			}

			// Evaluate the module expression first
			moduleObj, err := ctx.EvaluateExpression(n.moduleExpr)
			if err != nil {
				return nil, err
			}

			// Evaluate all arguments - need direct allocation
			args, err := ctx.evaluateArgs(n.args, true)
			if err != nil {
				return nil, err
			}

			// Check if moduleObj is a map that contains macros
			if moduleMap, ok := moduleObj.(map[string]interface{}); ok {
				if macroObj, ok := moduleMap[n.name]; ok {
					if IsDebugEnabled() && debugger.level >= DebugVerbose {
						LogVerbose("Found macro '%s' in module map", n.name)
					}

					if macroNode, ok := macroObj.(*MacroNode); ok {
						return ctx.renderMacro(macroNode, n.name, args)
					}
				}
			}
			if t, ok := ctx.macroModule(n.moduleExpr, moduleObj); ok {
				return nil, fmt.Errorf("macro %q is not defined in template %q", n.name, t)
			}

			// A method of a Go value: obj.method(args)
			if !isMapping(moduleObj) {
				if err := noNamed(n.name, args); err != nil {
					return nil, err
				}
				// The policy has no methods: a method is allowed as a function
				if err := ctx.checkFunction(n.name); err != nil {
					return nil, err
				}
				if result, ok, err := callObjectMethod(moduleObj, n.name, args); ok {
					return result, err
				}
			}

			// A method the value does not have is null, as in Twig, or an
			// error with strict variables
			if ctx.strict() {
				return nil, ctx.missingError(moduleObj, n.name, "a method", n.line)
			}
			return nil, nil
		}

		// Check if it's a macro call
		if macro, ok := ctx.GetMacro(n.name); ok {
			// Evaluate arguments - need direct allocation for macro calls
			args, err := ctx.evaluateArgs(n.args, true)
			if err != nil {
				return nil, err
			}

			return ctx.renderMacro(macro, n.name, args)
		}

		// Otherwise, it's a regular function call
		// Evaluate arguments - need direct allocation for function calls
		args, err := ctx.evaluateArgs(n.args, true)
		if err != nil {
			return nil, err
		}

		result, err := ctx.CallFunction(n.name, args)
		if err != nil {
			return nil, err
		}

		// Make sure function results that should be iterable actually are
		if result == nil && (n.name == "range" || n.name == "length") {
			return []interface{}{}, nil
		}

		return result, nil

	case *FilterNode:
		// Use the optimized filter chain implementation from render_filter.go
		return ctx.evaluateFilterNode(n)

	case *TestNode:
		// Handle special "not defined" test (from parseBinaryExpression)
		if n.test == "not defined" {
			// Check if it's a variable reference
			if varNode, ok := n.node.(*VariableNode); ok {
				return !ctx.nameDefined(varNode.name), nil
			}
			if call, ok := n.node.(*FunctionNode); ok && call.name == "block" && call.moduleExpr == nil {
				defined, err := ctx.blockDefined(call)
				return !defined, err
			}
			if call, ok := n.node.(*FunctionNode); ok && call.name == "constant" && call.moduleExpr == nil {
				defined, err := ctx.constantDefined(call)
				return !defined, err
			}

			// For non-variable nodes, assume defined
			return false, nil
		}

		// Special handling for "is defined" test with attribute access
		if n.test == "defined" {
			// Check if this is a GetAttrNode
			if getAttrNode, ok := n.node.(*GetAttrNode); ok {
				// _self.name: whether the template defines the macro
				if v, ok := getAttrNode.node.(*VariableNode); ok && v.name == "_self" {
					attr, err := ctx.EvaluateExpression(getAttrNode.attribute)
					if err != nil {
						return false, nil
					}
					_, exists := ctx.selfMacro(ctx.ToString(attr))
					return exists, nil
				}

				// Evaluate the object: a missing variable or attribute in it is
				// not defined, a missing key variable is an error
				obj, err := ctx.evaluateLenient(getAttrNode.node)
				if err != nil {
					return false, err
				}

				// If obj is nil, attribute not defined
				if obj == nil {
					return false, nil
				}

				// Evaluate the attribute name
				attrNameNode, err := ctx.evaluateKey(getAttrNode.attribute)
				if err != nil {
					return false, err
				}

				return ctx.attrDefined(obj, ctx.ToString(attrNameNode)), nil
			}

			// An item that exists is defined even when its value is null
			if getItemNode, ok := n.node.(*GetItemNode); ok {
				obj, err := ctx.evaluateLenient(getItemNode.node)
				if err != nil {
					return false, err
				}
				key, err := ctx.evaluateKey(getItemNode.item)
				if err != nil {
					return false, err
				}
				return ctx.itemExists(obj, key), nil
			}

			// Check for simple variable references
			if varNode, ok := n.node.(*VariableNode); ok {
				return ctx.nameDefined(varNode.name), nil
			}
			if call, ok := n.node.(*FunctionNode); ok && call.name == "block" && call.moduleExpr == nil {
				return ctx.blockDefined(call)
			}
			if call, ok := n.node.(*FunctionNode); ok && call.name == "constant" && call.moduleExpr == nil {
				return ctx.constantDefined(call)
			}
			// A literal is defined, null too, as Twig's ConstantExpression
			if _, ok := n.node.(*LiteralNode); ok {
				return true, nil
			}
		}

		// Standard test evaluation for all other cases
		// Evaluate the tested value
		value, err := ctx.EvaluateExpression(n.node)
		if err != nil {
			return nil, err
		}

		// Evaluate test arguments - need direct allocation
		args, err := ctx.evaluateArgs(n.args, false)
		if err != nil {
			return nil, err
		}

		// Look for the test in the environment
		if ctx.env != nil {
			if test, ok := ctx.env.tests[n.test]; ok {
				// Call the test with the value and any arguments
				return test(value, args...)
			}
			// One whose name has a * matching this one gets the parts it matches
			if dynamic, parts := matchDynamic(ctx.env.dynamicTests, n.test); dynamic != "" {
				return ctx.env.tests[dynamic](value, append(parts, args...)...)
			}
		}

		return false, fmt.Errorf("test '%s' not found", n.test)

	case *UnaryNode:
		// Evaluate the operand
		operand, err := ctx.EvaluateExpression(n.node)
		if err != nil {
			return nil, err
		}

		// Apply the operator
		switch n.operator {
		case "not", "!":
			// Ensuring that the boolean conversion is correct before negation
			result := ctx.toBool(operand)
			return !result, nil
		case "+":
			if operand, err = arithOperand(n.operator, operand); err != nil {
				return nil, err
			}
			if num, ok := ctx.toNumber(operand); ok {
				return num, nil
			}
			return 0, nil
		case "-":
			if operand, err = arithOperand(n.operator, operand); err != nil {
				return nil, err
			}
			if num, ok := ctx.toNumber(operand); ok {
				if _, isInt := integerOperand(operand); isInt {
					return 0 - num, nil // -0 is the integer 0
				}
				return -num, nil // -0.0 is the float -0, as PHP: it prints "-0"
			}
			return 0, nil
		default:
			return nil, fmt.Errorf("unsupported unary operator: %s", n.operator)
		}

	default:
		return nil, fmt.Errorf("unsupported expression type: %T", node)
	}
}

// attributeCacheKey is used as a key for the attribute cache
type attributeCacheKey struct {
	typ  reflect.Type
	attr string
}

// attrKind says how an attribute of a type is read
type attrKind uint8

const (
	attrNone      attrKind = iota // the type has no such attribute
	attrField                     // an exported struct field
	attrMethod                    // a method on the value
	attrPtrMethod                 // a method on the pointer to the value
)

// attributeCacheEntry is how an attribute resolved for a type
type attributeCacheEntry struct {
	kind   attrKind
	index  []int // field index path (attrField)
	method int   // method index (attrMethod, attrPtrMethod)
}

// attributeCache maps attributeCacheKey to attributeCacheEntry. Its keys are
// bounded by the types rendered times the attribute names in templates, so
// it needs no eviction, and reads take no lock.
var attributeCache sync.Map

// upperFirst returns s with its first ASCII letter upper cased
func upperFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}

// resolveAttribute finds the attribute attr of type t (not a pointer) the way
// Twig does for objects: a field, then a method named attr, getAttr, isAttr or
// hasAttr. Go names are exported, so "name" also matches Name and GetName.
func resolveAttribute(t reflect.Type, attr string) attributeCacheEntry {
	upper := upperFirst(attr)

	if t.Kind() == reflect.Struct {
		for _, name := range [...]string{attr, upper} {
			if f, ok := t.FieldByName(name); ok && f.IsExported() {
				return attributeCacheEntry{kind: attrField, index: f.Index}
			}
		}
	}

	ptr := reflect.PointerTo(t)
	for _, name := range [...]string{attr, upper, "Get" + upper, "Is" + upper, "Has" + upper} {
		if m, ok := t.MethodByName(name); ok && m.Type.NumIn() == 1 && m.Type.NumOut() > 0 {
			return attributeCacheEntry{kind: attrMethod, method: m.Index}
		}
		if m, ok := ptr.MethodByName(name); ok && m.Type.NumIn() == 1 && m.Type.NumOut() > 0 {
			return attributeCacheEntry{kind: attrPtrMethod, method: m.Index}
		}
	}

	return attributeCacheEntry{kind: attrNone}
}

// cachedAttribute is resolveAttribute through attributeCache
func cachedAttribute(t reflect.Type, attr string) attributeCacheEntry {
	key := attributeCacheKey{typ: t, attr: attr}
	if cached, ok := attributeCache.Load(key); ok {
		return cached.(attributeCacheEntry)
	}
	entry := resolveAttribute(t, attr)
	attributeCache.Store(key, entry)
	return entry
}

// attributeExists reports whether getAttribute finds attr on a Go value that
// is not a Hash, a map[string]interface{} or a sequence: a key of a map, a
// field or a method. A number or a string has none.
func attributeExists(obj interface{}, attr string) bool {
	v := reflect.ValueOf(obj)
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Map {
		if mapIndex(v, attr).IsValid() {
			return true
		}
		if v.Type().Key().Kind() == reflect.String {
			return false
		}
	}
	return cachedAttribute(v.Type(), attr).kind != attrNone
}

// mapIndex finds key in a Go map as PHP finds an array key: '1' and 1 are
// the same key, whatever the map's key type
func mapIndex(m reflect.Value, key interface{}) reflect.Value {
	keyType := m.Type().Key()
	try := func(k interface{}) reflect.Value {
		v := reflect.ValueOf(k)
		switch {
		case !v.IsValid():
			return reflect.Value{}
		case v.Type().AssignableTo(keyType):
		case v.Kind() == reflect.String && keyType.Kind() == reflect.String:
			v = v.Convert(keyType)
		case v.Kind() == reflect.Int && keyType.Kind() >= reflect.Int && keyType.Kind() <= reflect.Uint64:
			// An int that does not fit the key type is no key: it would wrap
			zero, n := reflect.Zero(keyType), v.Int()
			if keyType.Kind() <= reflect.Int64 && zero.OverflowInt(n) ||
				keyType.Kind() >= reflect.Uint && (n < 0 || zero.OverflowUint(uint64(n))) {
				return reflect.Value{}
			}
			v = v.Convert(keyType)
		default:
			return reflect.Value{}
		}
		return m.MapIndex(v)
	}
	if v := try(key); v.IsValid() {
		return v
	}
	if i, ok := seqIndex(key); ok {
		if v := try(i); v.IsValid() {
			return v
		}
		return try(strconv.Itoa(i))
	}
	return reflect.Value{}
}

// seqIndex converts a key to a sequence index as PHP converts array keys:
// 1.7 and true are 1 and '1' is 1, but 'a', '01' and null are no index
func seqIndex(key interface{}) (int, bool) {
	switch k := key.(type) {
	case nil:
		return 0, false
	case string:
		n, err := strconv.Atoi(k)
		return n, err == nil && strconv.Itoa(n) == k
	}
	f, err := toFloat64(key)
	return int(f), err == nil
}

// hashKey is the key PHP makes of index in an array: true, false and 1.7
// are "1", "0" and "1", null is ""
func (ctx *RenderContext) hashKey(index interface{}) string {
	if _, ok := index.(string); !ok {
		if i, ok := seqIndex(index); ok {
			return strconv.Itoa(i)
		}
	}
	return ctx.ToString(index)
}

// attrDefined reports whether obj has the attribute attrName, as Twig's
// `obj.attrName is defined`
func (ctx *RenderContext) attrDefined(obj interface{}, attrName string) bool {
	if obj == nil {
		return false
	}
	// For maps, directly check if the key exists
	if objMap, ok := obj.(map[string]interface{}); ok {
		_, exists := objMap[attrName]
		return exists
	}
	if h, ok := obj.(*Hash); ok {
		_, exists := h.Get(attrName)
		return exists
	}
	// A sequence has the item, as Twig: items.3 of two items is not
	// Another name is a method of a slice type, which getAttribute
	// finds; a missing one is null without an error
	if k := reflect.ValueOf(obj).Kind(); k == reflect.Slice || k == reflect.Array {
		if _, isIndex := seqIndex(attrName); isIndex {
			return ctx.itemExists(obj, attrName)
		}
		v, err := ctx.getAttribute(obj, attrName)
		return err == nil && v != nil
	}

	// For other types, the attribute is there and reading it
	// gives no error
	if !attributeExists(obj, attrName) {
		return false
	}
	_, err := ctx.getAttribute(obj, attrName)
	return err == nil
}

// itemExists reports whether container has the item index, as PHP's
// array_key_exists: an item whose value is null exists.
func (ctx *RenderContext) itemExists(container, index interface{}) bool {
	if m, ok := container.(map[string]interface{}); ok {
		_, exists := m[ctx.hashKey(index)]
		return exists
	}
	if h, ok := container.(*Hash); ok {
		_, exists := h.Get(ctx.hashKey(index))
		return exists
	}
	if v := reflect.ValueOf(container); v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		i, ok := seqIndex(index)
		return ok && i >= 0 && i < v.Len()
	} else if v.Kind() == reflect.Map {
		return mapIndex(v, index).IsValid()
	}
	value, err := ctx.getItem(container, index)
	return err == nil && value != nil
}

// getItem gets an item from a container (array, slice, map) by index or key
func (ctx *RenderContext) getItem(container, index interface{}) (interface{}, error) {
	if container == nil {
		return nil, nil
	}

	// A missing item of a sequence is null, as in Twig
	intIndex, isIndex := seqIndex(index)

	// Handle different container types
	switch c := container.(type) {
	case []interface{}:
		if !isIndex || intIndex < 0 || intIndex >= len(c) {
			return nil, nil
		}
		return c[intIndex], nil

	case *Hash:
		value, _ := c.Get(ctx.hashKey(index))
		return value, nil

	case map[string]interface{}:
		return c[ctx.hashKey(index)], nil // Nil for missing keys

	default:
		// Use reflection for other types
		v := reflect.ValueOf(container)

		switch v.Kind() {
		case reflect.Slice, reflect.Array:
			if !isIndex || intIndex < 0 || intIndex >= v.Len() {
				return nil, nil
			}
			return v.Index(intIndex).Interface(), nil

		case reflect.Map:
			if mapValue := mapIndex(v, index); mapValue.IsValid() {
				return mapValue.Interface(), nil
			}

		default:
			// obj['name'] reads an attribute, as in Twig
			if name, ok := index.(string); ok {
				return ctx.getAttribute(container, name)
			}
		}
	}

	return nil, nil // Default nil for non-indexable types
}

// getAttribute gets an attribute from an object. It must not use ctx: the
// attribute function and the column filter call it with a nil context.
func (ctx *RenderContext) getAttribute(obj interface{}, attr string) (interface{}, error) {
	if obj == nil {
		// Instead of returning an error for nil objects, return nil value
		return nil, nil
	}

	if h, ok := obj.(*Hash); ok {
		value, _ := h.Get(attr)
		return value, nil
	}

	// Fast path for maps
	if objMap, ok := obj.(map[string]interface{}); ok {
		if value, exists := objMap[attr]; exists {
			return value, nil
		}

		// For non-existent keys in maps, return nil instead of an error
		return nil, nil
	}

	ptrValue := reflect.ValueOf(obj)
	objValue := ptrValue
	if objValue.Kind() == reflect.Pointer {
		if objValue.IsNil() {
			return nil, nil
		}
		objValue = objValue.Elem()
	} else {
		ptrValue = reflect.Value{}
	}

	switch objValue.Kind() {
	case reflect.Map:
		// Maps of any type: attr is a key
		if v := mapIndex(objValue, attr); v.IsValid() {
			return v.Interface(), nil
		}
		if objValue.Type().Key().Kind() == reflect.String {
			return nil, nil
		}
	case reflect.Slice, reflect.Array:
		// items.0 reads an element, as in Twig
		if i, err := strconv.Atoi(attr); err == nil {
			if i >= 0 && i < objValue.Len() {
				return objValue.Index(i).Interface(), nil
			}
			return nil, nil
		}
	}

	entry := cachedAttribute(objValue.Type(), attr)

	var method reflect.Value
	switch entry.kind {
	case attrField:
		field, err := objValue.FieldByIndexErr(entry.index)
		if err != nil || !field.CanInterface() {
			return nil, nil // through a nil or unexported embedded pointer
		}
		return field.Interface(), nil
	case attrMethod:
		method = objValue.Method(entry.method)
	case attrPtrMethod:
		if !ptrValue.IsValid() {
			// Methods on *T need an addressable copy of the value
			ptrValue = reflect.New(objValue.Type())
			ptrValue.Elem().Set(objValue)
		}
		method = ptrValue.Method(entry.method)
	default:
		return nil, nil
	}

	return callMethod(method, nil)
}

// callMethod calls a method found by attribute lookup with args converted to
// its parameter types. A trailing error result is returned as the error.
func callMethod(method reflect.Value, args []interface{}) (interface{}, error) {
	mt := method.Type()
	if mt.IsVariadic() || mt.NumIn() != len(args) {
		return nil, fmt.Errorf("method expects %d arguments, got %d", mt.NumIn(), len(args))
	}

	args = goArgs(args) // Go code gets a hash as a map
	in := make([]reflect.Value, len(args))
	for i, arg := range args {
		want := mt.In(i)
		v := reflect.ValueOf(arg)
		switch {
		case !v.IsValid():
			v = reflect.Zero(want)
		case v.Type().AssignableTo(want):
		case v.Type().ConvertibleTo(want) && v.Kind() != reflect.String && want.Kind() != reflect.String:
			// Numbers convert to the parameter's numeric type; numbers and
			// strings never convert into each other (Go would give runes)
			v = v.Convert(want)
		default:
			return nil, fmt.Errorf("cannot use %T as %s argument %d", arg, want, i+1)
		}
		in[i] = v
	}

	results := method.Call(in)
	switch len(results) {
	case 0:
		return nil, nil
	case 1:
		return results[0].Interface(), nil
	}
	if err, ok := results[len(results)-1].Interface().(error); ok && err != nil {
		return nil, err
	}
	return results[0].Interface(), nil
}

// callObjectMethod calls obj.name(args...) for a Go value, finding the method
// the same way as an attribute. ok is false when obj has no such method.
func callObjectMethod(obj interface{}, name string, args []interface{}) (result interface{}, ok bool, err error) {
	v := reflect.ValueOf(obj)
	if !v.IsValid() {
		return nil, false, nil
	}
	for _, n := range [...]string{name, upperFirst(name)} {
		if m := v.MethodByName(n); m.IsValid() {
			result, err = callMethod(m, args)
			return result, true, err
		}
		if v.Kind() != reflect.Pointer {
			// Methods on *T need an addressable copy of the value
			p := reflect.New(v.Type())
			p.Elem().Set(v)
			if m := p.MethodByName(n); m.IsValid() {
				result, err = callMethod(m, args)
				return result, true, err
			}
		}
	}
	return nil, false, nil
}

// evaluateBinaryOp evaluates a binary operation
func (ctx *RenderContext) evaluateBinaryOp(operator string, left, right interface{}) (interface{}, error) {
	switch operator {
	case "+", "-", "*", "/", "%", "//", "**", "^", "b-and", "b-or", "b-xor":
		// + of two arrays is their union, as PHP's
		if operator == "+" {
			if union, ok := arrayUnion(left, right); ok {
				return union, nil
			}
		}
		var err error
		if left, err = arithOperand(operator, left); err != nil {
			return nil, err
		}
		if right, err = arithOperand(operator, right); err != nil {
			return nil, err
		}
	}

	if r, ok := intArithmetic(operator, left, right); ok {
		return r, nil
	}

	switch operator {
	case "+":
		// Check if both values can be interpreted as numbers first for proper type handling
		lNum, lok := ctx.toNumber(left)
		rNum, rok := ctx.toNumber(right)

		if lok && rok {
			// If both can be numbers, perform numeric addition
			return lNum + rNum, nil
		}

	case "-":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				return lNum - rNum, nil
			}
		}

	case "*":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				return lNum * rNum, nil
			}
		}

	case "/":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				if rNum == 0 {
					return nil, errors.New("division by zero")
				}
				return lNum / rNum, nil
			}
		}

	case "%":
		// Modulo of the operands truncated to integers, as PHP's %
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				if int(rNum) == 0 {
					return nil, errors.New("modulo by zero")
				}
				return int(lNum) % int(rNum), nil
			}
		}

	case "//":
		// Floor division
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				if rNum == 0 {
					return nil, errors.New("division by zero")
				}
				return math.Floor(lNum / rNum), nil
			}
		}

	case "^", "**":
		// Exponentiation operator
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				return math.Pow(lNum, rNum), nil
			}
		}

	case "b-and", "b-or", "b-xor":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				l, r := int64(lNum), int64(rNum)
				switch operator {
				case "b-and":
					return int(l & r), nil
				case "b-or":
					return int(l | r), nil
				}
				return int(l ^ r), nil
			}
		}

	case "..":
		// a..b is range(a, b)
		return ctx.CallFunction("range", []interface{}{left, right})

	case "==":
		return ctx.equals(left, right), nil

	case "!=":
		return !ctx.equals(left, right), nil

	case "===":
		return identical(left, right), nil

	case "!==":
		return !identical(left, right), nil

	case "<":
		return phpCompare(left, right) < 0, nil

	case ">":
		// As PHP, a > b is b < a: arrays that cannot be compared are
		// neither
		return phpCompare(right, left) < 0, nil

	case "<=":
		return phpCompare(left, right) <= 0, nil

	case ">=":
		return phpCompare(right, left) <= 0, nil

	case "<=>":
		return phpCompare(left, right), nil

	case "...":
		// From a spread in an array or hash literal: left is a fresh list
		// or hash, so the items are added to it in place
		switch into := left.(type) {
		case []interface{}:
			_, err := eachItem(right, func(_, val interface{}) (bool, error) {
				into = append(into, val)
				return true, nil
			})
			return into, err
		case map[string]interface{}:
			_, err := eachItem(right, func(key, val interface{}) (bool, error) {
				into[ctx.ToString(key)] = val
				return true, nil
			})
			return into, err
		case *Hash:
			_, err := eachItem(right, func(key, val interface{}) (bool, error) {
				into.Set(ctx.ToString(key), val)
				return true, nil
			})
			return into, err
		}

	case "xor":
		return ctx.toBool(left) != ctx.toBool(right), nil

	case "has some", "has every":
		return hasItems(operator == "has every", left, right)

	case "and", "&&":
		// Note: Short-circuit evaluation is already handled in EvaluateExpression
		// This is just the final boolean combination
		return ctx.toBool(left) && ctx.toBool(right), nil

	case "or", "||":
		// Note: Short-circuit evaluation is already handled in EvaluateExpression
		// This is just the final boolean combination
		return ctx.toBool(left) || ctx.toBool(right), nil

	case "~":
		// String concatenation
		return ctx.ToString(left) + ctx.ToString(right), nil

	case "in":
		// Check if left is in right (for arrays, slices, maps, strings)
		return ctx.contains(right, left)

	case "not in":
		// Check if left is not in right
		contains, err := ctx.contains(right, left)
		if err != nil {
			return false, err
		}
		return !contains, nil

	case "matches":
		// Regular expression match
		pattern := ctx.ToString(right)
		str := ctx.ToString(left)

		regex, err := compileRegex(pattern)
		if err != nil {
			return false, fmt.Errorf("invalid regular expression: %s", err)
		}

		result := regex.MatchString(str)
		// Add debug logging for the regex matches
		if IsDebugEnabled() {
			LogDebug("Regex match: pattern=%q, text=%q, result=%v", pattern, str, result)
		}
		return result, nil

	case "starts with", "ends with":
		// As Twig, false unless both sides are strings
		str, ok1 := left.(string)
		affix, ok2 := right.(string)
		if !ok1 || !ok2 {
			return false, nil
		}
		if operator == "starts with" {
			return strings.HasPrefix(str, affix), nil
		}
		return strings.HasSuffix(str, affix), nil
	}

	return nil, fmt.Errorf("unsupported binary operator: %s", operator)
}

// regexCache holds compiled "matches" patterns. Patterns normally come from
// templates; regexCacheSize bounds it when they come from data.
var (
	regexCache     sync.Map
	regexCacheSize atomic.Int32
)

const maxRegexCacheSize = 1024

// compileRegex compiles a PHP preg pattern once and reuses it afterwards
func compileRegex(pattern string) (*regexp.Regexp, error) {
	if re, ok := regexCache.Load(pattern); ok {
		return re.(*regexp.Regexp), nil
	}
	goPattern, err := pcreToGo(pattern)
	if err != nil {
		return nil, err
	}
	re, err := regexp.Compile(goPattern)
	if err != nil {
		return nil, err
	}
	if regexCacheSize.Add(1) <= maxRegexCacheSize {
		regexCache.Store(pattern, re)
	}
	return re, nil
}

// pcreToGo turns a PHP preg pattern, a regular expression between
// delimiters and followed by modifiers ("/a/i", "#a#", "{a}"), into Go's
func pcreToGo(p string) (string, error) {
	p = strings.TrimLeft(p, " \t\n\r\v\f")
	if p == "" {
		return "", errors.New("empty regular expression")
	}
	open := p[0]
	if open == '\\' || open >= '0' && open <= '9' || open|0x20 >= 'a' && open|0x20 <= 'z' {
		return "", errors.New("delimiter must not be alphanumeric or backslash")
	}
	close := open
	switch open {
	case '(':
		close = ')'
	case '[':
		close = ']'
	case '{':
		close = '}'
	case '<':
		close = '>'
	}
	end, depth := -1, 0
	for i := 1; i < len(p) && end < 0; i++ {
		switch c := p[i]; {
		case c == '\\':
			i++
		case c == close && depth == 0:
			end = i
		case c == close:
			depth--
		case c == open:
			depth++
		}
	}
	if end < 0 {
		return "", fmt.Errorf("no ending delimiter '%c' found", close)
	}

	flags := ""
	for _, m := range p[end+1:] {
		switch m {
		case 'i', 'm', 's', 'U':
			if !strings.ContainsRune(flags, m) {
				flags += string(m)
			}
		case 'u', 'D', ' ', '\n', '\r':
			// Go regexps are UTF-8; D is handled below
		default:
			return "", fmt.Errorf("unknown modifier '%c'", m)
		}
	}
	re := p[1:end]
	if !strings.ContainsAny(p[end+1:], "mD") {
		re = dollarBeforeNewline(re)
	}
	if flags != "" {
		return "(?" + flags + ")" + re, nil
	}
	return re, nil
}

// dollarBeforeNewline makes each $ of a regular expression outside a
// character class match before a final newline too, as PCRE's $ does
// without the m and D modifiers. Only matches uses the patterns, so the
// newline the $ takes in is never seen; a pattern that matches that
// newline after the $ (/a$\n/) does not match, unlike PCRE.
func dollarBeforeNewline(re string) string {
	if !strings.Contains(re, "$") {
		return re
	}
	var b strings.Builder
	inClass := false
	for i := 0; i < len(re); i++ {
		switch c := re[i]; {
		case c == '\\' && i+1 < len(re):
			b.WriteString(re[i : i+2])
			i++
			continue
		case inClass && c == '[' && strings.HasPrefix(re[i+1:], ":"):
			// A POSIX class such as [:alpha:]
			if n := strings.Index(re[i:], ":]"); n > 0 {
				b.WriteString(re[i : i+n+2])
				i += n + 1
				continue
			}
		case inClass && c == ']':
			inClass = false
		case !inClass && c == '[':
			inClass = true
			b.WriteByte(c)
			// A ] first in the class (after a ^) is a literal one
			if i+1 < len(re) && re[i+1] == '^' {
				i++
				b.WriteByte('^')
			}
			if i+1 < len(re) && re[i+1] == ']' {
				i++
				b.WriteByte(']')
			}
			continue
		case !inClass && c == '$':
			b.WriteString(`(?:\n?\z)`)
			continue
		}
		b.WriteByte(re[i])
	}
	return b.String()
}

// contains checks if a value is contained in a container (string, slice, array, map)
func (ctx *RenderContext) contains(container, item interface{}) (bool, error) {
	if container == nil {
		return false, nil
	}

	// Fast path for common types
	switch c := container.(type) {
	case string:
		// Use string conversion only once
		return strings.Contains(c, ctx.ToString(item)), nil
	case []interface{}:
		for _, v := range c {
			if ctx.equals(v, item) {
				return true, nil
			}
		}
		return false, nil
	case map[string]interface{}:
		// The values, as Twig's in_array
		for _, v := range c {
			if ctx.equals(v, item) {
				return true, nil
			}
		}
		return false, nil
	case *Hash:
		// The values, as Twig's in_array
		found := false
		c.Each(func(_ string, v interface{}) bool {
			found = ctx.equals(v, item)
			return !found
		})
		return found, nil
	}

	// Handle other types via reflection
	rv := reflect.ValueOf(container)
	switch rv.Kind() {
	case reflect.String:
		return strings.Contains(rv.String(), ctx.ToString(item)), nil
	case reflect.Array, reflect.Slice:
		for i := 0; i < rv.Len(); i++ {
			if ctx.equals(rv.Index(i).Interface(), item) {
				return true, nil
			}
		}
	case reflect.Map:
		iter := rv.MapRange()
		for iter.Next() {
			if ctx.equals(iter.Value().Interface(), item) {
				return true, nil
			}
		}
	}

	return false, nil
}

// equals checks if two values are equal
func (ctx *RenderContext) equals(a, b interface{}) bool {
	if a == nil && b == nil {
		return true
	}
	// As PHP 8: null equals "" among strings, and else every falsy value
	// (0, false, [])
	if a == nil || b == nil {
		other := a
		if a == nil {
			other = b
		}
		if s, ok := other.(string); ok {
			return s == ""
		}
		return !ctx.toBool(other)
	}
	// A boolean compares with anything as a boolean: [] == false
	if _, ok := a.(bool); ok {
		return ctx.toBool(a) == ctx.toBool(b)
	}
	if _, ok := b.(bool); ok {
		return ctx.toBool(a) == ctx.toBool(b)
	}

	// Arrays are equal with the same keys and equal items; an array never
	// equals a scalar
	if isArray(a) || isArray(b) {
		c, ok := compareArrays(a, b)
		return ok && c == 0
	}

	// Try numeric comparison
	if aNum, aok := ctx.toNumber(a); aok {
		if bNum, bok := ctx.toNumber(b); bok {
			return aNum == bNum
		}
	}

	// Try string comparison
	return ctx.ToString(a) == ctx.ToString(b)
}

// compareArrays orders two values of which one is an array as PHP 8: an
// array is greater than a scalar, the one with fewer items is smaller, and
// else the items compare one by one. ok is false when they cannot be equal:
// one is a scalar, or a key of a is missing from b.
func compareArrays(a, b interface{}) (int, bool) {
	if !isArray(a) {
		return -1, false
	}
	if !isArray(b) {
		return 1, false
	}
	keys, items := arrayEntries(a)
	bKeys, bItems := arrayEntries(b)
	if len(keys) != len(bKeys) {
		if len(keys) < len(bKeys) {
			return -1, true
		}
		return 1, true
	}
	var ctx *RenderContext
	for _, k := range keys {
		bItem, ok := bItems[k]
		if !ok {
			return 1, false
		}
		if !ctx.equals(items[k], bItem) {
			return phpCompare(items[k], bItem), true
		}
	}
	return 0, true
}

// arrayEntries lists an array's keys, as strings, in order, and its items
func arrayEntries(v interface{}) ([]string, map[string]interface{}) {
	var keys []string
	items := map[string]interface{}{}
	eachItem(v, func(key, item interface{}) (bool, error) {
		k := toString(key)
		keys = append(keys, k)
		items[k] = item
		return true, nil
	})
	return keys, items
}

// phpCompare orders two values as PHP 8's <=>: a boolean or null with a
// boolean, null with a string as "", numbers and numeric strings as
// numbers, and anything else as strings (1 < 'a' compares "1" and "a")
func phpCompare(a, b interface{}) int {
	var ctx *RenderContext // its conversions use no render state
	_, aBool := a.(bool)
	_, bBool := b.(bool)
	_, aStr := a.(string)
	_, bStr := b.(string)
	if aBool || bBool || (a == nil && !bStr) || (b == nil && !aStr) {
		x, y := ctx.toBool(a), ctx.toBool(b)
		switch {
		case x == y:
			return 0
		case y:
			return -1
		}
		return 1
	}
	if a == nil || b == nil {
		return strings.Compare(ctx.ToString(a), ctx.ToString(b))
	}
	if isArray(a) || isArray(b) {
		c, _ := compareArrays(a, b)
		return c
	}
	if aNum, ok := ctx.toNumber(a); ok {
		if bNum, ok := ctx.toNumber(b); ok {
			switch {
			case aNum < bNum:
				return -1
			case aNum > bNum:
				return 1
			}
			return 0
		}
	}
	return strings.Compare(ctx.ToString(a), ctx.ToString(b))
}

// intArithmetic computes an arithmetic operator on two integers as PHP
// does: the result is an int unless it overflows or a division is not
// exact, then ok is false and the caller computes with floats
func intArithmetic(operator string, left, right interface{}) (int, bool) {
	switch operator {
	case "+", "-", "*", "/", "%", "//", "**":
	default:
		return 0, false
	}
	a, ok := integerOperand(left)
	if !ok {
		return 0, false
	}
	b, ok := integerOperand(right)
	if !ok {
		return 0, false
	}

	switch operator {
	case "+":
		r := a + b
		return r, (r > a) == (b > 0)
	case "-":
		r := a - b
		return r, (r < a) == (b > 0)
	case "*":
		return mulInt(a, b)
	case "**":
		if b < 0 {
			return 0, false
		}
		r := 1
		for ; b > 0; b >>= 1 {
			if b&1 == 1 {
				if r, ok = mulInt(r, a); !ok {
					return 0, false
				}
			}
			if b > 1 {
				if a, ok = mulInt(a, a); !ok {
					return 0, false
				}
			}
		}
		return r, true
	}

	// Division by zero is reported by the float path
	if b == 0 || (a == math.MinInt && b == -1) {
		return 0, false
	}
	switch operator {
	case "/":
		return a / b, a%b == 0
	case "%":
		return a % b, true
	}
	// "//" rounds down, not toward zero
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q, true
}

// mulInt multiplies two ints; ok is false when the product overflows
func mulInt(a, b int) (int, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	r := a * b
	if r/b != a || (a == -1 && b == math.MinInt) || (b == -1 && a == math.MinInt) {
		return 0, false
	}
	return r, true
}

// integerOperand returns an integer, null, a boolean or an integer string
// as an int; ok is false for floats and anything else
func integerOperand(val interface{}) (int, bool) {
	switch v := val.(type) {
	case int:
		return v, true
	case nil:
		return 0, true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case string:
		i, err := strconv.Atoi(v)
		return i, err == nil
	case float64, float32:
		return 0, false
	}

	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i := rv.Int()
		return int(i), int64(int(i)) == i
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := rv.Uint()
		return int(u), u <= math.MaxInt
	}
	return 0, false
}

// numericString parses s as a PHP 8 numeric string: a decimal number with
// whitespace allowed around it (" 1" and "1e3" are numeric; "inf", "0x1A"
// and "1_000" are not)
func numericString(s string) (float64, bool) {
	s = strings.Trim(s, " \t\n\r\v\f")
	if s == "" {
		return 0, false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
			return 0, false
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil || errors.Is(err, strconv.ErrRange)
}

// arrayUnion returns left + right when both are arrays, as PHP's: the items
// of left, then those of right whose keys left does not have
func arrayUnion(left, right interface{}) (interface{}, bool) {
	if !isArray(left) || !isArray(right) {
		return nil, false
	}
	lKeys, lValues, err := entries(left)
	if err != nil {
		return nil, false
	}
	rKeys, rValues, err := entries(right)
	if err != nil {
		return nil, false
	}
	keys := make([]string, 0, len(lValues)+len(rValues))
	values := append(make([]interface{}, 0, len(lValues)+len(rValues)), lValues...)
	seen := make(map[string]bool, len(lValues))
	for i := range lValues {
		k := entryKey(lKeys, i)
		keys = append(keys, k)
		seen[k] = true
	}
	for i, v := range rValues {
		if k := entryKey(rKeys, i); !seen[k] {
			keys = append(keys, k)
			values = append(values, v)
		}
	}
	return phpArray(keys, values), true
}

// arithOperand converts a string operand of an arithmetic operator as PHP 8:
// a numeric string stays, one that starts with a number is that number
// ("5a" is 5), and any other is an error. Other values are returned as is.
func arithOperand(operator string, v interface{}) (interface{}, error) {
	s, ok := v.(string)
	if safe, isSafe := v.(SafeString); isSafe {
		// '5'|raw is a string in Twig
		s, ok = string(safe), true
	}
	if !ok {
		return v, nil
	}
	if _, numeric := numericString(s); numeric {
		return s, nil
	}
	prefix := leadingNumber(s)
	if prefix == "" {
		return nil, fmt.Errorf("unsupported operand type for %s: non-numeric string %q", operator, s)
	}
	if i, err := strconv.Atoi(prefix); err == nil {
		return i, nil
	}
	f, _ := strconv.ParseFloat(prefix, 64)
	return f, nil
}

// toNumber converts a value to a float64, returning ok=false if not possible
func (ctx *RenderContext) toNumber(val interface{}) (float64, bool) {
	if val == nil {
		return 0, true // null is 0 in arithmetic and comparisons, as in Twig
	}

	switch v := val.(type) {
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float32:
		return float64(v), true
	case float64:
		return v, true
	case string:
		return numericString(v)
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	}

	// Try reflection for custom types
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}

	return 0, false
}

// toBool converts a value to a boolean
func (ctx *RenderContext) toBool(val interface{}) bool {
	if val == nil {
		return false
	}

	switch v := val.(type) {
	case bool:
		return v
	case int:
		return v != 0
	case float64:
		return v != 0
	case string:
		// As in Twig (PHP), "0" is false too
		return v != "" && v != "0"
	case []interface{}:
		return len(v) > 0
	case map[string]interface{}:
		return len(v) > 0
	case *Hash:
		return v.Len() > 0
	}

	// Try reflection for other types
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() != 0
	case reflect.String:
		return rv.String() != "" && rv.String() != "0"
	case reflect.Array, reflect.Slice, reflect.Map:
		return rv.Len() > 0
	case reflect.Pointer, reflect.Interface:
		return !rv.IsNil()
	}

	// Default to true for other non-nil values
	return true
}

// formatFloat prints a float as PHP does, with 14 significant digits:
// 0.1 + 0.2 is 0.3, 1e20 is 1.0E+20, 0.00001 is 1.0E-5
func formatFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NAN"
	case math.IsInf(f, 1):
		return "INF"
	case math.IsInf(f, -1):
		return "-INF"
	}
	s := strconv.FormatFloat(f, 'g', 14, 64)
	i := strings.IndexByte(s, 'e')
	if i < 0 {
		return s
	}
	mantissa, exp := s[:i], s[i+1:]
	if !strings.Contains(mantissa, ".") {
		mantissa += ".0"
	}
	sign := exp[:1]
	exp = strings.TrimLeft(exp[1:], "0")
	return mantissa + "E" + sign + exp
}

// ToString converts a value to a string
func (ctx *RenderContext) ToString(val interface{}) string {
	if val == nil {
		return ""
	}

	switch v := val.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	case float64:
		return formatFloat(v)
	case bool:
		// As in Twig: true prints "1", false prints nothing
		if v {
			return "1"
		}
		return ""
	case SafeString:
		return string(v)
	case []byte:
		return string(v)
	case fmt.Stringer:
		return v.String()
	}

	if isArray(val) {
		return "Array"
	}
	return fmt.Sprintf("%v", val)
}
