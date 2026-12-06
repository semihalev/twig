# Twig

<p align="center">
  <img src="twig.svg" alt="Twig Logo" width="150" height="180">
</p>

<p align="center">
  <a href="https://goreportcard.com/report/github.com/semihalev/twig"><img src="https://goreportcard.com/badge/github.com/semihalev/twig?style=flat-square" alt="Go Report Card"></a>
  <a href="https://pkg.go.dev/github.com/semihalev/twig"><img src="https://img.shields.io/badge/go.dev-reference-007d9c?style=flat-square" alt="go.dev reference"></a>
  <a href="https://github.com/semihalev/twig/releases"><img src="https://img.shields.io/github/v/release/semihalev/twig?style=flat-square" alt="GitHub release"></a>
  <a href="https://github.com/semihalev/twig/blob/master/LICENSE"><img src="https://img.shields.io/github/license/semihalev/twig?style=flat-square" alt="License"></a>
</p>

<p align="center">
  A fast, memory-efficient Twig template engine implementation for Go.<br>
  Renders templates as Twig 3 for PHP does, in a Go-native way.
</p>

Twig for Go is a comprehensive template engine that implements the Twig syntax popularized in PHP, but designed specifically for Go applications. It renders a template as Twig 3 does: the same output, the same errors and the same syntax. Run with strict variables, 447 of the 475 template fixtures of Twig 3.31 pass. It offers template inheritance, macros, autoescaping, a sandbox, filters and more, with few allocations. Whether you're building a website, API responses, or any text generation system, Twig makes template management elegant and maintainable.

## Why Choose Twig?

- **Twig Compatible**: Templates written for Twig 3 render the same; see [Compatibility](#compatibility)
- **Performance**: About 2× faster than Go's `html/template` on the benchmark templates
- **Memory Efficiency**: Allocates about 70% fewer bytes than Go's `html/template` while rendering the same page
- **Powerful Features**: Template inheritance, macros, filters, and imports create a robust ecosystem for template reuse
- **Developer Friendly**: Clean, readable syntax with clear error messages that help debug template issues
- **Zero Dependencies**: No external Go dependencies means easy integration in any project
- **Production Ready**: Template caching, compilation, and development mode provide flexibility for all environments

## Table of Contents

- [Features](#features)
- [Installation](#installation)
- [Basic Usage](#basic-usage)
- [Supported Twig Syntax](#supported-twig-syntax)
- [Autoescaping and Strict Variables](#autoescaping-and-strict-variables)
- [Filter Support](#filter-support)
- [Custom Filter and Function Registration](#custom-filter-and-function-registration)
- [Macros and Reusability](#macros-and-reusability)
- [Development Mode and Caching](#development-mode-and-caching)
- [Debugging and Error Handling](#debugging-and-error-handling)
- [String Escape Sequences](#string-escape-sequences)
- [Whitespace Handling](#whitespace-handling)
- [Performance](#performance)
- [Examples](#examples)
- [Template Compilation](#template-compilation)
- [Installation Requirements](#installation-requirements)
- [Running Tests](#running-tests)
- [Compatibility](#compatibility)
- [Versioning Policy](#versioning-policy)
- [Security Considerations](#security-considerations)
- [Contributing](#contributing)
- [Security: Sandbox Mode](#security-sandbox-mode)
- [Parent Function](#parent-function)
- [Roadmap](#roadmap)
- [Community & Support](#community--support)
- [License](#license)

## Features

- Zero-allocation rendering where possible
- Twig 3 syntax and output, checked against Twig's own template fixtures
- Macros, imports, includes, embeds and horizontal reuse (`use`)
- Template inheritance
- HTML autoescaping on by default, and strict variables as an option
- Sandbox mode with a security policy for tags, filters and functions
- Extensible with filters, functions, tests, and operators
- Multiple loader types (filesystem, in-memory, compiled)
- Template compilation for maximum performance
- Whitespace control features (trim modifiers)
- Compatible with Go's standard library interfaces
- Memory pooling for improved performance
- Attribute caching to reduce reflection overhead
- Detailed error reporting and debugging tools
- Thread-safe and concurrency optimized
- Robust escape sequence handling in string literals

## Installation

```bash
go get github.com/semihalev/twig
```

## Basic Usage

```go
package main

import (
    "fmt"
    "github.com/semihalev/twig"
    "os"
)

func main() {
    // Create a new Twig engine
    engine := twig.New()
    
    // Add a template loader
    loader := twig.NewFileSystemLoader([]string{"./templates"})
    engine.RegisterLoader(loader)
    
    // Render a template
    context := map[string]interface{}{
        "name": "World",
        "items": []string{"apple", "banana", "orange"},
    }
    
    // Render to a string
    result, err := engine.Render("index.twig", context)
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
    
    fmt.Println(result)
    
    // Or render directly to a writer
    err = engine.RenderTo(os.Stdout, "index.twig", context)
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
}
```

## Supported Twig Syntax

- Variable printing: `{{ variable }}`, `{{ user.name }}`, `{{ user['name'] }}`, `{{ user?.address?.city }}`
- Comments: `{# comment #}`, and `# comment` to the end of the line inside an expression
- Filters: `{{ variable|filter }}`, `{{ name|default('Guest')|upper }}`
- Functions: `{{ function(args) }}`, with named arguments: `{{ range(low: 1, high: 5) }}`
- Literals: strings with interpolation (`"Hello #{name}"`), numbers, `true`, `false`, `null`, sequences `[1, 2, 3]` and hashes `{ a: 1, (key): 2 }`
- Spread: `[...a, ...b]`, `{ ...defaults, ...options }` and `fn(...args)`
- Arrow functions: `items|filter(i => i.active)|map(i => i.name)`
- Operators:
  - Math: `+`, `-`, `*`, `/`, `//`, `%`, `**`
  - Comparison: `==`, `!=`, `===`, `!==`, `<`, `>`, `<=`, `>=`, `<=>`
  - Logic: `and`, `or`, `xor`, `not`, and the bitwise `b-and`, `b-or`, `b-xor`
  - Strings and sequences: `~`, `..`, `in`, `not in`, `matches`, `starts with`, `ends with`, `has some`, `has every`
  - Conditionals: `a ? b : c`, `a ?: b`, `a ?? b`
  - Tests: `is` and `is not`, as `{% if x is defined %}` or `{% if n is divisible by(3) %}`
- Assignment: `{% set a = 1 %}`, `{% set a, b = 1, 2 %}`, the block form `{% set html %}...{% endset %}`, and `{% do [a, b] = pair %}`
- Control structures: `{% if %}`/`{% elseif %}`/`{% else %}`, and `{% for %}` with `loop`, keys and `else`
- Template inheritance: `{% extends %}`, `{% block %}`, `parent()`, `block()`, and `{% use %}`
- Includes: `{% include %}` and `include()`, with `with`, `only`, `ignore missing` and template lists; `{% embed %}`; `source()`
- Macros: `{% macro name(args) %}...{% endmacro %}`, `{% import "template.twig" as alias %}` and `{% from "template.twig" import macro1, macro2 as alias %}`
- Scopes: `{% with %}`
- Escaping: `{% autoescape %}`, `|escape`, `|raw`
- Filters on blocks: `{% apply upper|trim %}...{% endapply %}`
- Verbatim content: `{% verbatim %}...{% endverbatim %}`
- Other tags: `{% sandbox %}`, `{% guard %}`, `{% deprecated %}`, `{% types %}`, `{% flush %}`, `{% do %}`, `{% spaceless %}`
- Whitespace control: `{{- ... -}}`, `{%~ ... ~%}`
- String escape sequences: `\n`, `\"`, `\\`, `\{`, etc.

## Autoescaping and Strict Variables

As in Twig, every printed value is HTML escaped by default (a string literal written in the template is not):

```twig
{% set html = '<b>bold</b>' %}
{{ html }}                                             {# Output: &lt;b&gt;bold&lt;/b&gt; #}
{{ html|raw }}                                         {# Output: <b>bold</b> #}
{% set path = 'a/b' %}
{% autoescape 'js' %}{{ path }}{% endautoescape %}     {# Output: a\/b #}
{% autoescape false %}{{ html }}{% endautoescape %}    {# Output: <b>bold</b> #}
```

`|raw` marks a value safe only where it is printed: `{% set s = x|raw %}{{ s }}` is escaped. To pass trusted HTML from Go, give a `twig.SafeString`. To turn autoescaping off for the whole engine:

```go
engine.SetAutoescape(false)
```

By default an undefined variable, attribute or item prints nothing. With strict variables, as Twig's `strict_variables`, it is an error, except where `is defined`, `??` or `default` asks for it:

```go
engine.SetStrictVars(true)
```

```twig
{{ missing }}                    {# error: variable "missing" does not exist at line 1 #}
{{ missing ?? 'fallback' }}      {# Output: fallback #}
{{ missing|default('none') }}    {# Output: none #}
{% if missing is defined %}yes{% else %}no{% endif %}  {# Output: no #}
```

## Filter Support

Twig filters allow you to modify variables and expressions. Filters are applied using the pipe (`|`) character:

```twig
{{ 'hello'|upper }}
```

### Supported Filters

The filters give the results Twig's PHP filters give:

- `upper`, `lower`, `capitalize`, `title`: Change the case of a string
- `trim`: Removes whitespace, or the given characters, from one or both sides of a string
- `slice`: Extracts a slice of a string, sequence or hash
- `default`: Returns a default value if the variable is undefined, null or empty
- `join`: Joins items with a delimiter, and an optional last delimiter
- `split`: Splits a string by a delimiter, or into chunks
- `length` / `count`: Returns the length of a string, sequence, hash or countable value
- `replace`: Replaces substrings, given as a hash: `'hello'|replace({'e': 'a'})`
- `format`: Formats a string as PHP's `sprintf`
- `escape` / `e`: Escapes for the `html`, `js`, `css`, `url` or `html_attr` strategy
- `raw`: Marks the value as safe (no escaping)
- `first`, `last`: Return the first or last item of a sequence, or character of a string
- `reverse`, `shuffle`: Reverse or shuffle a string, sequence or hash
- `sort`: Sorts a sequence or hash, keeping keys, optionally with an arrow function
- `keys`: Returns the keys of a sequence or hash
- `merge`: Merges sequences or hashes
- `batch`: Splits a sequence into chunks of a given size, filling the last one
- `column`: Returns the values of one key of each item
- `map`, `filter`, `reduce`, `find`: Apply an arrow function to the items
- `invoke`: Calls an arrow function with arguments
- `date`, `date_modify`: Format or change a date, with PHP's format characters
- `number_format`, `abs`, `round`: Format and round numbers
- `json_encode`: Encodes a value as JSON, as PHP's `json_encode`
- `url_encode`: Encodes a string or a hash as a URL query
- `convert_encoding`: Converts a string from one charset to another
- `striptags`: Strips HTML tags from a string
- `nl2br`: Inserts HTML line breaks before newlines
- `spaceless`: Removes whitespace between HTML tags

### Supported Functions

- `range(low, high, step)`: A sequence of numbers or letters, as `low..high`
- `max`, `min`: The largest or smallest value, compared as PHP compares
- `random`: A random number, character or item
- `cycle(values, position)`: The value at a position, cycling
- `date`: A date from a string, a timestamp or now
- `constant`: The value of a PHP constant such as `PHP_EOL`, `PHP_INT_MAX` or `M_PI`
- `attribute(object, name)`: An attribute with a dynamic name
- `include`, `source`, `block`, `parent`: Render or read other templates and blocks
- `template_from_string`: A template made from a string, to include or extend
- `dump`: Prints its arguments for debugging

### Supported Tests

`defined`, `empty`, `null` / `none`, `even`, `odd`, `iterable`, `sequence`, `mapping`, `same as`, `divisible by`, `constant`, `true`, used as `{% if x is not empty %}`. The operators `in`, `matches`, `starts with` and `ends with` compare strings and sequences.

### Filter Usage Examples

**Basic filters:**
```twig
{{ 'hello'|upper }}                          {# Output: HELLO #}
{{ name|capitalize }}                        {# Output: Name #}
{{ 'hello world'|split(' ')|first }}         {# Output: hello #}
```

**Filters with arguments:**
```twig
{{ 'hello world'|slice(0, 5) }}              {# Output: hello #}
{{ [1, 2, 3]|join('-') }}                    {# Output: 1-2-3 #}
{{ 'hello'|replace({'e': 'a'}) }}            {# Output: hallo #}
```

**Chained filters:**
```twig
{{ 'hello'|upper|trim }}                     {# Output: HELLO #}
{{ ['a', 'b', 'c']|join(', ')|upper }}       {# Output: A, B, C #}
```

**Filters in expressions:**
```twig
{{ (name|capitalize) ~ ' ' ~ (greeting|upper) }}
{% if name|length > 3 %}long{% else %}short{% endif %}
```

## Custom Filter and Function Registration

Twig allows you to register custom filters and functions to extend its functionality.

### Adding Custom Filters

```go
// Create a new Twig engine
engine := twig.New()

// Add a simple filter that reverses words in a string
engine.AddFilter("reverse_words", func(value interface{}, args ...interface{}) (interface{}, error) {
    words := strings.Fields(fmt.Sprint(value))
    
    // Reverse the order of words
    for i, j := 0, len(words)-1; i < j; i, j = i+1, j-1 {
        words[i], words[j] = words[j], words[i]
    }
    
    return strings.Join(words, " "), nil
})

// Use it in a template
template, _ := engine.ParseTemplate("{{ 'hello world'|reverse_words }}")
result, _ := template.Render(nil)
// Result: "world hello"
```

A filter's result is escaped when printed, as any value. To return trusted HTML, return a `twig.SafeString`.

### Adding Custom Functions

```go
// Add a custom function that repeats a string n times
engine.AddFunction("repeat", func(args ...interface{}) (interface{}, error) {
    if len(args) < 2 {
        return "", nil
    }
    
    count, ok := args[1].(int)
    if !ok {
        return "", fmt.Errorf("repeat: count must be an integer")
    }
    
    return strings.Repeat(fmt.Sprint(args[0]), count), nil
})

// Use it in a template
template, _ := engine.ParseTemplate("{{ repeat('abc', 3) }}")
result, _ := template.Render(nil)
// Result: "abcabcabc"
```

### Creating a Custom Extension

You can also create a custom extension with multiple filters and functions:

```go
// Create and register a custom extension
engine.RegisterExtension("my_extension", func(ext *twig.CustomExtension) {
    // Add a filter
    ext.Filters["scramble"] = func(value interface{}, args ...interface{}) (interface{}, error) {
        runes := []rune(fmt.Sprint(value))
        rand.Shuffle(len(runes), func(i, j int) {
            runes[i], runes[j] = runes[j], runes[i]
        })
        return string(runes), nil
    }
    
    // Add a function
    ext.Functions["add"] = func(args ...interface{}) (interface{}, error) {
        if len(args) < 2 {
            return 0, nil
        }
        
        a, okA := args[0].(int)
        b, okB := args[1].(int)
        if !okA || !okB {
            return nil, fmt.Errorf("add: arguments must be integers")
        }
        
        return a + b, nil
    }
})
```

## Macros and Reusability

Twig macros are a powerful way to create reusable templates and components. They work like functions that can output template content.

### Defining Macros

Macros are defined using the `{% macro %}` tag:

```twig
{% macro input(name, value = '', type = 'text') %}
    <input type="{{ type }}" name="{{ name }}" value="{{ value|e }}" />
{% endmacro %}
```

### Using Macros

Once defined, macros can be used directly in the same template:

```twig
{{ input('username', 'johndoe') }}
{{ input('password', '', 'password') }}
{{ input('submit', 'Login', 'submit') }}
```

### Macros with Default Parameters

Macros can have default parameter values:

```twig
{% macro button(text, type = 'button', class = 'btn') %}
    <button type="{{ type }}" class="{{ class }}">{{ text }}</button>
{% endmacro %}

{# Using with defaults #}
{{ button('Click Me') }}

{# Overriding defaults #}
{{ button('Submit', 'submit', 'btn btn-primary') }}
```

### Importing Macros from Other Templates

Macros can be defined in one template and imported into another:

```twig
{# In forms.twig #}
{% macro input(name, value = '', type = 'text') %}
    <input type="{{ type }}" name="{{ name }}" value="{{ value|e }}" />
{% endmacro %}

{# In template.twig #}
{% import "forms.twig" as forms %}

{{ forms.input('username') }}
```

### Nested Macros

Macros can call other macros:

```twig
{% macro field(name, value = '', type = 'text', label = '') %}
    <div class="field">
        {% if label %}
            <label for="{{ name }}">{{ label }}</label>
        {% endif %}
        {{ input(name, value, type) }}
    </div>
{% endmacro %}

{% macro input(name, value = '', type = 'text') %}
    <input type="{{ type }}" name="{{ name }}" value="{{ value|e }}" />
{% endmacro %}

{{ field('username', user.username, 'text', 'Username') }}
```

### Macro Variable Scope

Macros have their own variable scope, separate from the template that calls them:

```twig
{% set name = 'Global' %}

{% macro greet(name = 'Default') %}
    {# This only sees the 'name' parameter, not the global 'name' #}
    Hello, {{ name }}!
{% endmacro %}

{{ greet() }}                 {# Output: Hello, Default! #}
{{ greet('Local') }}          {# Output: Hello, Local! #}
{{ name }}                    {# Output: Global #}
```

To access the template's context from within a macro, pass the special `_context` variable:

```twig
{% macro listItems(items, _context) %}
    {% for item in items %}
        <li>{{ item }} (from {{ _context.templateName }})</li>
    {% endfor %}
{% endmacro %}

{% set templateName = 'product-list' %}
{{ listItems(products, _context) }}
```

### Self-Referencing with _self

You can reference macros from the same template using the `_self` variable:

```twig
{% macro input(name, value) %}<input name="{{ name }}" value="{{ value }}">{% endmacro %}
{% macro form(action) %}
    <form action="{{ action }}">
        {{ _self.input('username', '') }}
        <button type="submit">Submit</button>
    </form>
{% endmacro %}

{{ _self.form('/submit') }}
```

### Organizing Macro Libraries

For larger applications, organize macros into component libraries:

```twig
{# components/forms.twig #}
{% macro input(name, value = '') %}...{% endmacro %}
{% macro textarea(name, value = '') %}...{% endmacro %}

{# components/layout.twig #}
{% macro card(title, content) %}...{% endmacro %}
{% macro panel(title, content) %}...{% endmacro %}

{# template.twig #}
{% import "components/forms.twig" as forms %}
{% import "components/layout.twig" as layout %}

{{ layout.card('Login', forms.input('username')) }}
```

### Error Handling in Macros

Common errors to watch for:

1. **Undefined macros**: Ensure macros are defined before calling them
2. **Parameter mismatches**: Check parameter names and types
3. **Scope issues**: Remember macros can't access parent scope without explicitly passing context

When debugging, enable debug mode to get detailed error messages:

```go
engine.SetDebug(true)
```

### Performance Considerations

According to our benchmarks, imported macros perform about 14% better than direct macro usage due to optimizations in the caching system:

| Macro Usage Type | Time (µs/op) | Relative Performance |
|------------------|--------------|----------------------|
| Direct           | 2.63         | 1.00x                |
| Imported         | 2.26         | 0.86x (14% faster)   |
| Nested           | 2.33         | 0.89x (11% faster)   |

For high-performance applications:
- Prefer imported macros over direct macro usage
- Group related macros in dedicated template files
- Use the import cache efficiently by importing each macro file once

## Development Mode and Caching

Twig provides several options to control template caching and debug behavior:

```go
// Create a new Twig engine
engine := twig.New()

// Enable development mode (enables debug, enables auto-reload, disables caching)
engine.SetDevelopmentMode(true)

// Or control individual settings
engine.SetDebug(true)        // Enable debug mode
engine.SetCache(false)       // Disable template caching
engine.SetAutoReload(true)   // Enable template auto-reloading
```

### Development Mode

When development mode is enabled:
- Template caching is disabled, ensuring you always see the latest changes
- Auto-reload is enabled, which will check for template modifications
- Debug mode is enabled for more detailed error messages

This is ideal during development to avoid having to restart your application when templates change.

### Auto-Reload & Template Modification Checking

The engine can automatically detect when template files change on disk and reload them:

```go
// Enable auto-reload to detect template changes
engine.SetAutoReload(true)
```

When auto-reload is enabled:
1. The engine tracks the last modification time of each template
2. When a template is requested, it checks if the file has been modified
3. If the file has changed, it automatically reloads the template
4. If the file hasn't changed, it uses the cached version (if caching is enabled)

This provides the best of both worlds:
- Fast performance (no unnecessary file system access for unchanged templates)
- Always up-to-date content (automatic reload when templates change)

### Production Mode

By default, Twig runs in production mode:
- Template caching is enabled for maximum performance
- Auto-reload is disabled to avoid unnecessary file system checks
- Debug mode is disabled to reduce overhead

## Debugging and Error Handling

Twig provides enhanced error reporting and debugging tools to help during development:

```go
// Enable debug mode
engine.SetDebug(true)

// Set custom debug level for more detailed logging
twig.SetDebugLevel(twig.DebugVerbose) // Options: DebugOff, DebugError, DebugWarning, DebugInfo, DebugVerbose

// Redirect debug output to a file
logFile, _ := os.Create("twig_debug.log")
twig.SetDebugWriter(logFile)
```

### Debug Features

When debug is enabled, you get:
- **Enhanced Error Messages**: Includes template name, line number, and source context
- **Performance Tracing**: Log rendering times for templates and template sections
- **Variable Inspection**: Log template variable values and types
- **Hierarchical Error Reporting**: Proper error propagation through template inheritance

Example error output:
```
Error in template 'user_profile.twig' at line 45, column 12: 
undefined variable "user"
Line 45: <h1>Welcome, {{ user.name }}!</h1>
                        ^
```

### Error Handling Best Practices

```go
// Render with proper error handling
result, err := engine.Render("template.twig", context)
if err != nil {
    // Enhanced errors with full context
    fmt.Printf("Rendering failed: %v\n", err)
    return
}
```

## String Escape Sequences

Twig supports standard string escape sequences to include special characters in string literals:

```twig
{{ "Line with \n a newline character" }}
{{ "Quotes need escaping: \"quoted text\"" }}
{{ "Use \\ for a literal backslash" }}
{{ "Escape Twig syntax: \{\{ this is not a variable \}\}" }}
```

The following escape sequences are supported:
- `\n`: Newline
- `\r`: Carriage return
- `\t`: Tab
- `\"`: Double quote
- `\'`: Single quote
- `\\`: Backslash
- `\{`: Left curly brace (to avoid being interpreted as Twig syntax)
- `\}`: Right curly brace (to avoid being interpreted as Twig syntax)

This is particularly useful in JavaScript blocks or when you need to include literal braces in your output.

## Whitespace Handling

Twig templates can have significant whitespace that affects the rendered output. This implementation supports the following mechanism for controlling whitespace:

### Apply Tag

The `apply` tag allows you to apply a filter to an entire block of template content:

```twig
{% apply upper %}
    This text will be converted to uppercase.
    {{ variable }} will also be uppercase.
{% endapply %}
```

This is particularly useful for:
- Applying transformations to both static and dynamic content
- Handling complex HTML with the spaceless filter
- Creating consistent text formatting across multiple lines
- Processing content with custom filters

Example usages:

```twig
{# Remove whitespace between HTML tags #}
{% apply spaceless %}
    <div>
        <strong>Hello</strong>
    </div>
{% endapply %}

{# Result: <div><strong>Hello</strong></div> #}

{# Convert content to uppercase #}
{% apply upper %}
    Welcome, {{ user.name }}!
{% endapply %}

{# Replace content #}
{% apply replace({'e': 'a'}) %}
    Hello there
{% endapply %}
{# Result: Hallo thara #}
```

### Verbatim Tag

The `verbatim` tag allows you to output Twig syntax without it being processed:

```twig
{% verbatim %}
    This {{ will not be processed }} as a variable.
    {% if statements won't be executed %}
{% endverbatim %}
```

This is useful when:
- Displaying Twig syntax as part of documentation
- Including template examples in your output
- Working with JavaScript frameworks that use similar syntax (Vue.js, Angular, etc.)
- Creating code examples that include Twig syntax

### Whitespace Control

The whitespace control modifiers (`-` character) allow you to trim whitespace around tags:

```twig
<div>
    {{- greeting -}}     {# Removes whitespace before and after #}
</div>
```

Using these modifiers:
- `{{- ... }}`: Removes whitespace before the variable output
- `{{ ... -}}`: Removes whitespace after the variable output
- `{{- ... -}}`: Removes whitespace both before and after
- `{%- ... %}`: Removes whitespace before the block tag
- `{% ... -%}`: Removes whitespace after the block tag
- `{%- ... -%}`: Removes whitespace both before and after
- `{{~ ... ~}}`, `{%~ ... ~%}`: Remove spaces and tabs, but not newlines

As in Twig, the first newline after a `{% ... %}` tag or a comment is removed, so a tag alone on its line leaves no blank line.

This feature helps you create cleaner output, especially when generating HTML with proper indentation in templates but needing compact output for production.

## Performance

The library is designed with performance in mind:
- Minimal memory allocations
- Efficient parsing and rendering
- Memory pooling for frequently allocated objects
- Attribute caching to reduce reflection overhead
- Template caching
- Production/development mode toggle
- Optimized filter chain processing
- Thread-safe concurrent rendering

### Benchmark Results

Measured with `go run complex_comparison.go` in the `benchmark` directory (v1.1.0, Go 1.27, Apple M5):

| Engine      | Simple (µs/op) | Medium (µs/op) | Complex (µs/op) |
|-------------|----------------|----------------|-----------------|
| Twig        | 0.34           | 0.25           | 2.49            |
| Go Template | 0.86           | 0.71           | 5.42            |
| Pongo2      | 0.89           | 0.74           | 2.99            |
| Stick       | 4.26           | 12.69          | 45.93           |

For complex templates, Twig is:
- **2.2x faster** than Go's standard library
- **1.2x faster** than Pongo2
- **18x faster** than Stick

In `memory_benchmark.go`, Twig allocates about **70% fewer bytes** than Go's standard library (15.5 MB against 51.8 MB for 10,000 renders).

### Macro Performance

| Macro Usage Type | Time (µs/op) | Relative Performance |
|------------------|--------------|----------------------|
| Direct           | 2.63         | 1.00x                |
| Imported         | 2.26         | 0.86x (14% faster)   |
| Nested           | 2.33         | 0.89x (11% faster)   |

The programs in the [benchmark](benchmark/) directory reproduce these numbers.

## Examples

The repository includes several example applications demonstrating various features of Twig:

### Simple Example

A basic example showing how to use Twig templates:

```go
package main

import (
    "fmt"
    "github.com/semihalev/twig"
)

func main() {
    // Create a Twig engine
    engine := twig.New()
    
    // Load templates from memory
    template := "Hello, {{ name }}!"
    engine.RegisterString("greeting", template)
    
    // Render the template
    context := map[string]interface{}{
        "name": "World",
    }
    
    result, err := engine.Render("greeting", context)
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
    
    fmt.Println(result) // Output: Hello, World!
}
```

### Development Mode Example

```go
// From examples/development_mode/main.go
package main

import (
    "fmt"
    "github.com/semihalev/twig"
)

func main() {
    // Create a Twig engine with development mode enabled
    engine := twig.New()
    engine.SetDevelopmentMode(true)
    
    // Add a template loader
    loader := twig.NewFileSystemLoader([]string{"./templates"})
    engine.RegisterLoader(loader)
    
    // Render a template
    context := map[string]interface{}{
        "name": "Developer",
    }
    
    // Templates will auto-reload if changed
    result, err := engine.Render("hello.twig", context)
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
    
    fmt.Println(result)
}
```

### Custom Extensions Example

Example showing how to create custom Twig extensions:

```go
// From examples/custom_extensions/main.go
package main

import (
    "fmt"
    "github.com/semihalev/twig"
    "strings"
)

func main() {
    // Create a Twig engine
    engine := twig.New()
    
    // Register a custom extension
    engine.RegisterExtension("text_tools", func(ext *twig.CustomExtension) {
        // Add a filter to count words
        ext.Filters["word_count"] = func(value interface{}, args ...interface{}) (interface{}, error) {
            str, ok := value.(string)
            if !ok {
                return 0, nil
            }
            return len(strings.Fields(str)), nil
        }
        
        // Add a function to generate Lorem Ipsum text
        ext.Functions["lorem"] = func(args ...interface{}) (interface{}, error) {
            count := 5
            if len(args) > 0 {
                if c, ok := args[0].(int); ok {
                    count = c
                }
            }
            return strings.Repeat("Lorem ipsum dolor sit amet. ", count), nil
        }
    })
    
    // Use the custom extensions in a template
    template := `
    The following text has {{ text|word_count }} words:
    
    {{ text }}
    
    Generated text:
    {{ lorem(3) }}
    `
    
    engine.RegisterString("example", template)
    
    // Render the template
    context := map[string]interface{}{
        "text": "This is an example of a custom filter in action.",
    }
    
    result, err := engine.Render("example", context)
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
    
    fmt.Println(result)
}
```

### Macros Example

Example showing how to use macros for reusable UI components:

```go
// From examples/macros/main.go
package main

import (
    "fmt"
    "github.com/semihalev/twig"
    "os"
)

func main() {
    // Create a new Twig engine
    engine := twig.New()

    // Create template with macros
    macrosTemplate := `
    {# Define macros in a separate template #}
    {% macro input(name, value = '', type = 'text', size = 20) %}
      <input type="{{ type }}" name="{{ name }}" value="{{ value|e }}" size="{{ size }}">
    {% endmacro %}

    {% macro label(text, for = '') %}
      <label{% if for %} for="{{ for }}"{% endif %}>{{ text }}</label>
    {% endmacro %}
    `

    // Create a template that imports and uses macros
    mainTemplate := `
    {% import "macros.twig" as forms %}

    <form>
      <div class="form-row">
        {{ forms.label('Username', 'username') }}
        {{ forms.input('username', user.username) }}
      </div>
      <div class="form-row">
        {{ forms.input('submit', 'Submit', 'submit') }}
      </div>
    </form>
    `

    // Register templates
    engine.RegisterString("macros.twig", macrosTemplate)
    engine.RegisterString("main.twig", mainTemplate)

    // Create context with user data
    context := map[string]interface{}{
        "user": map[string]interface{}{
            "username": "johndoe",
        },
    }

    // Render the template
    err := engine.RenderTo(os.Stdout, "main.twig", context)
    if err != nil {
        fmt.Printf("Error rendering template: %v\n", err)
    }
}
```

More examples can be found in the `examples/` directory:
- `examples/compiled_templates/` - Shows how to compile and use compiled templates
- `examples/macros/` - Demonstrates the use of macros in templates with nested and imported examples
- `examples/development_mode/` - Shows how to use the development mode for template auto-reloading
- `examples/simple/` - Basic usage examples for quick reference

## Template Compilation

For maximum performance in production environments, Twig supports compiling templates to a binary format:

### Benefits of Template Compilation

1. **Faster Rendering**: Pre-compiled templates skip the parsing step, leading to faster rendering
2. **Reduced Memory Usage**: Compiled templates can be more memory-efficient
3. **Better Deployment Options**: Compile during build and distribute only compiled templates
4. **No Source Required**: Run without needing access to the original template files

### Using Compiled Templates

```go
// Create a new engine
engine := twig.New()

// Compile a template
template, _ := engine.Load("template_name")
compiled, _ := template.Compile()

// Serialize to binary data
data, _ := twig.SerializeCompiledTemplate(compiled)

// Save to disk or transmit elsewhere...
ioutil.WriteFile("template.compiled", data, 0644)

// In production, load the compiled template
compiledData, _ := ioutil.ReadFile("template.compiled")
engine.LoadFromCompiledData(compiledData)
```

### Compiled Template Loader

A dedicated `CompiledLoader` provides easy handling of compiled templates:

```go
// Create a loader for compiled templates
loader := twig.NewCompiledLoader("./compiled_templates")

// Compile all templates in the engine
loader.CompileAll(engine)

// In production
loader.LoadAll(engine)
```

See the `examples/compiled_templates` directory for a complete example.

## Installation Requirements

- Go 1.24 or higher
- No external dependencies required (all dependencies are included in Go's standard library)

## Running Tests

To run the test suite:

```bash
go test ./...
```

For tests with coverage report:

```bash
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## Compatibility

This implementation renders templates as Twig 3 for PHP does: the same output, the same errors and the same syntax. Run with strict variables, as Twig's own test suite runs, 447 of the 475 template fixtures of Twig 3.31 pass; the others need Twig's PHP test extension, or test behavior Twig 4 removes. What is PHP-only, such as calling PHP classes or class constants, is not supported.

## Versioning Policy

Releases are tagged `vX.Y.Z` and the import path stays `github.com/semihalev/twig`. Patch releases fix bugs. v1.1.0 changed what many templates render, to match Twig; read [Upgrading](RELEASE_NOTES.md#upgrading) in the release notes before you update from v1.0.x.

## Security Considerations

When using Twig or any template engine:

- Never allow untrusted users to modify or create templates directly
- Be cautious with user-provided variables in templates
- Keep autoescaping on (the default), and use `|raw` or `twig.SafeString` only for HTML you trust
- Use the sandbox for templates you do not fully trust
- In sandbox mode (if implementing custom functions/filters), carefully validate inputs

## Contributing

Contributions are welcome! Here's how you can contribute:

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add some amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

Please make sure your code passes all tests and follows the existing code style.

## Security: Sandbox Mode

Twig's sandbox mode provides a safe way to evaluate template code with restricted permissions. This is particularly useful when including templates from untrusted sources.

### Basic Sandbox Usage

```go
// Create a new Twig engine
engine := twig.New()

// Create a security policy that restricts what functions and filters can be used
policy := twig.NewDefaultSecurityPolicy()

// Customize allowed functions and filters
policy.AllowedFunctions["safe_function"] = true
policy.AllowedFilters["safe_filter"] = true

// Enable sandbox mode with the policy
engine.EnableSandbox(policy)
```

### Sandboxed Includes

The most common use for sandbox mode is including templates with restricted permissions:

```twig
{# Include a template in sandbox mode with restricted permissions #}
{% include 'user_content.twig' sandboxed %}
```

When a template is included with the `sandboxed` option:
1. The included template runs in a sandbox with the security policy
2. Any functions or filters not explicitly allowed will fail
3. Every tag the template uses, and the tags of the templates it includes, extends or imports, must be allowed, even a tag that does not run (allow `include`, `import`, `macro`, ... with `policy.AllowedTags["include"] = true`)
4. Macro calls are not functions: the `import`, `from` and `macro` tags allow them
5. The main template remains unaffected by the sandbox restrictions

### Default Security Policy

The `DefaultSecurityPolicy` provides sensible defaults:
- Allows common, safe functions like `range`, `cycle`, `date`, etc.
- Allows safe filters like `escape`, `upper`, `lower`, etc.
- Allows basic control tags like `if`, `for`, `set`, etc.

You can customize this policy by adding or removing items from:
- `AllowedFunctions`: Map of allowed function names
- `AllowedFilters`: Map of allowed filter names
- `AllowedTags`: Map of allowed tag names

## Parent Function

The `parent()` function allows blocks in child templates to access and render the content of the same block from the parent template. This is useful for extending rather than completely replacing block content.

```twig
{# base.twig #}
<!DOCTYPE html>
<html>
<head>
    <title>{% block title %}Default Title{% endblock %}</title>
</head>
<body>
    <header>{% block header %}Default Header{% endblock %}</header>
    <main>{% block content %}Default Content{% endblock %}</main>
    <footer>{% block footer %}Default Footer{% endblock %}</footer>
</body>
</html>

{# child.twig #}
{% extends "base.twig" %}

{% block title %}Child Page - {{ parent() }}{% endblock %}

{% block header %}
    <h1>Child Header</h1>
    {{ parent() }}
{% endblock %}

{% block content %}
    <p>This is the child content that overrides the parent.</p>
{% endblock %}
```

When rendered, the `child.twig` template will:
- Render "Child Page - Default Title" as the title (combining its content with the parent's)
- Output the child's header content followed by the parent's header content
- Completely replace the parent's content block

The `parent()` function is especially useful for:
- Adding to inherited CSS or JavaScript blocks
- Extending headers or footers without duplicating content
- Building complex layout hierarchies

## Roadmap

✅ Features already implemented:
- Twig 3 syntax and output, checked against Twig's template fixtures
- Full macro functionality with imports and `from ... import`
- Comprehensive benchmarking including memory usage
- Template inheritance, includes, embeds and `use`
- Filters, functions and tests, including arrow functions
- HTML autoescaping and strict variables
- Sandbox mode for enhanced security
- Whitespace control with dash and tilde modifiers
- Parent function for block inheritance

Future development plans include:

- Additional optimization techniques for macro evaluation
- Template profiling tools for performance analysis
- Additional loader types
- Support for lazy-loading templates
- Test coverage improvements
- Plugin system for third-party extensions

## Community & Support

- Submit bug reports and feature requests through GitHub Issues
- Ask questions using GitHub Discussions
- Contribute to the project by submitting Pull Requests

## License

This project is licensed under the MIT License - see the LICENSE file for details.