package twig

import (
	"strings"
	"testing"
)

// include() and block() work as functions, as in Twig
func TestIncludeAndBlockFunctions(t *testing.T) {
	templates := map[string]string{
		"hello":    `Hello {{ name }}!`,
		"inc":      `[{{ include("hello") }}]`,
		"incvars":  `{{ include("hello", {name: "Ali"}) }}`,
		"noctx":    `{{ include("hello", {}, false) }}`,
		"missing":  `[{{ include("nope", {}, true, true) }}]`,
		"inexpr":   `{{ include("hello")|upper }}`,
		"leak":     `{{ include("setter") }}{{ x is defined ? "leak" : "ok" }}`,
		"setter":   `{% set x = 1 %}`,
		"blk":      `{% block title %}T{{ name }}{% endblock %}|{{ block("title") }}`,
		"base":     `<title>{% block title %}base{% endblock %}</title>{{ block("title") }}`,
		"child":    `{% extends "base" %}{% block title %}child{% endblock %}`,
		"other":    `{{ block("title", "blk") }}`,
		"noblock":  `{{ block("nope") }}`,
		"nofile":   `{{ include("nope") }}`,
		"autoesc":  `{{ include("tag") }}`,
		"tag":      `<b>`,
		"sandbox":  `{{ include("hello", {}, true, false, true) }}`,
		"sandbox2": `{{ include("json", {}, true, false, true) }}`,
		"json":     `{{ {a: 1}|json_encode }}`,
		"defined": `{{ block("title") is defined ? 1 : 0 }}{{ block("nope") is defined ? 1 : 0 }}` +
			`{{ block("nope") is not defined ? 1 : 0 }}{{ block("title", "blk") is defined ? 1 : 0 }}` +
			`{{ block("x", "nofile") is defined ? 1 : 0 }}{% block title %}{% endblock %}`,
		"defchild": `{% extends "base" %}{% block title %}{{ block("only") is defined ? 'y' : 'n' }}{% endblock %}{% block only %}{% endblock %}`,
		"only":     `[{{ include_only("hello") }}][{{ include_only("hello", {name: "Ali"}) }}][{{ include_only("nope", ignore_missing = true) }}]`,
		"onlyset":  `{% set a = include_only("tag") %}{{ a }}`,
		"guard": `{% guard function include_only %}1{% endguard %}{% guard function source %}2{% endguard %}` +
			`{% guard function template_from_string %}3{% endguard %}`,
	}
	engine := New()
	engine.RegisterLoader(NewArrayLoader(templates))

	cases := []struct{ name, want string }{
		{"inc", "[Hello Bob!]"},
		{"incvars", "Hello Ali!"},
		{"noctx", "Hello !"},
		{"missing", "[]"},
		{"inexpr", "HELLO BOB!"},
		{"leak", "ok"},
		{"blk", "TBob|TBob"},
		{"child", "<title>child</title>child"},
		{"other", "TBob"},
		{"autoesc", "<b>"},
		{"defined", "10110"},
		{"defchild", "<title>y</title>y"},
		{"only", "[Hello !][Hello Ali!][]"},
		{"onlyset", "<b>"},
		{"guard", "123"},
	}
	for _, c := range cases {
		got, err := engine.Render(c.name, map[string]interface{}{"name": "Bob"})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}

	for _, name := range []string{"noblock", "nofile"} {
		if _, err := engine.Render(name, nil); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}

	// A sandboxed include needs a policy, and the policy then applies
	if _, err := engine.Render("sandbox", nil); err == nil {
		t.Error("sandbox: want an error without a security policy")
	}
	engine.EnableSandbox(NewDefaultSecurityPolicy())
	engine.DisableSandbox()
	if got, err := engine.Render("sandbox", map[string]interface{}{"name": "Bob"}); err != nil || got != "Hello Bob!" {
		t.Errorf("sandbox: got %q, %v", got, err)
	}
	if _, err := engine.Render("sandbox2", nil); err == nil || !strings.Contains(err.Error(), "json_encode") {
		t.Errorf("sandbox2: want a json_encode violation, got %v", err)
	}
}

// template_from_string makes a template include, extends and embed take, as
// Twig's
func TestTemplateFromString(t *testing.T) {
	engine := New()
	engine.RegisterString("base", `[{% block b %}base{% endblock %}]`)
	for src, want := range map[string]string{
		`{{ include(template_from_string('Hi {{ name }}')) }}`:                                                        "Hi W&lt;",
		`{% include template_from_string('{{ 1 + 1 }}', 'n') %}`:                                                      "2",
		`{% extends template_from_string('<{% block b %}{% endblock %}>') %}{% block b %}{{ name }}{% endblock %}`:    "<W&lt;>",
		`{% embed template_from_string('({% block b %}{% endblock %})') %}{% block b %}e{% endblock %}{% endembed %}`: "(e)",
		`{{ include(template_from_string('{% extends "base" %}{% block b %}k{% endblock %}')) }}`:                     "[k]",
		`{% import template_from_string('{% macro m(x) %}<{{ x }}>{% endmacro %}') as f %}{{ f.m(1) }}`:               "<1>",
		`{% from template_from_string('{% macro m() %}m{% endmacro %}') import m %}{{ m() }}`:                         "m",
		`{{ block('b', template_from_string('{% block b %}B{% endblock %}')) }}`:                                      "B",
	} {
		engine.RegisterString("t", src)
		if got, err := engine.Render("t", map[string]interface{}{"name": "W<"}); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
	engine.RegisterString("t", `{{ include(template_from_string('{{')) }}`)
	if _, err := engine.Render("t", nil); err == nil {
		t.Error("want a syntax error")
	}
}

// block() ?? x is x when the block does not exist, as Twig: ?? tests that
// it is defined; an empty block is defined
func TestBlockNullCoalesce(t *testing.T) {
	engine := New()
	src := `{% block a %}A{% endblock %}{% block e %}{% endblock %}|{{ block('nope') ?? 'd' }}|{{ block('a') ?? 'd' }}|{{ block('nope', 't') ?? 'd2' }}|{{ block('e') ?? 'd3' }}|{{ (block('nope') ?? 'd4')|upper }}|{% set x = block('nope') ?? 'd5' %}{{ x }}`
	engine.RegisterString("t", src)
	if got, err := engine.Render("t", nil); err != nil || got != "A|d|A|d2||D4|d5" {
		t.Errorf("got %q, %v, want %q", got, err, "A|d|A|d2||D4|d5")
	}
}
