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
	engine             *Engine   // Reference to engine for loading templates
	extending          bool      // Whether this template extends another
	currentBlock       string    // Name of the block being rendered, "" outside blocks (for parent())
	blockLevel         int       // parentBlocks[currentBlock] index parent() renders
	sandboxed          bool      // Flag indicating if this context is sandboxed
	autoescape         string    // Escaping strategy for printed values, "" for none
	lastLoadedTemplate *Template // The template that created this context (for resolving relative paths)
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
	}
	renderContextPool.Put(ctx)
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
	}
	if ctx.env != nil {
		if value, ok := ctx.env.globals[name]; ok {
			return value, true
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

	// Check if this looks like an array literal - this is a hack to handle
	// the case where the array literal is parsed as a variable name
	if len(name) >= 2 && name[0] == '[' && strings.Contains(name, "]") {
		content := name[1:strings.LastIndex(name, "]")]
		parts := strings.Split(content, ",")
		result := make([]interface{}, 0, len(parts))
		for _, part := range parts {
			// Trim whitespace and quotes
			element := strings.TrimSpace(part)
			if len(element) >= 2 && (element[0] == '"' || element[0] == '\'') && element[0] == element[len(element)-1] {
				element = element[1 : len(element)-1]
			}
			result = append(result, element)
		}
		return result, nil
	}

	// Fallback for ternary expressions the parser left as a variable name
	if strings.Contains(name, "?") && strings.Contains(name, ":") {
		parts := strings.SplitN(name, "?", 2)
		condition := strings.TrimSpace(parts[0])
		branches := strings.SplitN(parts[1], ":", 2)
		if len(branches) != 2 {
			return nil, fmt.Errorf("malformed ternary expression: %s", name)
		}

		var condValue bool
		switch condition {
		case "true":
			condValue = true
		case "false":
			condValue = false
		default:
			condVar, _ := ctx.GetVariable(condition)
			condValue = ctx.toBool(condVar)
		}

		if condValue {
			return ctx.GetVariable(strings.TrimSpace(branches[0]))
		}
		return ctx.GetVariable(strings.TrimSpace(branches[1]))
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
			result, err := fn(args...)
			if s, ok := result.(string); ok && err == nil && safeFunctions[name] {
				return SafeString(s), nil
			}
			return result, err
		}
	}

	// Check if it's a built-in function
	switch name {
	case "range":
		return ctx.callRangeFunction(args)
	case "length", "count":
		return ctx.callLengthFunction(args)
	case "max":
		return ctx.callMaxFunction(args)
	case "min":
		return ctx.callMinFunction(args)
	case "include":
		return ctx.callIncludeFunction(args)
	case "block":
		return ctx.callBlockFunction(args)
	}

	// Check if it's a macro
	if macro, ok := ctx.GetMacro(name); ok {
		return ctx.renderMacro(macro, name, args)
	}

	return nil, fmt.Errorf("function '%s' not found", name)
}

// renderMacro calls a macro and returns its output, marked safe as Twig
// marks macro output
func (ctx *RenderContext) renderMacro(macro interface{}, name string, args []interface{}) (interface{}, error) {
	macroNode, ok := macro.(*MacroNode)
	if !ok {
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
	def, template := defs[level], ctx.lastLoadedTemplate
	ctx.blockLevel = level + 1
	if def.template != nil {
		ctx.lastLoadedTemplate = def.template
	}
	defer func() { ctx.blockLevel, ctx.lastLoadedTemplate = level, template }()
	for _, node := range def.body {
		if err := node.Render(buf, ctx); err != nil {
			return nil, err
		}
	}
	return SafeString(buf.String()), nil
}

// callRangeFunction implements the range function
func (ctx *RenderContext) callRangeFunction(args []interface{}) (interface{}, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("range function requires at least 2 arguments")
	}

	// Get the start and end values
	start, ok1 := ctx.toNumber(args[0])
	end, ok2 := ctx.toNumber(args[1])

	if !ok1 || !ok2 {
		return nil, fmt.Errorf("range arguments must be numbers")
	}

	// Get the step value (default is 1)
	step := 1.0
	if len(args) > 2 {
		if s, ok := ctx.toNumber(args[2]); ok {
			step = s
		}
	}

	// Create the range
	result := make([]interface{}, 0)

	if step > 0 {
		for i := start; i <= end; i += step {
			result = append(result, int(i))
		}
	} else {
		for i := start; i >= end; i += step {
			result = append(result, int(i))
		}
	}

	// Always return a non-nil slice for the for loop
	if len(result) == 0 {
		return []interface{}{}, nil
	}

	return result, nil
}

// callLengthFunction implements the length/count function
func (ctx *RenderContext) callLengthFunction(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("length/count function requires exactly 1 argument")
	}

	val := args[0]
	v := reflect.ValueOf(val)

	switch v.Kind() {
	case reflect.String:
		return len(v.String()), nil
	case reflect.Slice, reflect.Array:
		return v.Len(), nil
	case reflect.Map:
		return v.Len(), nil
	default:
		return 0, nil
	}
}

// callMaxFunction implements the max function
func (ctx *RenderContext) callMaxFunction(args []interface{}) (interface{}, error) {
	if len(args) < 1 {
		return nil, fmt.Errorf("max function requires at least 1 argument")
	}

	// If the argument is a slice or array, find the max value in it
	if len(args) == 1 {
		v := reflect.ValueOf(args[0])
		if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
			if v.Len() == 0 {
				return nil, nil
			}

			max := v.Index(0).Interface()
			maxNum, ok := ctx.toNumber(max)
			if !ok {
				return max, nil
			}

			for i := 1; i < v.Len(); i++ {
				val := v.Index(i).Interface()
				if valNum, ok := ctx.toNumber(val); ok {
					if valNum > maxNum {
						max = val
						maxNum = valNum
					}
				}
			}

			return max, nil
		}
	}

	// Find the max value in the arguments
	max := args[0]
	maxNum, ok := ctx.toNumber(max)
	if !ok {
		return max, nil
	}

	for i := 1; i < len(args); i++ {
		val := args[i]
		if valNum, ok := ctx.toNumber(val); ok {
			if valNum > maxNum {
				max = val
				maxNum = valNum
			}
		}
	}

	return max, nil
}

// callMinFunction implements the min function
func (ctx *RenderContext) callMinFunction(args []interface{}) (interface{}, error) {
	if len(args) < 1 {
		return nil, fmt.Errorf("min function requires at least 1 argument")
	}

	// If the argument is a slice or array, find the min value in it
	if len(args) == 1 {
		v := reflect.ValueOf(args[0])
		if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
			if v.Len() == 0 {
				return nil, nil
			}

			min := v.Index(0).Interface()
			minNum, ok := ctx.toNumber(min)
			if !ok {
				return min, nil
			}

			for i := 1; i < v.Len(); i++ {
				val := v.Index(i).Interface()
				if valNum, ok := ctx.toNumber(val); ok {
					if valNum < minNum {
						min = val
						minNum = valNum
					}
				}
			}

			return min, nil
		}
	}

	// Find the min value in the arguments
	min := args[0]
	minNum, ok := ctx.toNumber(min)
	if !ok {
		return min, nil
	}

	for i := 1; i < len(args); i++ {
		val := args[i]
		if valNum, ok := ctx.toNumber(val); ok {
			if valNum < minNum {
				min = val
				minNum = valNum
			}
		}
	}

	return min, nil
}

// EvaluateExpression evaluates an expression node
func (ctx *RenderContext) EvaluateExpression(node Node) (interface{}, error) {
	if node == nil {
		return nil, nil
	}

	// Check sandbox security if enabled
	if ctx.sandboxed && ctx.env.securityPolicy != nil {
		switch n := node.(type) {
		case *FunctionNode:
			if !ctx.env.securityPolicy.IsFunctionAllowed(n.name) {
				return nil, NewFunctionViolation(n.name)
			}
		case *FilterNode:
			if !ctx.env.securityPolicy.IsFilterAllowed(n.filter) {
				return nil, NewFilterViolation(n.filter)
			}
		}
	}

	switch n := node.(type) {
	case *LiteralNode:
		return n.value, nil

	case *ArrowNode:
		return n.callable(ctx), nil

	case *VariableNode:
		// Check if it's a macro first
		if macro, ok := ctx.GetMacro(n.name); ok {
			return macro, nil
		}

		// Otherwise, look up variable
		return ctx.GetVariable(n.name)

	case *GetAttrNode:
		obj, err := ctx.EvaluateExpression(n.node)
		if err != nil {
			return nil, err
		}

		attrName, err := ctx.EvaluateExpression(n.attribute)
		if err != nil {
			return nil, err
		}

		attrStr, ok := attrName.(string)
		if !ok {
			return nil, fmt.Errorf("attribute name must be a string")
		}

		// Check if obj is a map containing macros (from import)
		if moduleMap, ok := obj.(map[string]interface{}); ok {
			if macro, ok := moduleMap[attrStr]; ok {
				return macro, nil
			}
		}

		return ctx.getAttribute(obj, attrStr)

	case *GetItemNode:
		// Evaluate the container (array, slice, map)
		container, err := ctx.EvaluateExpression(n.node)
		if err != nil {
			return nil, err
		}

		// Evaluate the item index/key
		index, err := ctx.EvaluateExpression(n.item)
		if err != nil {
			return nil, err
		}

		return ctx.getItem(container, index)

	case *BinaryNode:
		// First, evaluate the left side of the expression
		left, err := ctx.EvaluateExpression(n.left)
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
		// Evaluate each key-value pair in the hash using a new map
		// We can't use pooling with defer here because the map is returned directly
		result := make(map[string]interface{}, len(n.items))

		for k, v := range n.items {
			// Evaluate the key
			keyVal, err := ctx.EvaluateExpression(k)
			if err != nil {
				return nil, err
			}

			// Convert key to string
			key := ctx.ToString(keyVal)

			// Evaluate the value
			val, err := ctx.EvaluateExpression(v)
			if err != nil {
				return nil, err
			}

			// Store in the map
			result[key] = val
		}
		return result, nil

	case *FunctionNode:
		// Check if this is a module.function() call (moduleExpr will be non-nil)
		if n.moduleExpr != nil {
			if IsDebugEnabled() && debugger.level >= DebugVerbose {
				LogVerbose("Handling module.function() call with module expression")
			}

			// _self.name(): a macro of the current template
			if v, ok := n.moduleExpr.(*VariableNode); ok && v.name == "_self" {
				if macro, ok := ctx.selfMacros()[n.name]; ok {
					args := make([]interface{}, len(n.args))
					for i, arg := range n.args {
						val, err := ctx.EvaluateExpression(arg)
						if err != nil {
							return nil, err
						}
						args[i] = val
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
			args := make([]interface{}, len(n.args))

			for i := 0; i < len(n.args); i++ {
				val, err := ctx.EvaluateExpression(n.args[i])
				if err != nil {
					return nil, err
				}
				args[i] = val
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

			// A method of a Go value: obj.method(args)
			if _, isMap := moduleObj.(map[string]interface{}); !isMap {
				if result, ok, err := callObjectMethod(moduleObj, n.name, args); ok {
					return result, err
				}
			}

			// Fallback - try calling it like a regular function
			if IsDebugEnabled() && debugger.level >= DebugVerbose {
				LogVerbose("Fallback - calling '%s' as a regular function", n.name)
			}
			result, err := ctx.CallFunction(n.name, args)
			if err != nil {
				return nil, err
			}

			return result, nil
		}

		// Check if it's a macro call
		if macro, ok := ctx.GetMacro(n.name); ok {
			// Evaluate arguments - need direct allocation for macro calls
			args := make([]interface{}, len(n.args))

			// Evaluate arguments
			for i := 0; i < len(n.args); i++ {
				val, err := ctx.EvaluateExpression(n.args[i])
				if err != nil {
					return nil, err
				}
				args[i] = val
			}

			return ctx.renderMacro(macro, n.name, args)
		}

		// Otherwise, it's a regular function call
		// Evaluate arguments - need direct allocation for function calls
		args := make([]interface{}, len(n.args))

		// Evaluate arguments
		for i := 0; i < len(n.args); i++ {
			val, err := ctx.EvaluateExpression(n.args[i])
			if err != nil {
				return nil, err
			}
			args[i] = val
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
		result, err := ctx.evaluateFilterNode(n)
		if err != nil {
			return nil, err
		}

		// Ensure filter results are never nil if they're expected to be iterable
		if result == nil {
			return "", nil
		}

		return result, nil

	case *TestNode:
		// Handle special "not defined" test (from parseBinaryExpression)
		if n.test == "not defined" {
			// Check if it's a variable reference
			if varNode, ok := n.node.(*VariableNode); ok {
				_, exists := ctx.lookup(varNode.name)
				return !exists, nil
			}

			// For non-variable nodes, assume defined
			return false, nil
		}

		// Special handling for "is defined" test with attribute access
		if n.test == "defined" {
			// Check if this is a GetAttrNode
			if getAttrNode, ok := n.node.(*GetAttrNode); ok {
				// Evaluate the object
				obj, err := ctx.EvaluateExpression(getAttrNode.node)
				if err != nil {
					return false, nil // If can't evaluate the object, it's not defined
				}

				// If obj is nil, attribute not defined
				if obj == nil {
					return false, nil
				}

				// Evaluate the attribute name
				attrNameNode, err := ctx.EvaluateExpression(getAttrNode.attribute)
				if err != nil {
					return false, nil
				}

				attrName, ok := attrNameNode.(string)
				if !ok {
					return false, nil
				}

				// For maps, directly check if the key exists
				if objMap, ok := obj.(map[string]interface{}); ok {
					_, exists := objMap[attrName]
					return exists, nil
				}

				// For other types, try to get the attribute but catch the error
				_, err = ctx.getAttribute(obj, attrName)
				return err == nil, nil
			}

			// Check for simple variable references
			if varNode, ok := n.node.(*VariableNode); ok {
				_, exists := ctx.lookup(varNode.name)
				return exists, nil
			}
		}

		// Standard test evaluation for all other cases
		// Evaluate the tested value
		value, err := ctx.EvaluateExpression(n.node)
		if err != nil {
			return nil, err
		}

		// Evaluate test arguments - need direct allocation
		args := make([]interface{}, len(n.args))

		// Evaluate arguments
		for i := 0; i < len(n.args); i++ {
			val, err := ctx.EvaluateExpression(n.args[i])
			if err != nil {
				return nil, err
			}
			args[i] = val
		}

		// Look for the test in the environment
		if ctx.env != nil {
			if test, ok := ctx.env.tests[n.test]; ok {
				// Call the test with the value and any arguments
				return test(value, args...)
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
			if num, ok := ctx.toNumber(operand); ok {
				return num, nil
			}
			return 0, nil
		case "-":
			if num, ok := ctx.toNumber(operand); ok {
				return 0 - num, nil // 0 - 0 is 0, where -0 would print "-0"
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

// getItem gets an item from a container (array, slice, map) by index or key
func (ctx *RenderContext) getItem(container, index interface{}) (interface{}, error) {
	if container == nil {
		return nil, nil
	}

	// Convert numeric indices to int for consistent handling
	idx, _ := ctx.toNumber(index)
	intIndex := int(idx)

	// Handle different container types
	switch c := container.(type) {
	case []interface{}:
		// Check bounds
		if intIndex < 0 || intIndex >= len(c) {
			return nil, fmt.Errorf("array index out of bounds: %d", intIndex)
		}
		return c[intIndex], nil

	case map[string]interface{}:
		// Try string key
		if strKey, ok := index.(string); ok {
			if value, exists := c[strKey]; exists {
				return value, nil
			}
		}

		// Try numeric key as string
		strKey := ctx.ToString(index)
		if value, exists := c[strKey]; exists {
			return value, nil
		}

		return nil, nil // Nil for missing keys

	default:
		// Use reflection for other types
		v := reflect.ValueOf(container)

		switch v.Kind() {
		case reflect.Slice, reflect.Array:
			// Check bounds
			if intIndex < 0 || intIndex >= v.Len() {
				return nil, fmt.Errorf("array index out of bounds: %d", intIndex)
			}
			return v.Index(intIndex).Interface(), nil

		case reflect.Map:
			// Try to find the key
			var mapKey reflect.Value

			// Convert the index to the map's key type if possible
			keyType := v.Type().Key()
			indexValue := reflect.ValueOf(index)
			if !indexValue.IsValid() {
				return nil, nil // A null key is in no map
			}

			if indexValue.Type().ConvertibleTo(keyType) {
				mapKey = indexValue.Convert(keyType)
			} else {
				// Try string conversion for the key
				strKey := ctx.ToString(index)
				if reflect.TypeOf(strKey).ConvertibleTo(keyType) {
					mapKey = reflect.ValueOf(strKey).Convert(keyType)
				} else {
					return nil, nil // Key type mismatch
				}
			}

			mapValue := v.MapIndex(mapKey)
			if mapValue.IsValid() {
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

// getAttribute gets an attribute from an object
func (ctx *RenderContext) getAttribute(obj interface{}, attr string) (interface{}, error) {
	if obj == nil {
		// Instead of returning an error for nil objects, return nil value
		return nil, nil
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
		if objValue.Type().Key().Kind() == reflect.String {
			v := objValue.MapIndex(reflect.ValueOf(attr).Convert(objValue.Type().Key()))
			if v.IsValid() {
				return v.Interface(), nil
			}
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

	key := attributeCacheKey{typ: objValue.Type(), attr: attr}
	var entry attributeCacheEntry
	if cached, ok := attributeCache.Load(key); ok {
		entry = cached.(attributeCacheEntry)
	} else {
		entry = resolveAttribute(key.typ, attr)
		attributeCache.Store(key, entry)
	}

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
	// Check for the special case: 'not defined' test
	if operator == "not" && (right == "defined" || right == string("defined")) {
		// Special case for variable node check
		if varNode, ok := left.(*VariableNode); ok {
			// Get the variable name from the node
			varName := varNode.name
			// Check if the variable exists in the context
			_, err := ctx.GetVariable(varName)
			// Variable not defined = return true, otherwise false
			return err != nil, nil
		}
		// Default to false for other cases
		return false, nil
	}

	// For standard 'not' operator
	if operator == "not" {
		// Handle regular boolean negation
		return !ctx.toBool(right), nil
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

		// Otherwise, handle string concatenation
		if lStr, lok := left.(string); lok {
			if rStr, rok := right.(string); rok {
				return lStr + rStr, nil
			}
			return lStr + ctx.ToString(right), nil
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
		// Modulo operator
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				if rNum == 0 {
					return nil, errors.New("modulo by zero")
				}
				return math.Mod(lNum, rNum), nil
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

	case "<":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				return lNum < rNum, nil
			}
		}

	case ">":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				return lNum > rNum, nil
			}
		}

	case "<=":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				return lNum <= rNum, nil
			}
		}

	case ">=":
		if lNum, lok := ctx.toNumber(left); lok {
			if rNum, rok := ctx.toNumber(right); rok {
				return lNum >= rNum, nil
			}
		}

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

		// Check for flags in the pattern
		caseInsensitive := false
		if len(pattern) >= 3 && pattern[0] == '/' {
			// Check for /pattern/i format (i after the slash)
			if len(pattern) >= 4 && pattern[len(pattern)-1] == 'i' && pattern[len(pattern)-2] == '/' {
				caseInsensitive = true
				pattern = pattern[1 : len(pattern)-2]
			} else if pattern[len(pattern)-1] == '/' {
				// Check for /pattern/i format (i before the slash)
				if len(pattern) >= 4 && pattern[len(pattern)-2] == 'i' {
					caseInsensitive = true
					pattern = pattern[1 : len(pattern)-2]
				} else {
					// Regular /pattern/ without flags
					pattern = pattern[1 : len(pattern)-1]
				}
			}
		}

		// Handle escaped character sequences
		pattern = strings.ReplaceAll(pattern, "\\\\", "\\")
		if caseInsensitive {
			pattern = "(?i)" + pattern
		}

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

	case "starts with":
		// String prefix check
		str := ctx.ToString(left)
		prefix := ctx.ToString(right)
		return strings.HasPrefix(str, prefix), nil

	case "ends with":
		// String suffix check
		str := ctx.ToString(left)
		suffix := ctx.ToString(right)
		return strings.HasSuffix(str, suffix), nil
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

// compileRegex compiles pattern once and reuses it afterwards
func compileRegex(pattern string) (*regexp.Regexp, error) {
	if re, ok := regexCache.Load(pattern); ok {
		return re.(*regexp.Regexp), nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	if regexCacheSize.Add(1) <= maxRegexCacheSize {
		regexCache.Store(pattern, re)
	}
	return re, nil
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
		// Convert only once for map key lookup
		itemStr := ctx.ToString(item)
		_, exists := c[itemStr]
		return exists, nil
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
		// For maps, we're already doing key lookup which is O(1)
		for _, key := range rv.MapKeys() {
			if ctx.equals(key.Interface(), item) {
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

	// Try numeric comparison
	if aNum, aok := ctx.toNumber(a); aok {
		if bNum, bok := ctx.toNumber(b); bok {
			return aNum == bNum
		}
	}

	// Try string comparison
	return ctx.ToString(a) == ctx.ToString(b)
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
		// Try to parse as float64
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f, true
		}
		return 0, false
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
		return strconv.FormatFloat(v, 'f', -1, 64)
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

	return fmt.Sprintf("%v", val)
}
