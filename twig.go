package twig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Engine represents the Twig template engine
type Engine struct {
	templates   map[string]*Template
	mu          sync.RWMutex
	autoReload  bool
	strictVars  bool
	loaders     []Loader
	environment *Environment
	debug       bool

	// Test helper - override Parse function
	Parse func(source string) (*Template, error)
}

// Template represents a parsed and compiled Twig template
type Template struct {
	name         string
	source       string
	nodes        Node
	env          *Environment
	engine       *Engine // Reference back to the engine for loading parent templates
	loader       Loader  // The loader that loaded this template
	lastModified int64   // Last modified timestamp for this template
}

// Environment holds configuration and context for template rendering
type Environment struct {
	globals        map[string]interface{}
	filters        map[string]FilterFunc
	functions      map[string]FunctionFunc
	tests          map[string]TestFunc
	operators      map[string]OperatorFunc
	extensions     []Extension
	cache          bool
	autoescape     bool
	debug          bool
	sandbox        bool
	securityPolicy SecurityPolicy // Security policy for sandbox mode
	strictVars     bool           // Twig's strict_variables

	// The filters, functions and tests whose name has a *, in the order added
	dynamicFilters, dynamicFunctions, dynamicTests []dynamicName

	// The filters and functions Go code added: a core one they replace no
	// longer has the core parameters
	customFilters, customFunctions map[string]bool
}

// New creates a new Twig engine instance
func New() *Engine {
	env := &Environment{
		globals:    make(map[string]interface{}),
		filters:    make(map[string]FilterFunc),
		functions:  make(map[string]FunctionFunc),
		tests:      make(map[string]TestFunc),
		operators:  make(map[string]OperatorFunc),
		autoescape: true,
		cache:      true,  // Enable caching by default
		debug:      false, // Disable debug mode by default
	}

	engine := &Engine{
		templates:   make(map[string]*Template),
		environment: env,
		autoReload:  false, // Disable auto-reload by default
	}

	// Register the core extension by default
	engine.AddExtension(&CoreExtension{})

	return engine
}

// RegisterLoader adds a template loader to the engine
func (e *Engine) RegisterLoader(loader Loader) {
	e.loaders = append(e.loaders, loader)
}

// SetAutoReload sets whether templates should be reloaded on change
func (e *Engine) SetAutoReload(autoReload bool) {
	e.autoReload = autoReload
}

// SetStrictVars sets whether strict variable access is enabled: as Twig's
// strict_variables, an undefined variable or a missing attribute or item is
// an error, except where `is defined`, `??` or `default` asks for it
func (e *Engine) SetStrictVars(strictVars bool) {
	e.strictVars = strictVars
	e.environment.strictVars = strictVars
}

// SetAutoescape sets whether printed values are HTML escaped by default
// (on by default, as in Twig). The {% autoescape %} tag, the raw and escape
// filters and SafeString values override it.
func (e *Engine) SetAutoescape(enabled bool) {
	e.environment.autoescape = enabled
}

// EnableSandbox enables sandbox mode with the given security policy
func (e *Engine) EnableSandbox(policy SecurityPolicy) {
	e.environment.sandbox = true
	e.environment.securityPolicy = policy
}

// DisableSandbox disables sandbox mode
func (e *Engine) DisableSandbox() {
	e.environment.sandbox = false
}

// SetDebug enables or disables debug mode
func (e *Engine) SetDebug(enabled bool) {
	e.environment.debug = enabled
	e.debug = enabled

	// Set the debug level based on the debug flag
	if enabled {
		SetDebugLevel(DebugInfo)
	} else {
		SetDebugLevel(DebugOff)
	}
}

// SetCache enables or disables template caching
func (e *Engine) SetCache(enabled bool) {
	e.environment.cache = enabled
}

// SetDevelopmentMode enables settings appropriate for development
// This sets debug mode on, enables auto-reload, and disables caching
func (e *Engine) SetDevelopmentMode(enabled bool) {
	e.environment.debug = enabled
	e.debug = enabled
	e.autoReload = enabled
	e.environment.cache = !enabled
}

// Render renders a template with the given context
func (e *Engine) Render(name string, context map[string]interface{}) (string, error) {
	buf := NewStringBuffer()
	defer buf.Release()

	if err := e.RenderTo(buf, name, context); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// RenderTo renders a template to a writer
func (e *Engine) RenderTo(w io.Writer, name string, context map[string]interface{}) error {
	// Checked here: passing name to LogInfo would allocate on every render
	if debugger.level >= DebugInfo {
		LogInfo("Rendering template: %s", name)
	}

	template, err := e.Load(name)
	if err != nil {
		LogError(err, fmt.Sprintf("Failed to load template: %s", name))
		return err
	}

	// If debug is enabled, use more detailed error reporting
	if e.environment.debug {
		ctx := NewRenderContext(e.environment, context, e)
		defer ctx.Release()

		// Use debug rendering with enhanced error reporting
		err = DebugRender(w, template, ctx)
		if err != nil {
			LogError(err, fmt.Sprintf("Error rendering template: %s", name))
			// Enhance error with template information
			if enhancedErr, ok := err.(*EnhancedError); !ok {
				err = NewError(err, name, 0, 0, template.source)
			} else {
				// Already enhanced, just ensure template name is set
				if enhancedErr.Template == "" {
					enhancedErr.Template = name
				}
			}
			return err
		}

		return nil
	}

	// Normal rendering path without debug overhead
	return template.RenderTo(w, context)
}

// Load loads a template by name
func (e *Engine) Load(name string) (*Template, error) {
	e.mu.RLock()
	tmpl, ok := e.templates[name]
	e.mu.RUnlock()

	if ok {
		// Templates registered directly (strings, compiled) have no loader
		// to load them again, so they are served whether caching is on or not
		if tmpl.loader == nil {
			return tmpl, nil
		}

		if e.environment.cache {
			// If auto-reload is disabled, return the cached template immediately
			if !e.autoReload {
				return tmpl, nil
			}

			// Reload when the loader reports a different modification time
			needsReload := false
			if tsLoader, ok := tmpl.loader.(TimestampAwareLoader); ok {
				currentModTime, err := tsLoader.GetModifiedTime(name)
				if err != nil || currentModTime != tmpl.lastModified {
					needsReload = true
				}
			}

			if !needsReload {
				return tmpl, nil
			}
		}
	}

	// Template not in cache or cache disabled or needs reloading
	// Try to load the template
	var lastModified int64
	var sourceLoader Loader
	var loaderErrors []error
	var template *Template

	for _, loader := range e.loaders {
		source, err := loader.Load(name)
		if err != nil {
			// Collect loader errors for better diagnostics
			loaderErrors = append(loaderErrors, fmt.Errorf("loader %T: %w", loader, err))
			continue
		}

		// If this loader supports modification times, get the time
		if tsLoader, ok := loader.(TimestampAwareLoader); ok {
			lastModified, _ = tsLoader.GetModifiedTime(name)
		}

		sourceLoader = loader
		LogInfo("Template '%s' loaded from %T", name, loader)

		parser := &Parser{env: e.environment}
		nodes, err := parser.Parse(source)
		if err != nil {
			// Include more context in parsing errors
			return nil, NewError(err, name, 0, 0, source)
		}

		template = &Template{
			name:         name,
			source:       source,
			nodes:        nodes,
			env:          e.environment,
			engine:       e, // Add reference to the engine
			loader:       sourceLoader,
			lastModified: lastModified,
		}

		// Successfully loaded template
		break
	}

	// If we failed to load the template from any loader
	if template == nil {
		// If we have collected errors from loaders, include them in the error message
		if len(loaderErrors) > 0 {
			errorDetails := strings.Builder{}
			errorDetails.WriteString(fmt.Sprintf("Template '%s' not found. Tried %d loaders:\n", name, len(loaderErrors)))

			for i, err := range loaderErrors {
				errorDetails.WriteString(fmt.Sprintf("  %d) %s\n", i+1, err.Error()))
			}

			LogError(ErrTemplateNotFound, errorDetails.String())
			return nil, fmt.Errorf("%w: %s", ErrTemplateNotFound, errorDetails.String())
		}

		LogError(ErrTemplateNotFound, fmt.Sprintf("Template '%s' not found. No loaders configured.", name))
		return nil, fmt.Errorf("%w: '%s'", ErrTemplateNotFound, name)
	}

	// Only cache if caching is enabled
	if e.environment.cache {
		e.mu.Lock()
		e.templates[name] = template
		e.mu.Unlock()
	}

	return template, nil
}

// loadRelative loads a template named inside the template from (extends,
// include, import, from). A name starting with "./" or "../" is resolved
// against the directory of from first, then tried as given.
func (e *Engine) loadRelative(from *Template, name string) (*Template, error) {
	if from == nil || from.name == "" || !(strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../")) {
		return e.Load(name)
	}

	resolved := filepath.Join(filepath.Dir(from.name), name)
	template, err := e.Load(resolved)
	// Only fall back to the name as given when the resolved one was not found
	if err != nil && errors.Is(err, ErrTemplateNotFound) && resolved != name {
		return e.Load(name)
	}
	return template, err
}

// loadTemplate loads the template a template expression (extends, include,
// embed) names, relative to the current one. A list names candidates, as
// in Twig: the first that exists is loaded.
func (ctx *RenderContext) loadTemplate(name interface{}) (*Template, error) {
	var names []string
	switch list := name.(type) {
	case *Template:
		if err := ctx.checkTags(list); err != nil {
			return nil, err
		}
		return list, nil
	case []string:
		names = list
	case []interface{}:
		names = make([]string, len(list))
		for i, item := range list {
			names[i] = ctx.ToString(item)
		}
	default:
		return ctx.loadRelative(ctx.lastLoadedTemplate, ctx.ToString(name))
	}
	for _, candidate := range names {
		template, err := ctx.loadRelative(ctx.lastLoadedTemplate, candidate)
		if err == nil || !errors.Is(err, ErrTemplateNotFound) {
			return template, err
		}
	}
	return nil, fmt.Errorf("%w: none of '%s'", ErrTemplateNotFound, strings.Join(names, "', '"))
}

// RegisterString registers a template from a string source
func (e *Engine) RegisterString(name string, source string) error {
	parser := &Parser{env: e.environment}
	nodes, err := parser.Parse(source)
	if err != nil {
		return err
	}

	// String templates have no loader since they're not loaded from a file
	e.RegisterTemplate(name, &Template{
		name:   name,
		source: source,
		nodes:  nodes,
		env:    e.environment,
		engine: e,
	})

	return nil
}

// GetEnvironment returns the engine's environment
func (e *Engine) GetEnvironment() *Environment {
	return e.environment
}

// IsDebugEnabled returns true if debug mode is enabled
func (e *Engine) IsDebugEnabled() bool {
	return e.environment.debug
}

// IsCacheEnabled returns true if caching is enabled
func (e *Engine) IsCacheEnabled() bool {
	return e.environment.cache
}

// IsAutoReloadEnabled returns true if auto-reload is enabled
func (e *Engine) IsAutoReloadEnabled() bool {
	return e.autoReload
}

// GetCachedTemplateCount returns the number of templates in the cache
func (e *Engine) GetCachedTemplateCount() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.templates)
}

// GetCachedTemplateNames returns a list of template names in the cache
func (e *Engine) GetCachedTemplateNames() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	names := make([]string, 0, len(e.templates))
	for name := range e.templates {
		names = append(names, name)
	}
	return names
}

// RegisterTemplate directly registers a pre-built template
func (e *Engine) RegisterTemplate(name string, template *Template) {
	// Set the lastModified timestamp if it's not already set
	if template.lastModified == 0 {
		template.lastModified = time.Now().UnixNano()
	}

	// Registered templates are kept even when caching is disabled: no
	// loader could load them again
	e.mu.Lock()
	e.templates[name] = template
	e.mu.Unlock()
}

// CompileTemplate compiles a template for faster rendering
func (e *Engine) CompileTemplate(name string) (*CompiledTemplate, error) {
	template, err := e.Load(name)
	if err != nil {
		return nil, err
	}

	// Compile the template
	return CompileTemplate(template)
}

// RegisterCompiledTemplate registers a compiled template with the engine
func (e *Engine) RegisterCompiledTemplate(compiled *CompiledTemplate) error {
	if compiled == nil {
		return errors.New("cannot register nil compiled template")
	}

	// Load the template from the compiled representation
	template, err := LoadFromCompiled(compiled, e.environment, e)
	if err != nil {
		return err
	}

	// Register the template
	e.RegisterTemplate(compiled.Name, template)

	return nil
}

// LoadFromCompiledData loads a template from serialized compiled data
func (e *Engine) LoadFromCompiledData(data []byte) error {
	// Deserialize the compiled template
	compiled, err := DeserializeCompiledTemplate(data)
	if err != nil {
		return err
	}

	// Register the compiled template
	return e.RegisterCompiledTemplate(compiled)
}

// dynamicName is a callable name with a *, as Twig: the * matches any part
// of a name used in a template, which the callable gets as an argument
type dynamicName struct {
	name    string
	pattern *regexp.Regexp
}

// addDynamic adds name to names when it has a *
func addDynamic(names []dynamicName, name string) []dynamicName {
	if !strings.Contains(name, "*") {
		return names
	}
	for _, d := range names {
		if d.name == name {
			return names
		}
	}
	pattern := regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(name), `\*`, "(.*?)") + "$")
	return append(names, dynamicName{name, pattern})
}

// hasDynamic reports whether a dynamic name matches name
func hasDynamic(names []dynamicName, name string) bool {
	for _, d := range names {
		if d.pattern.MatchString(name) {
			return true
		}
	}
	return false
}

// matchDynamic returns the first dynamic name matching name, and the parts
// its stars match
func matchDynamic(names []dynamicName, name string) (string, []interface{}) {
	for _, d := range names {
		if m := d.pattern.FindStringSubmatch(name); m != nil {
			parts := make([]interface{}, len(m)-1)
			for i, s := range m[1:] {
				parts[i] = s
			}
			return d.name, parts
		}
	}
	return "", nil
}

// AddFilter registers a custom filter function. A * in its name matches any
// part of a name, as Twig: the filter *_path used as foo_path gets the
// value, "foo" and then its arguments.
func (e *Engine) AddFilter(name string, filter FilterFunc) {
	if e.environment.customFilters == nil {
		e.environment.customFilters = map[string]bool{}
	}
	e.environment.customFilters[name] = true
	// Go code gets a hash as a map
	e.addFilter(name, func(value interface{}, args ...interface{}) (interface{}, error) {
		return filter(goValue(value), goArgs(args)...)
	})
}

func (e *Engine) addFilter(name string, filter FilterFunc) {
	e.environment.filters[name] = filter
	e.environment.dynamicFilters = addDynamic(e.environment.dynamicFilters, name)
}

// AddFunction registers a custom function. A * in its name matches any part
// of a name, as Twig: the function *_path used as foo_path gets "foo" and
// then its arguments.
func (e *Engine) AddFunction(name string, function FunctionFunc) {
	if e.environment.customFunctions == nil {
		e.environment.customFunctions = map[string]bool{}
	}
	e.environment.customFunctions[name] = true
	// Go code gets a hash as a map
	e.addFunction(name, func(args ...interface{}) (interface{}, error) {
		return function(goArgs(args)...)
	})
}

func (e *Engine) addFunction(name string, function FunctionFunc) {
	e.environment.functions[name] = function
	e.environment.dynamicFunctions = addDynamic(e.environment.dynamicFunctions, name)
}

// AddTest registers a custom test function. A * in its name matches any part
// of a name, as Twig: the test *_ok used as foo_ok gets the value, "foo"
// and then its arguments.
func (e *Engine) AddTest(name string, test TestFunc) {
	// Go code gets a hash as a map
	e.addTest(name, func(value interface{}, args ...interface{}) (bool, error) {
		return test(goValue(value), goArgs(args)...)
	})
}

func (e *Engine) addTest(name string, test TestFunc) {
	e.environment.tests[name] = test
	e.environment.dynamicTests = addDynamic(e.environment.dynamicTests, name)
}

// AddGlobal adds a global variable to the template environment
func (e *Engine) AddGlobal(name string, value interface{}) {
	e.environment.globals[name] = value
}

// AddExtension registers a Twig extension
func (e *Engine) AddExtension(extension Extension) {
	e.environment.extensions = append(e.environment.extensions, extension)

	// Register all filters, functions and tests from the extension, in name
	// order: when two dynamic names match a name, the same one wins each run
	// The core ones read hashes; any other is Go code that gets a hash as a map
	addFilter, addFunction, addTest := e.AddFilter, e.AddFunction, e.AddTest
	if _, core := extension.(*CoreExtension); core {
		addFilter, addFunction, addTest = e.addFilter, e.addFunction, e.addTest
	}
	filters := extension.GetFilters()
	for _, name := range slices.Sorted(maps.Keys(filters)) {
		addFilter(name, filters[name])
	}
	functions := extension.GetFunctions()
	for _, name := range slices.Sorted(maps.Keys(functions)) {
		addFunction(name, functions[name])
	}
	tests := extension.GetTests()
	for _, name := range slices.Sorted(maps.Keys(tests)) {
		addTest(name, tests[name])
	}

	// Register all operators from the extension
	for name, operator := range extension.GetOperators() {
		e.environment.operators[name] = operator
	}

	// Initialize the extension
	extension.Initialize(e)
}

// CreateExtension creates a new custom extension with the given name
func (e *Engine) CreateExtension(name string) *CustomExtension {
	extension := &CustomExtension{
		Name:      name,
		Filters:   make(map[string]FilterFunc),
		Functions: make(map[string]FunctionFunc),
		Tests:     make(map[string]TestFunc),
		Operators: make(map[string]OperatorFunc),
	}

	return extension
}

// AddFilterToExtension adds a filter to a custom extension
func (e *Engine) AddFilterToExtension(extension *CustomExtension, name string, filter FilterFunc) {
	if extension.Filters == nil {
		extension.Filters = make(map[string]FilterFunc)
	}
	extension.Filters[name] = filter
}

// AddFunctionToExtension adds a function to a custom extension
func (e *Engine) AddFunctionToExtension(extension *CustomExtension, name string, function FunctionFunc) {
	if extension.Functions == nil {
		extension.Functions = make(map[string]FunctionFunc)
	}
	extension.Functions[name] = function
}

// AddTestToExtension adds a test to a custom extension
func (e *Engine) AddTestToExtension(extension *CustomExtension, name string, test TestFunc) {
	if extension.Tests == nil {
		extension.Tests = make(map[string]TestFunc)
	}
	extension.Tests[name] = test
}

// RegisterExtension creates, configures and registers a custom extension
func (e *Engine) RegisterExtension(name string, config func(*CustomExtension)) {
	extension := e.CreateExtension(name)
	if config != nil {
		config(extension)
	}
	e.AddExtension(extension)
}

// NewTemplate creates a new template with the given parameters
func (e *Engine) NewTemplate(name string, source string, nodes Node) *Template {
	return &Template{
		name:         name,
		source:       source,
		nodes:        nodes,
		env:          e.environment,
		engine:       e,
		lastModified: time.Now().Unix(),
		loader:       nil,
	}
}

// ParseTemplate parses a template string
func (e *Engine) ParseTemplate(source string) (*Template, error) {
	// Use the override Parse function if it's set (for testing)
	if e.Parse != nil {
		return e.Parse(source)
	}

	parser := &Parser{env: e.environment}
	nodes, err := parser.Parse(source)
	if err != nil {
		return nil, err
	}

	template := &Template{
		source:       source,
		nodes:        nodes,
		env:          e.environment,
		engine:       e,
		lastModified: time.Now().Unix(),
		loader:       nil,
	}

	return template, nil
}

// Render renders a template with the given context
func (t *Template) Render(context map[string]interface{}) (string, error) {
	// Get a string buffer from the pool
	buf := NewStringBuffer()
	defer buf.Release()

	err := t.RenderTo(buf, context)
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}

// RenderTo renders a template to a writer
func (t *Template) RenderTo(w io.Writer, context map[string]interface{}) error {
	// Get a render context from the pool
	ctx := NewRenderContext(t.env, context, t.engine)

	// Set the template as the lastLoadedTemplate for relative path resolution
	ctx.lastLoadedTemplate = t

	// Debug logging only when enabled
	if debugger.enabled {
		LogDebug("Rendering template '%s'", t.name)
	}

	// Ensure the context is returned to the pool
	defer ctx.Release()

	// The template's nodes are shared by every render (and by the cache),
	// so they must never be released here.
	return t.nodes.Render(w, ctx)
}

// Compile compiles the template to a CompiledTemplate
func (t *Template) Compile() (*CompiledTemplate, error) {
	return CompileTemplate(t)
}

// SaveCompiled serializes the compiled template to a byte array
func (t *Template) SaveCompiled() ([]byte, error) {
	// Compile the template
	compiled, err := t.Compile()
	if err != nil {
		return nil, err
	}

	// Serialize the compiled template
	return SerializeCompiledTemplate(compiled)
}

// GetBlock finds a block in the template by name
func (t *Template) GetBlock(name string) (*BlockNode, bool) {
	// If the template has no nodes, return false
	if t.nodes == nil {
		return nil, false
	}

	// Find blocks in the template
	switch rootNode := t.nodes.(type) {
	case *RootNode:
		// Search through all nodes in the root
		for _, node := range rootNode.Children() {
			if blockNode, ok := node.(*BlockNode); ok {
				if blockNode.name == name {
					return blockNode, true
				}
			}
		}
	}

	// No matching block found
	return nil, false
}

// StringBuffer is a simple buffer for string building
type StringBuffer struct {
	buf bytes.Buffer
}

// stringBufferPool is a sync.Pool for StringBuffer objects
var stringBufferPool = sync.Pool{
	New: func() interface{} {
		return &StringBuffer{}
	},
}

// NewStringBuffer gets a StringBuffer from the pool
func NewStringBuffer() *StringBuffer {
	buffer := stringBufferPool.Get().(*StringBuffer)
	buffer.buf.Reset() // Clear any previous content
	return buffer
}

// Release returns the StringBuffer to the pool
func (b *StringBuffer) Release() {
	stringBufferPool.Put(b)
}

// Write implements io.Writer
func (b *StringBuffer) Write(p []byte) (n int, err error) {
	return b.buf.Write(p)
}

// String returns the buffer's contents as a string
func (b *StringBuffer) String() string {
	return b.buf.String()
}
