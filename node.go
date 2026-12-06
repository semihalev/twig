package twig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Node represents a node in the template parse tree
type Node interface {
	// Render renders the node to the output
	Render(w io.Writer, ctx *RenderContext) error

	// Type returns the node type
	Type() NodeType

	// Line returns the source line number
	Line() int
}

// NewRootNode creates a new root node
func NewRootNode(children []Node, line int) *RootNode {
	return GetRootNode(children, line)
}

// NewTextNode creates a new text node
func NewTextNode(content string, line int) *TextNode {
	return GetTextNode(content, line)
}

// NewPrintNode creates a new print node
func NewPrintNode(expression Node, line int) *PrintNode {
	return GetPrintNode(expression, line)
}

// NewIfNode creates a new if node
func NewIfNode(conditions []Node, bodies [][]Node, elseBranch []Node, line int) *IfNode {
	return GetIfNode(conditions, bodies, elseBranch, line)
}

// NewForNode creates a new for loop node
func NewForNode(keyVar, valueVar string, sequence Node, body, elseBranch []Node, line int) *ForNode {
	return GetForNode(keyVar, valueVar, sequence, body, elseBranch, line)
}

// NewBlockNode creates a new block node
func NewBlockNode(name string, body []Node, line int) *BlockNode {
	return GetBlockNode(name, body, line)
}

// NewExtendsNode creates a new extends node
func NewExtendsNode(parent Node, line int) *ExtendsNode {
	return GetExtendsNode(parent, line)
}

// NewIncludeNode creates a new include node
func NewIncludeNode(template Node, variables Node, ignoreMissing, only, sandboxed bool, line int) *IncludeNode {
	return GetIncludeNode(template, variables, ignoreMissing, only, sandboxed, line)
}

// NewSetNode creates a new set node
func NewSetNode(name string, value Node, line int) *SetNode {
	return GetSetNode(name, value, line)
}

// NewCommentNode creates a new comment node
func NewCommentNode(content string, line int) *CommentNode {
	return GetCommentNode(content, line)
}

// NewMacroNode creates a new macro node
func NewMacroNode(name string, params []string, defaults map[string]Node, body []Node, line int) *MacroNode {
	return GetMacroNode(name, params, defaults, body, line)
}

// NewImportNode creates a new import node
func NewImportNode(template Node, module string, line int) *ImportNode {
	return GetImportNode(template, module, line)
}

// NewFromImportNode creates a new from import node
func NewFromImportNode(template Node, macros []string, aliases map[string]string, line int) *FromImportNode {
	return GetFromImportNode(template, macros, aliases, line)
}

// NodeType represents the type of a node
type NodeType int

// Node types
const (
	NodeRoot NodeType = iota
	NodeText
	NodePrint
	NodeIf
	NodeFor
	NodeBlock
	NodeExtends
	NodeInclude
	NodeImport
	NodeMacro
	NodeSet
	NodeExpression
	NodeComment
	NodeVerbatim
	NodeElement
	NodeFunction
	NodeSpaceless
	NodeDo
	NodeModuleMethod
	NodeApply
	NodeSandbox
	NodeWith
	NodeAutoescape
	NodeEmbed
	NodeUse
)

// RootNode represents the root of a template
type RootNode struct {
	children []Node
	line     int
	tags     []string // The tags it uses, checked when it renders in a sandbox

	// The blocks defined anywhere in the template, collected on first render
	blocksOnce sync.Once
	blocks     map[string][]Node
	uses       []*UseNode // Its top-level use tags, collected with the blocks

	// Its macros, collected on first use of _self, and its top-level import
	// and from tags, which its macros see
	macrosOnce sync.Once
	macroDefs  []*MacroNode // every macro the parser found, at any depth
	macros     map[string]Node
	imports    []Node
}

// templateMacros returns the macros defined in the template, at any depth
// as Twig: the last definition of a name wins
func (n *RootNode) templateMacros() map[string]Node {
	n.macrosOnce.Do(func() {
		n.macros = make(map[string]Node, len(n.macroDefs))
		for _, m := range n.macroDefs {
			n.macros[m.name] = m
		}
		for _, child := range n.children {
			switch c := child.(type) {
			case *ImportNode, *FromImportNode:
				n.imports = append(n.imports, c)
			}
		}
	})
	return n.macros
}

// templateBlocks returns the blocks defined in the template. The tree does
// not change once parsed, so they are collected only once.
func (n *RootNode) templateBlocks() map[string][]Node {
	n.blocksOnce.Do(func() {
		n.blocks = make(map[string][]Node)
		collectBlocks(n, n.blocks)
		for _, child := range n.children {
			if use, ok := child.(*UseNode); ok {
				n.uses = append(n.uses, use)
			}
		}
	})
	return n.blocks
}

// TextNode represents a raw text node
type TextNode struct {
	content string
	line    int
}

// String implementation for debugging
func (n *TextNode) String() string {
	// Display spaces as visible characters for easier debugging
	spacesVisual := strings.ReplaceAll(n.content, " ", "·")
	return fmt.Sprintf("TextNode(%q [%s], line: %d)", n.content, spacesVisual, n.line)
}

// PrintNode represents a {{ expression }} node
type PrintNode struct {
	expression Node
	line       int
}

// IfNode represents an if block
type IfNode struct {
	conditions []Node
	bodies     [][]Node
	elseBranch []Node
	line       int
}

func (n *IfNode) Type() NodeType {
	return NodeIf
}

func (n *IfNode) Line() int {
	return n.line
}

// Release returns the IfNode to the pool
func (n *IfNode) Release() {
	ReleaseIfNode(n)
}

// Render renders the if node
func (n *IfNode) Render(w io.Writer, ctx *RenderContext) error {
	// Evaluate each condition until we find one that's true
	for i, condition := range n.conditions {
		// Log before evaluation if debug is enabled
		if IsDebugEnabled() {
			LogDebug("Evaluating 'if' condition #%d at line %d", i+1, n.line)
		}

		// Evaluate the condition
		result, err := ctx.EvaluateExpression(condition)
		if err != nil {
			// Log error if debug is enabled
			if IsDebugEnabled() {
				LogError(err, "Error evaluating 'if' condition")
			}
			return err
		}

		// Log result if debug is enabled
		conditionResult := ctx.toBool(result)
		if IsDebugEnabled() {
			LogDebug("Condition result: %v (type: %T, raw value: %v)", conditionResult, result, result)
		}

		// If condition is true, render the corresponding body
		if conditionResult {
			if IsDebugEnabled() {
				LogDebug("Entering 'if' block (condition #%d is true)", i+1)
			}

			// Render all nodes in the body
			for _, node := range n.bodies[i] {
				err := node.Render(w, ctx)
				if err != nil {
					return err
				}
			}
			return nil
		}
	}

	// If no condition was true and we have an else branch, render it
	if n.elseBranch != nil {
		if IsDebugEnabled() {
			LogDebug("Entering 'else' block (all conditions were false)")
		}

		for _, node := range n.elseBranch {
			err := node.Render(w, ctx)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// ForNode represents a for loop
type ForNode struct {
	keyVar     string
	valueVar   string
	sequence   Node
	body       []Node
	elseBranch []Node
	parent     bool // The body reads loop.parent
	line       int
}

func (n *ForNode) Type() NodeType {
	return NodeFor
}

func (n *ForNode) Line() int {
	return n.line
}

// Release returns the ForNode to the pool
func (n *ForNode) Release() {
	ReleaseForNode(n)
}

// Render renders the for loop node
func (n *ForNode) Render(w io.Writer, ctx *RenderContext) error {
	seq, err := ctx.EvaluateExpression(n.sequence)
	if err != nil {
		return err
	}
	return n.renderForLoop(w, ctx, seq)
}

// renderForLoop handles the actual for loop iteration after sequence is determined
func (n *ForNode) renderForLoop(w io.Writer, ctx *RenderContext, seq interface{}) error {
	val := reflect.ValueOf(seq)
	hash, _ := seq.(*Hash)

	length := 0
	switch val.Kind() {
	case reflect.Pointer:
		length = hash.Len()
	case reflect.Slice, reflect.Array, reflect.Map:
		length = val.Len()
	}

	// An empty sequence, or one that cannot be iterated (a string, as in
	// Twig), renders the else branch
	if length == 0 {
		for _, node := range n.elseBranch {
			if err := node.Render(w, ctx); err != nil {
				return err
			}
		}
		return nil
	}

	// The loop variables shadow outer variables of the same name only
	// during the loop
	saved := [...]savedVar{ctx.saveVar(n.valueVar), ctx.saveVar(n.keyVar), ctx.saveVar("loop")}
	// Variables first defined in the loop end with it, as in Twig
	mark := len(ctx.loopSet)
	ctx.loopDepth++
	defer func() {
		for _, name := range ctx.loopSet[mark:] {
			delete(ctx.context, name)
		}
		ctx.loopSet = ctx.loopSet[:mark]
		ctx.loopDepth--
		for _, s := range saved {
			ctx.restoreVar(s)
		}
	}()

	loop := make(map[string]interface{}, 8)
	loop["length"] = length
	if n.parent {
		// loop.parent is the context before the loop, as in Twig
		loop["parent"] = ctx.Variables()
	}
	ctx.context["loop"] = loop

	iterate := func(i int, key, value interface{}) error {
		loop["index"] = i + 1
		loop["index0"] = i
		loop["revindex"] = length - i
		loop["revindex0"] = length - i - 1
		loop["first"] = i == 0
		loop["last"] = i == length-1

		ctx.context[n.valueVar] = value
		if n.keyVar != "" {
			ctx.context[n.keyVar] = key
		}

		for _, node := range n.body {
			if err := node.Render(w, ctx); err != nil {
				return err
			}
		}
		return nil
	}

	switch val.Kind() {
	case reflect.Pointer:
		// A hash, in its order; another pointer is not iterated
		if hash == nil {
			break
		}
		for i, e := range hash.entries {
			// A key in an interface{} allocates: only when the loop takes it
			var key interface{}
			if n.keyVar != "" {
				key = e.key
			}
			if err := iterate(i, key, e.value); err != nil {
				return err
			}
		}

	case reflect.Slice, reflect.Array:
		if items, ok := seq.([]interface{}); ok {
			for i, item := range items {
				if err := iterate(i, i, item); err != nil {
					return err
				}
			}
			return nil
		}
		for i := 0; i < length; i++ {
			if err := iterate(i, i, val.Index(i).Interface()); err != nil {
				return err
			}
		}

	case reflect.Map:
		// Go maps have no order: iterate in key order to render the same
		// output every time
		for i, key := range sortedMapKeys(val) {
			if err := iterate(i, key.Interface(), val.MapIndex(key).Interface()); err != nil {
				return err
			}
		}
	}

	return nil
}

// savedVar is a variable of a context saved to be restored later
type savedVar struct {
	name  string
	value interface{}
	ok    bool
	macro bool // a macro imported with from, not a variable
}

// saveVar saves the variable name set in this context, to restoreVar it
func (ctx *RenderContext) saveVar(name string) savedVar {
	value, ok := ctx.context[name]
	return savedVar{name: name, value: value, ok: ok}
}

// enterBlock starts the variable scope of a block: the variables it sets end
// with it, as in Twig. It returns the mark leaveBlock takes.
func (ctx *RenderContext) enterBlock() int {
	mark := ctx.blockMark
	ctx.blockMark = len(ctx.blockSaved)
	ctx.blockDepth++
	return mark
}

// leaveBlock restores the variables the block set and ends its scope
func (ctx *RenderContext) leaveBlock(mark int) {
	for i := len(ctx.blockSaved) - 1; i >= ctx.blockMark; i-- {
		ctx.restoreVar(ctx.blockSaved[i])
	}
	ctx.blockSaved = ctx.blockSaved[:ctx.blockMark]
	ctx.blockMark = mark
	ctx.blockDepth--
}

// saveForBlock saves the variable name the first time the block being
// rendered sets it, so the block's sets end with it, as in Twig
func (ctx *RenderContext) saveForBlock(name string) {
	for _, s := range ctx.blockSaved[ctx.blockMark:] {
		if s.name == name && !s.macro {
			return
		}
	}
	ctx.blockSaved = append(ctx.blockSaved, ctx.saveVar(name))
}

// blockImports runs the top-level import and from tags of template t in a
// block of t, when the imports in effect are another template's: as in
// Twig, a template's imports are its own. The caller restores importsOf
// when the block ends, as the variables the imports set.
func (ctx *RenderContext) blockImports(t *Template) error {
	if t == nil || t == ctx.importsOf {
		return nil
	}
	root, ok := t.nodes.(*RootNode)
	if !ok {
		return nil
	}
	root.templateMacros() // Collects root.imports
	if len(root.imports) == 0 {
		return nil
	}
	for _, imp := range root.imports {
		if err := imp.Render(nil, ctx); err != nil {
			return err
		}
	}
	ctx.importsOf = t
	return nil
}

// saveMacroForBlock saves the macro name the first time a from in the block
// being rendered imports it, so the import ends with the block, as in Twig
func (ctx *RenderContext) saveMacroForBlock(name string) {
	for _, s := range ctx.blockSaved[ctx.blockMark:] {
		if s.name == name && s.macro {
			return
		}
	}
	macro, ok := ctx.macros[name]
	ctx.blockSaved = append(ctx.blockSaved, savedVar{name: name, value: macro, ok: ok, macro: true})
}

// restoreVar sets a saved variable back, or removes it when it was not set
func (ctx *RenderContext) restoreVar(s savedVar) {
	if s.name == "" {
		return
	}
	if s.macro {
		if s.ok {
			ctx.macros[s.name] = s.value.(Node)
		} else {
			delete(ctx.macros, s.name)
		}
		return
	}
	if s.ok {
		ctx.context[s.name] = s.value
	} else {
		delete(ctx.context, s.name)
	}
}

// sortedMapKeys returns the keys of map m in ascending order
func sortedMapKeys(m reflect.Value) []reflect.Value {
	keys := m.MapKeys()
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		switch a.Kind() {
		case reflect.String:
			return a.String() < b.String()
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return a.Int() < b.Int()
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return a.Uint() < b.Uint()
		case reflect.Float32, reflect.Float64:
			return a.Float() < b.Float()
		}
		return fmt.Sprint(a.Interface()) < fmt.Sprint(b.Interface())
	})
	return keys
}

// BlockNode represents a block definition
type BlockNode struct {
	name string
	body []Node
	line int
}

func (n *BlockNode) Type() NodeType {
	return NodeBlock
}

func (n *BlockNode) Line() int {
	return n.line
}

// Release returns a BlockNode to the pool
func (n *BlockNode) Release() {
	ReleaseBlockNode(n)
}

// Render renders the block node
func (n *BlockNode) Render(w io.Writer, ctx *RenderContext) error {
	// The most derived definition, even an empty one, else this one
	def, ok := ctx.blocks[n.name]
	if !ok {
		def.body = n.body
	}

	// parent() in it renders parentBlocks[n.name][0]; _self and relative
	// paths in it are those of the template that defines it
	previousBlock, previousLevel, previousTemplate, previousImports := ctx.currentBlock, ctx.blockLevel, ctx.lastLoadedTemplate, ctx.importsOf
	ctx.currentBlock, ctx.blockLevel = n.name, 0
	if def.template != nil {
		ctx.lastLoadedTemplate = def.template
	}
	mark := ctx.enterBlock()
	defer func() {
		ctx.leaveBlock(mark)
		ctx.currentBlock, ctx.blockLevel, ctx.lastLoadedTemplate, ctx.importsOf = previousBlock, previousLevel, previousTemplate, previousImports
	}()
	if err := ctx.blockImports(def.template); err != nil {
		return err
	}

	for _, node := range def.body {
		if err := node.Render(w, ctx); err != nil {
			return err
		}
	}
	return nil
}

// ExtendsNode represents an extends directive
type ExtendsNode struct {
	parent Node
	line   int
}

func (n *ExtendsNode) Type() NodeType {
	return NodeExtends
}

func (n *ExtendsNode) Line() int {
	return n.line
}

// Release returns an ExtendsNode to the pool
func (n *ExtendsNode) Release() {
	ReleaseExtendsNode(n)
}

// Implement Node interface for ExtendsNode
func (n *ExtendsNode) Render(w io.Writer, ctx *RenderContext) error {
	// Flag that this template extends another
	ctx.extending = true

	// Get the parent template name
	templateExpr, err := ctx.EvaluateExpression(n.parent)
	if err != nil {
		return err
	}

	templateName := ctx.ToString(templateExpr)

	// Load the parent template
	if ctx.engine == nil {
		return fmt.Errorf("no template engine available to load parent template: %s", templateName)
	}

	// Load the parent template, resolving relative paths against this one
	parentTemplate, err := ctx.loadTemplate(templateExpr)
	if err != nil {
		return err
	}

	// Blocks from child template are registered to the parent context

	// Create a new context for the parent template, but with our child blocks
	// This ensures the parent template knows it's being extended and preserves our blocks
	parentCtx := NewRenderContext(ctx.env, ctx.data, ctx.engine)
	for k, v := range ctx.context {
		parentCtx.context[k] = v
	}
	parentCtx.parent = ctx.parent
	parentCtx.sandboxed = ctx.sandboxed
	parentCtx.extending = true // Flag that the parent is being extended
	parentCtx.importsOf = ctx.importsOf

	// Pass along the parent template as lastLoadedTemplate for relative path resolution
	parentCtx.lastLoadedTemplate = parentTemplate

	// Ensure the context is released even if an error occurs
	defer parentCtx.Release()

	// Copy the overridden definitions collected so far; the parent template
	// adds its own when it renders
	for name, defs := range ctx.parentBlocks {
		parentCtx.parentBlocks[name] = defs
	}

	// Finally, copy all block definitions from the child context
	// These are the blocks that will actually be rendered
	for name, def := range ctx.blocks {
		parentCtx.blocks[name] = def
	}
	// And the macros the child defines or imports with from
	for name, macro := range ctx.macros {
		parentCtx.macros[name] = macro
	}

	// Render the parent template with the updated context
	return parentTemplate.nodes.Render(w, parentCtx)
}

// IncludeNode represents an include directive
type IncludeNode struct {
	template      Node
	variables     Node // with: a sequence or mapping, or nil
	ignoreMissing bool
	only          bool
	sandboxed     bool
	line          int
}

func (n *IncludeNode) Type() NodeType {
	return NodeInclude
}

func (n *IncludeNode) Line() int {
	return n.line
}

// Release returns an IncludeNode to the pool
func (n *IncludeNode) Release() {
	ReleaseIncludeNode(n)
}

// Implement Node interface for IncludeNode
func (n *IncludeNode) Render(w io.Writer, ctx *RenderContext) error {
	// Get the template name
	templateExpr, err := ctx.EvaluateExpression(n.template)
	if err != nil {
		return err
	}

	templateName := ctx.ToString(templateExpr)

	// Load the template
	if ctx.engine == nil {
		return fmt.Errorf("no template engine available to load included template: %s", templateName)
	}

	// Load the template, resolving relative paths against this one
	template, err := ctx.loadTemplate(templateExpr)
	if err != nil {
		if n.ignoreMissing && errors.Is(err, ErrTemplateNotFound) {
			return nil
		}
		return err
	}

	// Create optimized context handling for includes

	// Fast path: if no special handling needed and not sandboxed, render with current context
	if !n.only && !n.sandboxed && n.variables == nil {
		// Clone the context but with the new lastLoadedTemplate
		includeCtx := ctx.Clone()
		includeCtx.clearBlocks()
		includeCtx.lastLoadedTemplate = template
		defer includeCtx.Release()

		return template.nodes.Render(w, includeCtx)
	}

	// Need a new context for 'only' mode, sandboxed mode, or with variables,
	// so the included template's variables never leak into ours
	var includeCtx *RenderContext
	if n.only || n.sandboxed {
		var contextVars map[string]interface{}
		if !n.only {
			// For sandboxed mode but not 'only' mode, pass on every visible variable
			contextVars = ctx.Variables()
		}

		// Create a new context
		includeCtx = NewRenderContext(ctx.env, contextVars, ctx.engine)
		// An include in a sandbox stays in it, with or without only
		includeCtx.sandboxed = ctx.sandboxed
		// Set the template as the lastLoadedTemplate for relative path resolution
		includeCtx.lastLoadedTemplate = template
		defer includeCtx.Release()

		// If sandboxed, enable sandbox mode
		if n.sandboxed {
			includeCtx.sandboxed = true

			// Check if a security policy is defined
			if ctx.env.securityPolicy == nil {
				return fmt.Errorf("cannot use sandboxed include without a security policy")
			}
			if err := includeCtx.checkTags(template); err != nil {
				return err
			}
		}
	} else {
		includeCtx = ctx.Clone()
		includeCtx.clearBlocks()
		includeCtx.lastLoadedTemplate = template
		defer includeCtx.Release()
	}

	if n.variables != nil {
		vars, err := ctx.EvaluateExpression(n.variables)
		if err != nil {
			return err
		}
		if err := setVariables(includeCtx, vars, "include", n.line); err != nil {
			return err
		}
	}

	// Render the included template
	err = template.nodes.Render(w, includeCtx)

	return err
}

// SetNode represents a variable assignment
type SetNode struct {
	name  string
	value Node
	line  int

	// {% set a, b = 1, 2 %}: all values are evaluated before any is assigned
	names  []string
	values []Node

	// {% set x %}...{% endset %}: name is assigned the rendered body
	body []Node
}

func (n *SetNode) Type() NodeType {
	return NodeSet
}

func (n *SetNode) Line() int {
	return n.line
}

// Release returns a SetNode to the pool
func (n *SetNode) Release() {
	ReleaseSetNode(n)
}

// Render renders the set node
func (n *SetNode) Render(w io.Writer, ctx *RenderContext) error {
	if n.body != nil {
		var buf bytes.Buffer
		for _, node := range n.body {
			if err := node.Render(&buf, ctx); err != nil {
				return err
			}
		}
		// The captured output is already escaped: it is safe, as in Twig
		ctx.SetVariable(n.name, SafeString(buf.String()))
		return nil
	}

	if n.names != nil {
		vals := make([]interface{}, len(n.values))
		for i, v := range n.values {
			val, err := ctx.EvaluateExpression(v)
			if err != nil {
				return err
			}
			vals[i] = val
		}
		for i, name := range n.names {
			ctx.SetVariable(name, vals[i])
		}
		return nil
	}

	// Evaluate the value
	value, err := ctx.EvaluateExpression(n.value)
	if err != nil {
		return err
	}

	// Set the variable in the context
	ctx.SetVariable(n.name, value)
	return nil
}

// DoNode represents a do tag which evaluates an expression without printing the result
type DoNode struct {
	expression Node
	line       int
}

// NewDoNode creates a new DoNode
func NewDoNode(expression Node, line int) *DoNode {
	return GetDoNode(expression, line)
}

func (n *DoNode) Type() NodeType {
	return NodeDo
}

func (n *DoNode) Line() int {
	return n.line
}

// Release returns a DoNode to the pool
func (n *DoNode) Release() {
	ReleaseDoNode(n)
}

// Render evaluates the expression but doesn't write anything
func (n *DoNode) Render(w io.Writer, ctx *RenderContext) error {
	// Evaluate the expression but ignore the result
	_, err := ctx.EvaluateExpression(n.expression)
	return err
}

// CommentNode represents a comment
type CommentNode struct {
	content string
	line    int
}

func (n *CommentNode) Type() NodeType {
	return NodeComment
}

func (n *CommentNode) Line() int {
	return n.line
}

// Release returns a CommentNode to the pool
func (n *CommentNode) Release() {
	ReleaseCommentNode(n)
}

// Render renders the comment node (does nothing, as comments are not rendered)
func (n *CommentNode) Render(w io.Writer, ctx *RenderContext) error {
	// Comments are not rendered
	return nil
}

// MacroNode represents a macro definition
type MacroNode struct {
	name     string
	params   []string
	defaults map[string]Node
	variadic string // ...name: the extra arguments, instead of varargs
	body     []Node
	line     int

	// The template that defines it, which its _self and relative paths
	// refer to; set when the template registers its macros
	template atomic.Pointer[Template]
}

func (n *MacroNode) Type() NodeType {
	return NodeMacro
}

func (n *MacroNode) Line() int {
	return n.line
}

// Release returns a MacroNode to the pool
func (n *MacroNode) Release() {
	ReleaseMacroNode(n)
}

// Render renders the macro node
func (n *MacroNode) Render(w io.Writer, ctx *RenderContext) error {
	// Register the macro in the context
	ctx.macros[n.name] = n
	if t := ctx.lastLoadedTemplate; t != nil && n.template.Load() != t {
		n.template.Store(t)
	}
	return nil
}

// CallMacro calls the macro with the provided arguments
func (n *MacroNode) CallMacro(w io.Writer, ctx *RenderContext, args ...interface{}) error {
	// A new context for the macro: as in Twig, it sees its arguments, the
	// globals and the imports of its template, not the caller's variables
	macroCtx := NewRenderContext(ctx.env, nil, ctx.engine)
	// Called in a sandbox, its body is checked against the policy too
	macroCtx.sandboxed = ctx.sandboxed
	// Its _self is the template that defines it. A macro of the current
	// template, used through _self before its definition, is not set yet.
	macroCtx.lastLoadedTemplate = n.template.Load()
	if macroCtx.lastLoadedTemplate == nil {
		macroCtx.lastLoadedTemplate = ctx.lastLoadedTemplate
	}

	// Ensure context is released even in error paths
	defer macroCtx.Release()

	if t := macroCtx.lastLoadedTemplate; t != nil {
		if root, ok := t.nodes.(*RootNode); ok {
			root.templateMacros()           // Collects root.imports
			macroCtx.imports = root.imports // Resolved on the first name not found
		}
	}

	// Positional arguments bind in order, the named ones that follow them
	// by name
	positional := len(args)
	for i, arg := range args {
		if _, ok := arg.(namedArg); ok {
			positional = i
			break
		}
	}
	var extraNamed []namedArg // the unknown named arguments, for ...name or varargs
	for _, arg := range args[positional:] {
		named := arg.(namedArg)
		pos := slices.Index(n.params, named.name)
		if pos < 0 {
			extraNamed = append(extraNamed, named)
			continue
		}
		if pos < positional {
			return fmt.Errorf("argument %q of macro '%s' is given twice", named.name, n.name)
		}
	}

	// Set the parameters
	for i, param := range n.params {
		if i < positional {
			// If an argument was provided, use it
			macroCtx.SetVariable(param, args[i])
		} else if value, ok := namedValue(args[positional:], param); ok {
			macroCtx.SetVariable(param, value)
		} else if defaultVal, ok := n.defaults[param]; ok {
			// Otherwise, use the default value if available
			value, err := ctx.EvaluateExpression(defaultVal)
			if err != nil {
				return err
			}
			macroCtx.SetVariable(param, value)
		} else {
			// If no default, set to nil
			macroCtx.SetVariable(param, nil)
		}
	}

	// The positional arguments beyond the parameters are in varargs (or
	// ...name), a copy so that the caller's args do not escape; it also
	// takes the unknown named ones, in a hash with the positional ones at
	// 0, 1..., as Twig's PHP variadic
	if n.variadic != "" || len(extraNamed) > 0 {
		rest := n.variadic
		if rest == "" {
			rest = "varargs"
		}
		var extra []interface{}
		if positional > len(n.params) {
			extra = slices.Clone(args[len(n.params):positional])
		} else {
			extra = []interface{}{}
		}
		if len(extraNamed) == 0 {
			macroCtx.SetVariable(rest, extra)
		} else {
			bucket := NewHash(len(extra) + len(extraNamed))
			for i, v := range extra {
				bucket.Set(strconv.Itoa(i), v)
			}
			for _, named := range extraNamed {
				bucket.Set(named.name, named.value)
			}
			macroCtx.SetVariable(rest, bucket)
		}
	} else if positional > len(n.params) {
		macroCtx.SetVariable("varargs", slices.Clone(args[len(n.params):positional]))
	} else {
		macroCtx.SetVariable("varargs", noVarargs)
	}

	for _, node := range n.body {
		if err := node.Render(w, macroCtx); err != nil {
			return err
		}
	}

	return nil
}

// ImportNode represents a macro import
type ImportNode struct {
	template Node
	module   string
	line     int
}

func (n *ImportNode) Type() NodeType {
	return NodeImport
}

func (n *ImportNode) Line() int {
	return n.line
}

// Release returns an ImportNode to the pool
func (n *ImportNode) Release() {
	ReleaseImportNode(n)
}

// Implement Node interface for ImportNode
func (n *ImportNode) Render(w io.Writer, ctx *RenderContext) error {
	imported, templateName, err := importedMacros(ctx, n.template)
	if err != nil {
		return err
	}

	macros := make(map[string]interface{}, len(imported))
	for name, macro := range imported {
		macros[name] = macro
	}

	// Set the module variable in the current context; an import is the
	// template's, as in Twig, so it does not end with a for loop
	loopDepth := ctx.loopDepth
	ctx.loopDepth = 0
	ctx.SetVariable(n.module, macros)
	ctx.loopDepth = loopDepth
	if ctx.modules == nil {
		ctx.modules = make(map[string]string)
	}
	ctx.modules[n.module] = templateName
	if ctx.blockDepth == 0 {
		ctx.importsOf = ctx.lastLoadedTemplate
	}

	return nil
}

// selfMacro returns the macro name of the template being rendered (in a
// macro, the one defining it), or of a template it extends, as Twig
func (ctx *RenderContext) selfMacro(name string) (Node, bool) {
	t := ctx.lastLoadedTemplate
	for depth := 0; t != nil && depth < maxExtendsDepth; depth++ {
		root, ok := t.nodes.(*RootNode)
		if !ok {
			break
		}
		if m, ok := root.templateMacros()[name]; ok {
			setMacroTemplate(m, t)
			return m, true
		}
		t = ctx.parentOf(t)
	}
	return nil, false
}

// templateMacros returns the macros of template t and of the templates it
// extends, as Twig: a template's own definition of a name wins
func (ctx *RenderContext) templateMacros(t *Template) map[string]Node {
	macros := make(map[string]Node)
	for depth := 0; t != nil && depth < maxExtendsDepth; depth++ {
		root, ok := t.nodes.(*RootNode)
		if !ok {
			break
		}
		for name, m := range root.templateMacros() {
			if _, ok := macros[name]; !ok {
				setMacroTemplate(m, t)
				macros[name] = m
			}
		}
		t = ctx.parentOf(t)
	}
	return macros
}

// parentOf returns the template t extends, or nil
func (ctx *RenderContext) parentOf(t *Template) *Template {
	root, ok := t.nodes.(*RootNode)
	if !ok {
		return nil
	}
	for _, child := range root.children {
		extends, ok := child.(*ExtendsNode)
		if !ok {
			continue
		}
		name, err := ctx.EvaluateExpression(extends.parent)
		if err != nil {
			return nil
		}
		// Relative to t
		current := ctx.lastLoadedTemplate
		ctx.lastLoadedTemplate = t
		parent, err := ctx.loadTemplate(name)
		ctx.lastLoadedTemplate = current
		if err != nil {
			return nil
		}
		return parent
	}
	return nil
}

// setMacroTemplate sets the template a macro's _self is: the one defining it
func setMacroTemplate(m Node, t *Template) {
	if macro, ok := m.(*MacroNode); ok && macro.template.Load() != t {
		macro.template.Store(t)
	}
}

// importedMacros returns the macros of the template an import names, and
// its name. _self is the current template.
func importedMacros(ctx *RenderContext, templateNode Node) (map[string]Node, string, error) {
	// _self: the macros of the current template. Rendering it to collect
	// them would run its own import again.
	if v, ok := templateNode.(*VariableNode); ok && v.name == "_self" {
		return ctx.templateMacros(ctx.lastLoadedTemplate), ctx.templateName(), nil
	}

	// Get the template name
	templateExpr, err := ctx.EvaluateExpression(templateNode)
	if err != nil {
		return nil, "", err
	}

	templateName := ctx.ToString(templateExpr)

	// Load the template
	if ctx.engine == nil {
		return nil, "", fmt.Errorf("no template engine available to load imported template: %s", templateName)
	}

	// Load the template, resolving relative paths against this one
	template, err := ctx.loadTemplate(templateExpr)
	if err != nil {
		return nil, "", err
	}
	// Its macros, as Twig: the template is not rendered
	return ctx.templateMacros(template), template.name, nil
}

// FromImportNode represents a from import directive
type FromImportNode struct {
	template Node
	macros   []string
	aliases  map[string]string
	line     int
}

func (n *FromImportNode) Type() NodeType {
	return NodeImport
}

func (n *FromImportNode) Line() int {
	return n.line
}

// Release returns a FromImportNode to the pool
func (n *FromImportNode) Release() {
	ReleaseFromImportNode(n)
}

// Implement Node interface for FromImportNode
func (n *FromImportNode) Render(w io.Writer, ctx *RenderContext) error {
	imported, templateName, err := importedMacros(ctx, n.template)
	if err != nil {
		return err
	}

	// Copy selected macros from import context to the current context
	for _, macroName := range n.macros {
		// Get the target name (either aliased or original)
		targetName := macroName
		if alias, ok := n.aliases[macroName]; ok {
			targetName = alias
		}

		// A macro the template does not define is not defined: as in
		// Twig, calling it is the error
		macro, ok := imported[macroName]
		if !ok {
			macro = &undefinedMacro{name: macroName, template: templateName}
		}

		// Set the macro in the current context; in a block, for the block
		if ctx.blockDepth > 0 {
			ctx.saveMacroForBlock(targetName)
		}
		ctx.macros[targetName] = macro
	}
	if ctx.blockDepth == 0 {
		ctx.importsOf = ctx.lastLoadedTemplate
	}

	return nil
}

// undefinedMacro is a name a from tag imports that its template does not
// define: as in Twig, it is not defined, and calling it is the error
type undefinedMacro struct {
	name, template string
}

func (m *undefinedMacro) Render(io.Writer, *RenderContext) error { return m.err() }
func (m *undefinedMacro) Type() NodeType                         { return NodeMacro }
func (m *undefinedMacro) Line() int                              { return 0 }

func (m *undefinedMacro) err() error {
	return fmt.Errorf("macro %q is not defined in template %q", m.name, m.template)
}

// VerbatimNode represents a raw/verbatim block that passes content through without processing Twig tags
type VerbatimNode struct {
	content string
	line    int
}

// NewVerbatimNode creates a new verbatim node
func NewVerbatimNode(content string, line int) *VerbatimNode {
	return GetVerbatimNode(content, line)
}

func (n *VerbatimNode) Type() NodeType {
	return NodeVerbatim
}

func (n *VerbatimNode) Line() int {
	return n.line
}

// Release returns a VerbatimNode to the pool
func (n *VerbatimNode) Release() {
	ReleaseVerbatimNode(n)
}

// Render renders the verbatim node (outputs raw content without processing)
func (n *VerbatimNode) Render(w io.Writer, ctx *RenderContext) error {
	// Output the content as-is without any processing
	_, err := WriteString(w, n.content)
	return err
}

// ElementNode represents an HTML element
type ElementNode struct {
	name       string
	attributes map[string]Node
	children   []Node
	line       int
}

func (n *ElementNode) Type() NodeType {
	return NodeElement
}

func (n *ElementNode) Line() int {
	return n.line
}

// SpacelessNode is implemented in whitespace.go

// ApplyNode represents a {% apply filter %} ... {% endapply %} block
type ApplyNode struct {
	body   []Node
	filter string
	args   []Node
	chain  Node // the filters after the first: a FilterNode chain on no base
	line   int
}

// NewApplyNode creates a new apply node
func NewApplyNode(body []Node, filter string, args []Node, line int) *ApplyNode {
	return GetApplyNode(body, filter, args, line)
}

func (n *ApplyNode) Type() NodeType {
	return NodeApply
}

func (n *ApplyNode) Line() int {
	return n.line
}

// Release returns an ApplyNode to the pool
func (n *ApplyNode) Release() {
	ReleaseApplyNode(n)
}

// Render renders the apply node by applying a filter to the rendered body
func (n *ApplyNode) Render(w io.Writer, ctx *RenderContext) error {
	// First render body content to a buffer
	var buf bytes.Buffer

	// Render all body nodes
	for _, node := range n.body {
		err := node.Render(&buf, ctx)
		if err != nil {
			return err
		}
	}

	// Get the body content
	content := buf.String()

	// Evaluate filter arguments
	filterArgs, err := ctx.evaluateArgs(n.args, false)
	if err != nil {
		return err
	}

	// Apply the filter to the content
	// The body is safe (Twig's captured Markup), so pre-escape skips it
	result, markup, err := ctx.applyMarkup(n.filter, SafeString(content), true, filterArgs)
	if err != nil {
		return err
	}
	if n.chain != nil {
		_, chain, err := ctx.DetectFilterChain(n.chain)
		if err != nil {
			return err
		}
		result = preEscapeSafe(result, n.filter, filterArgs)
		if result, err = ctx.applyFilterChain(result, markup, chain); err != nil {
			return err
		}
	}

	// Write the filtered result, escaped as a print unless the filter is safe
	return ctx.writeValue(w, result)
}

// collectBlocks recursively collects all block definitions from a node tree
func collectBlocks(node Node, blocks map[string][]Node) {
	switch n := node.(type) {
	case *BlockNode:
		// Found a block - register it, and the blocks nested in it
		blocks[n.name] = n.body
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
	case *RootNode:
		// Recursively collect from all children
		for _, child := range n.children {
			collectBlocks(child, blocks)
		}
	case *IfNode:
		// Collect blocks from all branches
		for _, body := range n.bodies {
			for _, child := range body {
				collectBlocks(child, blocks)
			}
		}
		// Also check else branch
		for _, child := range n.elseBranch {
			collectBlocks(child, blocks)
		}
	case *ForNode:
		// Collect blocks from for body
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
		// Also check else branch
		for _, child := range n.elseBranch {
			collectBlocks(child, blocks)
		}
	case *SetNode:
		// {% set x %}...{% endset %} can define blocks
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
	case *ApplyNode:
		// Collect blocks from apply body
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
	case *WithNode:
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
	case *AutoescapeNode:
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
	case *SpacelessNode:
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
	case *MacroNode:
		// Collect blocks from macro body
		for _, child := range n.body {
			collectBlocks(child, blocks)
		}
	case *VerbatimNode:
		// VerbatimNode contains raw content, no blocks to collect
		// Add other node types that can contain children as needed
	}
}

// Implement Node interface for RootNode
func (n *RootNode) Render(w io.Writer, ctx *RenderContext) error {
	// Register this template's blocks before processing extends
	if err := n.registerBlocks(ctx); err != nil {
		return err
	}

	// If this template extends another, handle that first
	if extendsNode := n.extendsNode(); extendsNode != nil {
		// Its top-level tags (import, from, set, macro) run first, as in
		// Twig: its blocks see them. It prints nothing outside blocks.
		for _, child := range n.children {
			switch child.(type) {
			case *ExtendsNode, *BlockNode, *TextNode, *PrintNode:
				continue
			}
			if err := child.Render(io.Discard, ctx); err != nil {
				return err
			}
		}

		// Let the extends node handle the rendering, passing along
		// all our blocks so they're available to the parent template
		return extendsNode.Render(w, ctx)
	}

	// For a regular template (not extending another), render all nodes
	// This includes block nodes, which will use their default content unless overridden
	for _, child := range n.children {
		err := child.Render(w, ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

// extendsNode returns the template's top-level extends tag, or nil
func (n *RootNode) extendsNode() *ExtendsNode {
	var extendsNode *ExtendsNode
	for _, child := range n.children {
		if ext, ok := child.(*ExtendsNode); ok {
			extendsNode = ext
		}
	}
	return extendsNode
}

// registerBlocks registers the template's blocks, those of ctx.lastLoadedTemplate.
// Rendered as a parent (ctx.extending), a block a child already defines is
// not replaced: this definition goes after the child's ones, for parent().
// Rendered on its own, its blocks start a new chain. The blocks of the
// templates it uses come after its own ones.
func (n *RootNode) registerBlocks(ctx *RenderContext) error {
	blocks := n.templateBlocks()
	var used map[string][]blockDef
	if len(n.uses) > 0 {
		used = make(map[string][]blockDef)
		if err := n.usedBlocks(ctx, ctx.lastLoadedTemplate, used, 0); err != nil {
			return err
		}
	}
	for blockName, blockBody := range blocks {
		ctx.registerBlock(blockName, blockDef{blockBody, ctx.lastLoadedTemplate})
		if defs := used[blockName]; len(defs) > 0 {
			ctx.parentBlocks[blockName] = append(ctx.parentBlocks[blockName], defs...)
		}
	}
	for blockName, defs := range used {
		if _, own := blocks[blockName]; !own {
			ctx.registerBlock(blockName, defs[0])
			if len(defs) > 1 {
				ctx.parentBlocks[blockName] = append(ctx.parentBlocks[blockName], defs[1:]...)
			}
		}
	}
	return nil
}

// registerBlock registers a template's definition of a block. Rendered as a
// parent, a block a child already defines is not replaced: the definition
// goes after the child's ones, for parent().
func (ctx *RenderContext) registerBlock(name string, def blockDef) {
	if _, defined := ctx.blocks[name]; ctx.extending && defined {
		ctx.parentBlocks[name] = append(ctx.parentBlocks[name], def)
	} else {
		ctx.blocks[name] = def
		delete(ctx.parentBlocks, name)
	}
}

// Release returns a RootNode to the pool
func (n *RootNode) Release() {
	ReleaseRootNode(n)
}

func (n *RootNode) Type() NodeType {
	return NodeRoot
}

func (n *RootNode) Line() int {
	return n.line
}

func (n *RootNode) Children() []Node {
	return n.children
}

// Implement Node interface for TextNode
func (n *TextNode) Render(w io.Writer, ctx *RenderContext) error {
	// Simply write the original content without modification
	// This preserves HTML flow and whitespace exactly as in the template
	_, err := WriteString(w, n.content)
	return err
}

// Release returns a TextNode to the pool
func (n *TextNode) Release() {
	ReleaseTextNode(n)
}

func (n *TextNode) Type() NodeType {
	return NodeText
}

func (n *TextNode) Line() int {
	return n.line
}

// Implement Node interface for PrintNode
func (n *PrintNode) Type() NodeType {
	return NodePrint
}

func (n *PrintNode) Line() int {
	return n.line
}

func (n *PrintNode) Render(w io.Writer, ctx *RenderContext) error {
	// Evaluate expression and write result
	result, literal, err := ctx.evaluateLiteral(n.expression)
	if err != nil {
		// Log error if debug is enabled
		if IsDebugEnabled() {
			message := fmt.Sprintf("Error evaluating print expression at line %d", n.line)
			LogError(err, message)
		}
		return err
	}

	// Log the output if debug is enabled (verbose level)
	if IsDebugEnabled() && debugger.level >= DebugVerbose {
		LogVerbose("Print node rendering at line %d: value=%v, type=%T", n.line, result, result)
	}

	// As in Twig, literals printed directly are never escaped
	if literal {
		_, err = WriteString(w, ctx.ToString(result))
		return err
	}

	// Escaped when autoescaping is on, unless the value is safe
	return ctx.writeValue(w, result)
}

// evaluateLiteral evaluates node and reports whether its value is a literal:
// the node is one, or the branch of ?:, a ?: b or ?? that gave the value is,
// as Twig escapes each branch on its own
func (ctx *RenderContext) evaluateLiteral(node Node) (interface{}, bool, error) {
	switch n := node.(type) {
	case *LiteralNode:
		return n.value, true, nil
	case *FilterNode:
		// Safe here when its last filter is, as raw (see evaluateFilterNode)
		v, _, _, err := ctx.filterNodeValue(n)
		return v, false, err
	case *ConditionalNode:
		cond, err := ctx.EvaluateExpression(n.condition)
		if err != nil {
			return nil, false, err
		}
		if ctx.toBool(cond) {
			return ctx.evaluateLiteral(n.trueExpr)
		}
		return ctx.evaluateLiteral(n.falseExpr)
	case *BinaryNode:
		if n.operator == "??" {
			if missing, err := ctx.missingBlock(n.left); missing || err != nil {
				if err != nil {
					return nil, false, err
				}
				return ctx.evaluateLiteral(n.right)
			}
			// The left of ?? may be undefined, even with strict variables
			lenient := isVariableChain(n.left)
			if lenient {
				ctx.lenient++
			}
			left, literal, err := ctx.evaluateLiteral(n.left)
			if lenient {
				ctx.lenient--
			}
			if err != nil || left != nil {
				return left, literal, err
			}
			return ctx.evaluateLiteral(n.right)
		}
	}
	v, err := ctx.EvaluateExpression(node)
	return v, false, err
}

// Release returns a PrintNode to the pool
func (n *PrintNode) Release() {
	ReleasePrintNode(n)
}
