package twig

import (
	"strings"
	"testing"
)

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

	for src, want := range map[string]string{
		`{% use "blocks" with body %}`:                                  "expected 'block as alias'",
		`{% use "blocks" with body as %}`:                               "expected 'block as alias'",
		`{% use "blocks" x %}`:                                          "expected block end",
		"\n{% if 1 %}{% use 'blocks' %}{% endif %}":                     "use must be a top-level tag at line 2",
		`{% block a %}{% use 'blocks' %}{% endblock %}{% use 'more' %}`: "use must be a top-level tag at line 1",
	} {
		if err := New().RegisterString("bad", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want %q", src, err, want)
		}
	}
}
