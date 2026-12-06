package twig

import (
	"errors"
	"strings"
	"testing"
)

// extends, include, embed and include() take a list of templates: the
// first that exists is used, as in Twig
func TestTemplateLists(t *testing.T) {
	e := New()
	for name, src := range map[string]string{
		"base":     `[{% block t %}B{% endblock %}]`,
		"extends":  `{% extends ["nope", "base"] %}{% block t %}E{% endblock %}`,
		"include":  `{% include ["nope", "base", "x"] %}`,
		"func":     `{{ include(["nope", "base"]) }}`,
		"embed":    `{% embed ["nope", "base"] %}{% block t %}M{% endblock %}{% endembed %}`,
		"ignore":   `{% include ["nope", "nope2"] ignore missing %}ok`,
		"embedign": `{% embed ["nope"] ignore missing %}{% endembed %}ok`,
		"vars":     `{% include names %}`,
		"none":     `{% include ["nope", "nope2"] %}`,
	} {
		if err := e.RegisterString(name, src); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for name, want := range map[string]string{
		"extends": "[E]", "include": "[B]", "func": "[B]", "embed": "[M]",
		"ignore": "ok", "embedign": "ok", "vars": "[B]",
	} {
		got, err := e.Render(name, map[string]interface{}{"names": []string{"nope", "base"}})
		if got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
	if _, err := e.Render("none", nil); !errors.Is(err, ErrTemplateNotFound) || !strings.Contains(err.Error(), "'nope', 'nope2'") {
		t.Errorf("none: got %v", err)
	}
}

func TestUseTag(t *testing.T) {
	e := New()
	for name, src := range map[string]string{
		"blocks":  `{% block title %}T{% endblock %}{% block body %}B{% endblock %}{% block foot %}F{{ _self.m() }}{% endblock %}{% macro m() %}m{% endmacro %}`,
		"more":    `{% block body %}B2{% endblock %}`,
		"nested":  `{% use "blocks" %}{% block foot %}NF {{ parent() }}{% endblock %}`,
		"layout":  `[{% block title %}LT{% endblock %}|{% block body %}LB{% endblock %}]`,
		"self":    `{% use "self" %}`,
		"page":    `{% extends "layout" %}{% use "blocks" %}{% block body %}P {{ parent() }}{% endblock %}`,
		"alone":   `{% use "blocks" %}<{{ block('title') }}{% block body %}own{% endblock %}>`,
		"twice":   `{% use "blocks" %}{% use "more" %}{{ block('body') }}`,
		"alias":   `{% use "blocks" with body as main, title as head %}{{ block('main') }}{{ block('head') }}`,
		"renamed": `{% use "blocks" with body as main %}{{ block('body') }}`,
		"deep":    `{% use "nested" %}{{ block('foot') }}`,
		"missing": `{% use "blocks" with nope as x %}`,
		"loop":    `{% use "self" %}x`,
		"embed":   `{% if 1 %}{% embed "layout" %}{% use "blocks" %}{% endembed %}{% endif %}`,
	} {
		if err := e.RegisterString(name, src); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	for name, want := range map[string]string{
		"page":  "[T|P B]",
		"alone": "<Town>",
		"twice": "B2",
		"alias": "BT",
		"embed": "[T|B]",
		"deep":  "NF Fm",
	} {
		if got, err := e.Render(name, nil); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}

	for name, want := range map[string]string{
		"missing": `block "nope" is not defined in used template "blocks"`,
		"loop":    "use is nested too deeply",
		"renamed": `block "body" is not defined`,
	} {
		if _, err := e.Render(name, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want %q", name, err, want)
		}
	}

	// Twig's tags_use/parent_block3 fixture: "with foo" without an alias
	// leaves foo out, as Twig sets the alias and then unsets the block
	f := New()
	for name, src := range map[string]string{
		"index":           "{% use 'file2.html.twig' %}\n{% use 'file1.html.twig' with foo %}\n{% block foo %}\n    {{- parent() -}}\n    Content of foo (second override)\n{% endblock foo %}\n{% block bar %}\n    {{- parent() -}}\n    Content of bar (second override)\n{% endblock bar %}\n",
		"file2.html.twig": "{% use 'file1.html.twig' %}\n{% block foo %}\n    {{- parent() -}}\n    Content of foo (first override)\n{% endblock foo %}\n{% block bar %}\n    {{- parent() -}}\n    Content of bar (first override)\n{% endblock bar %}\n",
		"file1.html.twig": "{% block foo -%}\n    Content of foo\n{% endblock foo %}\n{% block bar -%}\n    Content of bar\n{% endblock bar %}\n",
	} {
		if err := f.RegisterString(name, src); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	want := "Content of foo\nContent of foo (first override)\nContent of foo (second override)\nContent of bar\nContent of bar (second override)\n"
	if got, err := f.Render("index", nil); got != want || err != nil {
		t.Errorf("parent_block3: got %q, %v, want %q", got, err, want)
	}

	for src, want := range map[string]string{
		`{% use "blocks" with %}`:                                       "expected a block name in use",
		`{% use "blocks" with body as %}`:                               "expected an alias after 'as' in use",
		`{% use "blocks" x %}`:                                          "expected block end",
		"\n{% if 1 %}{% use 'blocks' %}{% endif %}":                     "use must be a top-level tag at line 2",
		`{% block a %}{% use 'blocks' %}{% endblock %}{% use 'more' %}`: "use must be a top-level tag at line 1",
	} {
		if err := New().RegisterString("bad", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want %q", src, err, want)
		}
	}
}
