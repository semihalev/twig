package twig

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

// TestMacrosWithDefaults tests macro functionality with default parameters
func TestMacrosWithDefaults(t *testing.T) {
	engine := New()

	// Create a template with macros that include default values
	source := `
	{% macro input(name, value = '', type = 'text', size = 20) %}
	<input type="{{ type }}" name="{{ name }}" value="{{ value }}" size="{{ size }}">
	{% endmacro %}
	
	{% macro textarea(name, value = '', rows = 10, cols = 40) %}
	<textarea name="{{ name }}" rows="{{ rows }}" cols="{{ cols }}">{{ value }}</textarea>
	{% endmacro %}
	
	{% macro label(text, for = '') %}
	<label{% if for %} for="{{ for }}"{% endif %}>{{ text }}</label>
	{% endmacro %}
	
	{{ input('username', 'john') }}
	{{ input('password', '****', 'password') }}
	{{ textarea('description', 'This is a test') }}
	{{ label('Username', 'username') }}
	{{ label('Simple Label') }}
	`

	engine.RegisterString("test_macros_defaults", source)
	result, err := engine.Render("test_macros_defaults", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	// Check the output contains the expected HTML
	expectedHtml := []string{
		`<input type="text" name="username" value="john" size="20">`,
		`<input type="password" name="password" value="****" size="20">`,
		`<textarea name="description" rows="10" cols="40">This is a test</textarea>`,
		`<label for="username">Username</label>`,
		`<label>Simple Label</label>`,
	}

	for _, expected := range expectedHtml {
		if !strings.Contains(result, expected) {
			t.Errorf("Expected %q in result, but got: %s", expected, result)
		}
	}
}

// TestMacrosWithEscaping tests macro functionality with escaped parameters
func TestMacrosWithEscaping(t *testing.T) {
	engine := New()

	// Create a template with macros that use the escape filter
	source := `
	{% macro input(name, value = '', type = 'text') %}
	<input type="{{ type }}" name="{{ name }}" value="{{ value|e }}">
	{% endmacro %}
	
	{{ input('test', '<script>alert("XSS")</script>') }}
	`

	engine.RegisterString("test_macros_escape", source)
	result, err := engine.Render("test_macros_escape", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	expected := `<input type="text" name="test" value="&lt;script&gt;alert(&quot;XSS&quot;)&lt;/script&gt;">`
	if !strings.Contains(result, expected) {
		t.Errorf("Expected escaped output %q in result, but got: %s", expected, result)
	}
}

// TestMacrosImport tests importing macros from another template
func TestMacrosImport(t *testing.T) {
	engine := New()

	// Macro library template
	macroLib := `
	{% macro input(name, value = '', type = 'text', size = 20) %}
	<input type="{{ type }}" name="{{ name }}" value="{{ value }}" size="{{ size }}">
	{% endmacro %}
	
	{% macro button(name, value) %}
	<button name="{{ name }}">{{ value }}</button>
	{% endmacro %}
	`

	// Main template that imports macros
	mainTemplate := `
	{% import "macro_lib.twig" as forms %}
	
	<form>
		{{ forms.input('username', 'john') }}
		{{ forms.button('submit', 'Submit Form') }}
	</form>
	`

	// Register both templates
	engine.RegisterString("macro_lib.twig", macroLib)
	engine.RegisterString("main.twig", mainTemplate)

	// Render the main template
	result, err := engine.Render("main.twig", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	// Check the output
	expectedHtml := []string{
		`<input type="text" name="username" value="john" size="20">`,
		`<button name="submit">Submit Form</button>`,
	}

	for _, expected := range expectedHtml {
		if !strings.Contains(result, expected) {
			t.Errorf("Expected %q in result, but got: %s", expected, result)
		}
	}
}

// TestMacrosImportAs tests importing macros using the import as syntax
func TestMacrosImportAs(t *testing.T) {
	engine := New()

	// Macro library template
	macroLib := `
	{% macro input(name, value = '', type = 'text') %}
	<input type="{{ type }}" name="{{ name }}" value="{{ value }}">
	{% endmacro %}
	
	{% macro textarea(name, value = '') %}
	<textarea name="{{ name }}">{{ value }}</textarea>
	{% endmacro %}
	
	{% macro button(name, value) %}
	<button name="{{ name }}">{{ value }}</button>
	{% endmacro %}
	`

	// Main template that imports macros using import as syntax
	mainTemplate := `
	{% import "macro_lib.twig" as lib %}
	
	<form>
		{{ lib.input('username', 'john') }}
		{{ lib.button('submit', 'Submit Form') }}
	</form>
	`

	// Register both templates
	err := engine.RegisterString("macro_lib.twig", macroLib)
	if err != nil {
		t.Fatalf("Error registering macro_lib.twig: %v", err)
	}

	err = engine.RegisterString("import_as.twig", mainTemplate)
	if err != nil {
		t.Fatalf("Error registering import_as.twig: %v", err)
	}

	// Render the main template
	result, err := engine.Render("import_as.twig", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	// Check the output
	expectedHtml := []string{
		`<input type="text" name="username" value="john">`,
		`<button name="submit">Submit Form</button>`,
	}

	for _, expected := range expectedHtml {
		if !strings.Contains(result, expected) {
			t.Errorf("Expected %q in result, but got: %s", expected, result)
		}
	}
}

// TestMacrosFromImport tests selective importing macros using the from import syntax
func TestMacrosFromImport(t *testing.T) {
	engine := New()

	// Macro library template
	macroLib := `
	{% macro input(name, value = '', type = 'text') %}
	<input type="{{ type }}" name="{{ name }}" value="{{ value }}">
	{% endmacro %}
	
	{% macro textarea(name, value = '') %}
	<textarea name="{{ name }}">{{ value }}</textarea>
	{% endmacro %}
	
	{% macro button(name, value) %}
	<button name="{{ name }}">{{ value }}</button>
	{% endmacro %}
	`

	// Main template that selectively imports macros using from import syntax
	mainTemplate := `{% from "macro_lib.twig" import input, button %}
	
	<form>
		{{ input('username', 'john') }}
		{{ button('submit', 'Submit Form') }}
	</form>
	`

	// Register both templates
	err := engine.RegisterString("macro_lib.twig", macroLib)
	if err != nil {
		t.Fatalf("Error registering macro_lib.twig: %v", err)
	}

	err = engine.RegisterString("from_import.twig", mainTemplate)
	if err != nil {
		t.Fatalf("Error registering from_import.twig: %v", err)
	}

	// Render the main template
	result, err := engine.Render("from_import.twig", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	// Check the output
	expectedHtml := []string{
		`<input type="text" name="username" value="john">`,
		`<button name="submit">Submit Form</button>`,
	}

	for _, expected := range expectedHtml {
		if !strings.Contains(result, expected) {
			t.Errorf("Expected %q in result, but got: %s", expected, result)
		}
	}
}

// TestMacrosFromImportWithAliases tests importing macros with aliases using the from import syntax
func TestMacrosFromImportWithAliases(t *testing.T) {
	engine := New()

	// Macro library template
	macroLib := `
	{% macro input(name, value = '', type = 'text') %}
	<input type="{{ type }}" name="{{ name }}" value="{{ value }}">
	{% endmacro %}
	
	{% macro textarea(name, value = '') %}
	<textarea name="{{ name }}">{{ value }}</textarea>
	{% endmacro %}
	
	{% macro button(name, value) %}
	<button name="{{ name }}">{{ value }}</button>
	{% endmacro %}
	`

	// Main template that imports macros with aliases using from import syntax
	mainTemplate := `{% from "macro_lib.twig" import input as field, button as btn %}
	
	<form>
		{{ field('username', 'john') }}
		{{ btn('submit', 'Submit Form') }}
	</form>
	`

	// Register both templates
	err := engine.RegisterString("macro_lib.twig", macroLib)
	if err != nil {
		t.Fatalf("Error registering macro_lib.twig: %v", err)
	}

	err = engine.RegisterString("from_import_aliases.twig", mainTemplate)
	if err != nil {
		t.Fatalf("Error registering from_import_aliases.twig: %v", err)
	}

	// Render the main template
	result, err := engine.Render("from_import_aliases.twig", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	// Check the output
	expectedHtml := []string{
		`<input type="text" name="username" value="john">`,
		`<button name="submit">Submit Form</button>`,
	}

	for _, expected := range expectedHtml {
		if !strings.Contains(result, expected) {
			t.Errorf("Expected %q in result, but got: %s", expected, result)
		}
	}
}

// TestMixedImportApproaches tests using both import and from import syntax in the same template
func TestMixedImportApproaches(t *testing.T) {
	engine := New()

	// First macro library template
	formsMacroLib := `
	{% macro input(name, value = '') %}
	<input name="{{ name }}" value="{{ value }}">
	{% endmacro %}
	
	{% macro bold(text) %}
	<b>{{ text }}</b>
	{% endmacro %}
	`

	// Second macro library template
	layoutMacroLib := `
	{% macro header(text) %}
	<h1>{{ text }}</h1>
	{% endmacro %}
	
	{% macro box(content) %}
	<div class="box">{{ content }}</div>
	{% endmacro %}
	`

	// Main template that uses both import approaches
	mainTemplate := `{% import "forms_macros.twig" as forms %}
{% from "layout_macros.twig" import header %}
	
<div>
	{{ header('Hello') }}
	{{ forms.input('username', 'john') }}
	{{ forms.bold('Welcome') }}
</div>
	`

	// Register templates
	err := engine.RegisterString("forms_macros.twig", formsMacroLib)
	if err != nil {
		t.Fatalf("Error registering forms_macros.twig: %v", err)
	}

	err = engine.RegisterString("layout_macros.twig", layoutMacroLib)
	if err != nil {
		t.Fatalf("Error registering layout_macros.twig: %v", err)
	}

	err = engine.RegisterString("mixed_imports.twig", mainTemplate)
	if err != nil {
		t.Fatalf("Error registering mixed_imports.twig: %v", err)
	}

	// Render the main template
	result, err := engine.Render("mixed_imports.twig", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	// Check the output
	expectedElements := []string{
		`<h1>Hello</h1>`,
		`<input name="username" value="john">`,
		`<b>Welcome</b>`,
	}

	for _, expected := range expectedElements {
		if !strings.Contains(result, expected) {
			t.Errorf("Expected %q in result, but got: %s", expected, result)
		}
	}
}

// TestMacrosWithContext tests that macros do not see the template's
// variables, as in Twig: only their arguments and the globals
func TestMacrosWithContext(t *testing.T) {
	engine := New()

	// Create a template with macros that access context variables
	source := `
	{% macro greeting(name) %}
	Hello {{ name }}{% if company %} from {{ company }}{% endif %}!
	{% endmacro %}
	
	{{ greeting('John') }}
	`

	// Set up context
	context := map[string]interface{}{
		"company": "Acme Inc",
	}

	engine.RegisterString("test_macros_context", source)
	result, err := engine.Render("test_macros_context", context)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	expected := `Hello John!`
	if !strings.Contains(result, expected) {
		t.Errorf("Expected %q in result, but got: %s", expected, result)
	}
}

// TestMacrosWithComplexExpression tests macros with more complex expressions
func TestMacrosWithComplexExpression(t *testing.T) {
	engine := New()

	// Create a template with macros that have complex expressions
	source := `
	{% macro conditional_class(condition, class1, class2) %}
	<div class="{{ condition ? class1 : class2 }}">Content</div>
	{% endmacro %}
	
	{{ conditional_class(isActive, 'active', 'inactive') }}
	{{ conditional_class(isAdmin, 'admin-panel', 'user-panel') }}
	`

	// Set up context
	context := map[string]interface{}{
		"isActive": true,
		"isAdmin":  false,
	}

	engine.RegisterString("test_macros_complex", source)
	result, err := engine.Render("test_macros_complex", context)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	expectedHtml := []string{
		`<div class="active">Content</div>`,
		`<div class="user-panel">Content</div>`,
	}

	for _, expected := range expectedHtml {
		if !strings.Contains(result, expected) {
			t.Errorf("Expected %q in result, but got: %s", expected, result)
		}
	}
}

// TestNestedMacros tests nested macro calls
func TestNestedMacros(t *testing.T) {
	engine := New()

	// Create a template with nested macro calls
	source := `
	{% macro field(name, value) %}
	<div class="field">
		{{ label(name) }}
		{{ input(name, value) }}
	</div>
	{% endmacro %}
	
	{% macro label(text) %}
	<label>{{ text }}</label>
	{% endmacro %}
	
	{% macro input(name, value) %}
	<input name="{{ name }}" value="{{ value }}">
	{% endmacro %}
	
	{{ field('username', 'john') }}
	`

	engine.RegisterString("test_nested_macros", source)
	result, err := engine.Render("test_nested_macros", nil)
	if err != nil {
		t.Fatalf("Error parsing/rendering template: %v", err)
	}

	// Check for the presence of the required elements rather than exact formatting
	expectedElements := []string{
		`<div class="field">`,
		`<label>username</label>`,
		`<input name="username" value="john">`,
		`</div>`,
	}

	for _, element := range expectedElements {
		if !strings.Contains(result, element) {
			t.Errorf("Expected element %q not found in result: %s", element, result)
		}
	}
}

// An unknown macro is an error naming the template, as Twig
func TestUnknownMacro(t *testing.T) {
	cases := []struct{ src, want string }{
		{`{% import _self as m %}{{ m.unknown() }}`, `macro "unknown" is not defined in template "index.twig"`},
		{`{% import _self as m %}{% set n = 'x' %}{{ m.(n)() }}`, `macro "x" is not defined in template "index.twig"`},
		{`{% import _self as m %}{{ m.(none)() }}`, `macro "" is not defined in template "index.twig"`},
		{`{{ _self.unknown() }}`, `macro "unknown" is not defined in template "index.twig"`},
		{`{% import 'foo.twig' as m %}{% for i in [1] %}{{ m.foo() }}{% endfor %}`, `macro "foo" is not defined in template "foo.twig"`},
		{`{% from 'foo.twig' import foo %}{{ foo() }}`, `macro "foo" is not defined in template "foo.twig"`},
		{`{% from _self import bar %}{{ bar() }}`, `macro "bar" is not defined in template "index.twig"`},
	}
	for _, c := range cases {
		engine := New()
		engine.RegisterLoader(NewArrayLoader(map[string]string{"index.twig": c.src, "foo.twig": "foo"}))
		_, err := engine.Render("index.twig", nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got error %v, want %q", c.src, err, c.want)
		}
	}
}

// TestNestedMacroDefinition checks that a macro defined inside another tag
// is a macro of the template, as Twig, even where that tag does not render
func TestNestedMacroDefinition(t *testing.T) {
	lib := `{% if false %}{% macro m() %}lib{% endmacro %}{% endif %}`
	for src, want := range map[string]string{
		`{% if false %}{% macro m() %}a{% endmacro %}{% endif %}{{ _self.m() }}`:                                                      "a",
		`{% import _self as s %}{{ s.m() }}{% for i in [] %}{% macro m() %}b{% endmacro %}{% endfor %}`:                               "b",
		`{% from 'lib' import m %}{{ m() }}{% import 'lib' as l %}{{ l.m() }}`:                                                        "liblib",
		`{{ _self.m is defined ? 'y' : 'n' }}{% block x %}{% macro m() %}{% endmacro %}{% endblock %}`:                                "y",
		`{% macro m() %}1{% endmacro %}{% if true %}{% macro m() %}2{% endmacro %}{% endif %}{{ _self.m() }}`:                         "2",
		`{% guard filter nope %}{% macro m() %}1{% endmacro %}{% else %}{% macro m() %}2{% endmacro %}{% endguard %}{{ _self.m() }}`:  "2",
		`{% embed 'lib' %}{% block x %}{% macro m() %}{% endmacro %}{% endblock %}{% endembed %}{{ _self.m is defined ? 'y' : 'n' }}`: "n",
	} {
		engine := New()
		engine.RegisterLoader(NewArrayLoader(map[string]string{"index.twig": src, "lib": lib}))
		if got, err := engine.Render("index.twig", nil); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// Twig's macro fixtures: a template's macros include those of the templates
// it extends, a from of a missing macro fails only when it is called, and
// imports are their template's own, a from in a block the block's
func TestMacrosOfParentsAndImportScope(t *testing.T) {
	cases := []struct {
		templates map[string]string
		want      string
	}{
		// from_macros_in_parent, import_macros_in_parent
		{map[string]string{"index.twig": `{% from "macros" import hello %}{{ hello() }}|{% import "macros" as m %}{{ m.hello() }}`, "macros": `{% extends "parent" %}`, "parent": `{% macro hello() %}Test{% endmacro %}`}, "Test|Test"},
		// from_self_parent
		{map[string]string{"index.twig": `{% extends "parent" %}{% block test %}{{ _self.hello() }}{% endblock %}`, "parent": `{% block test %}Hello{% endblock %}{% macro hello() %}Test{% endmacro %}`}, "Test"},
		// import_same_parent_and_child
		{map[string]string{"index.twig": `{% extends "parent" %}{% macro anotherThing() %}Do it too{% endmacro %}{% import _self as macros %}{% block content %}{{ parent() }}|{{ macros.anotherThing() }}{% endblock %}`, "parent": `{% macro thing() %}Do it{% endmacro %}{% import _self as macros %}{% block content %}{{ macros.thing() }}{% endblock %}`}, "Do it|Do it too"},
		// from_local_override
		{map[string]string{"index.twig": `{% from _self import input %}{% block foo %}{% from "macros" import input %}{{ input() }}{% endblock %}|{% block bar %}{{ input() }}{% endblock %}{% macro input() %}self{% endmacro %}`, "macros": `{% macro input() %}local{% endmacro %}`}, "local|self"},
		// defined_for_macros
		{map[string]string{"index.twig": `{% extends 'macros.twig' %}{% import 'macros.twig' as ext %}{% from 'macros.twig' import lol, baz %}{% import _self as macros %}{% from _self import hello, bar %}{% block content %}{{ macros.hello is defined ? 'y' : 'n' }}{{ ext.lol is defined ? 'y' : 'n' }}{{ macros.foo is defined ? 'y' : 'n' }}{{ ext.hello is defined ? 'y' : 'n' }}{{ hello is defined ? 'y' : 'n' }}{{ lol is defined ? 'y' : 'n' }}{{ baz is defined ? 'y' : 'n' }}{{ _self.hello is defined ? 'y' : 'n' }}{{ _self.bar is defined ? 'y' : 'n' }}{{ _self.lol is defined ? 'y' : 'n' }}{% endblock %}{% macro hello(name) %}{% endmacro %}`, "macros.twig": `{% block content %}{% endblock %}{% macro lol(name) %}{% endmacro %}`}, "yynnyynyny"},
	}
	for _, c := range cases {
		engine := New()
		engine.RegisterLoader(NewArrayLoader(c.templates))
		if got, err := engine.Render("index.twig", nil); got != c.want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", c.templates["index.twig"], got, err, c.want)
		}
	}
}

// The child's imports are in effect for its blocks the parent renders: they
// do not run again for each block, so a block costs no more with imports
func TestChildImportsRunOnce(t *testing.T) {
	allocs := func(imports string, blocks int) float64 {
		base, child := "", `{% extends "base" %}`+imports
		for i := 0; i < blocks; i++ {
			base += fmt.Sprintf("{%% block b%d %%}{%% endblock %%}", i)
			child += fmt.Sprintf("{%% block b%d %%}x{%% endblock %%}", i)
		}
		engine := New()
		engine.RegisterString("forms", `{% macro input() %}{% endmacro %}`)
		engine.RegisterString("base", base)
		engine.RegisterString("child", child)
		template, err := engine.Load("child")
		if err != nil {
			t.Fatal(err)
		}
		return testing.AllocsPerRun(100, func() { _ = template.RenderTo(io.Discard, nil) })
	}
	imports := `{% import "forms" as f %}{% from "forms" import input %}`
	without := allocs("", 8) - allocs("", 2)
	with := allocs(imports, 8) - allocs(imports, 2)
	// A margin for the race detector, which empties sync.Pool at random:
	// importing again per block cost 7 allocations a block
	if with > without+3 {
		t.Errorf("6 more blocks cost %v allocations with imports, %v without", with, without)
	}
}

// An import in a for loop's body is the template's: it stays after the loop,
// as Twig's import_in_body fixture
func TestImportInLoopBody(t *testing.T) {
	e := New()
	e.SetStrictVars(true)
	e.RegisterString("t", `{% macro hello(name) %}Hello {{ name }}{% endmacro %}`+
		`{% for name in ['Fabien'] %}{% import _self as macros %}{{ macros.hello(name) }}, {% endfor %}{{ macros.hello('Twig') }}`)
	if got, err := e.Render("t", nil); err != nil || got != "Hello Fabien, Hello Twig" {
		t.Errorf("got %q, %v", got, err)
	}
}

// As Twig (deprecated there), a macro named without parentheses is called
func TestMacroWithoutParentheses(t *testing.T) {
	e := New()
	e.RegisterString("m", `{% macro hi(n) %}hi{{ n }}{% endmacro %}`)
	e.RegisterString("t", `{% import 'm' as m %}{% macro q() %}Q{% endmacro %}`+
		`{{ m.hi }}|{{ m.hi|upper }}|{{ m.hi ?? 'x' }}|{{ m.nope is defined ? 1 : 0 }}|{{ _self.q }}|{{ m.nope ?? 'd' }}|{{ _self.nope ?? 'd' }}`)
	if got, err := e.Render("t", nil); err != nil || got != "hi|HI|hi|0|Q|d|d" {
		t.Errorf("got %q, %v", got, err)
	}
	e.RegisterString("missing", `{% import 'm' as m %}{{ m.nope }}`)
	if _, err := e.Render("missing", nil); err == nil {
		t.Error("an undefined macro without parentheses rendered")
	}
}
