package twig

import (
	"strings"
	"testing"
)

func TestEmbed(t *testing.T) {
	templates := map[string]string{
		"card":   `<{% block title %}T{% endblock %}|{% block body %}B{% endblock %}|{{ name }}>`,
		"base":   `[{% block title %}base{% endblock %}]`,
		"middle": `{% extends "base" %}{% block title %}mid{% endblock %}`,
		"midp":   `{% extends "base" %}{% block title %}mid {{ parent() }}{% endblock %}`,
	}
	cases := []struct{ name, tpl, want string }{
		{"default blocks", `{% embed "card" %}{% endembed %}`, "<T|B|bob>"},
		{"override", `{% embed "card" %}{% block body %}X{% endblock %}{% endembed %}`, "<T|X|bob>"},
		{"parent", `{% embed "card" %}{% block title %}{{ parent() }}!{% endblock %}{% endembed %}`, "<T!|B|bob>"},
		{"with", `{% embed "card" with {name: 'al'} %}{% endembed %}{{ name }}`, "<T|B|al>bob"},
		{"only", `{% embed "card" with {x: 1} only %}{% endembed %}`, "<T|B|>"},
		{"ignore missing", `a{% embed "nope" ignore missing %}{% endembed %}b`, "ab"},
		{"twice", `{% embed "card" %}{% block body %}1{% endblock %}{% endembed %}{% embed "card" %}{% block body %}2{% endblock %}{% endembed %}`, "<T|1|bob><T|2|bob>"},
		{"embedded extends", `{% embed "middle" %}{% endembed %}`, "[mid]"},
		{"embedded extends with parent", `{% embed "midp" %}{% block title %}e {{ parent() }}{% endblock %}{% endembed %}`, "[e mid base]"},
		{
			// Outer definitions of the same block are not in the embed's chain
			"outer chain",
			`{% block title %}O{% endblock %}{% embed "midp" %}{% endembed %}`,
			"O[mid base]",
		},
		{"trim", `{%- embed "card" -%} {%- block body -%} y {%- endblock -%} {%- endembed -%}`, "<T|y|bob>"},
		{
			// The outer template's block of the same name does not leak in,
			// and the embed's block does not replace the outer one
			"outer block",
			`{% block body %}O{% endblock %}{% embed "card" %}{% block title %}E{% endblock %}{% endembed %}`,
			"O<E|B|bob>",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := New()
			for name, src := range templates {
				if err := e.RegisterString(name, src); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.RegisterString("t", c.tpl); err != nil {
				t.Fatal(err)
			}
			got, err := e.Render("t", map[string]interface{}{"name": "bob"})
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEmbedInChildTemplate(t *testing.T) {
	// An embed inside a block of a child template must not take over the
	// child's blocks, nor theirs it
	e := New()
	for name, src := range map[string]string{
		"layout": `({% block content %}{% endblock %})`,
		"card":   `<{% block content %}card{% endblock %}>`,
		"page":   `{% extends "layout" %}{% block content %}P{% embed "card" %}{% endembed %}{% endblock %}`,
	} {
		if err := e.RegisterString(name, src); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.Render("page", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "(P<card>)" {
		t.Errorf("got %q, want %q", got, "(P<card>)")
	}
}

func TestEmbedErrors(t *testing.T) {
	for _, c := range []struct{ tpl, want string }{
		{`{% embed "card" %}`, "missing endembed"},
		{`{% embed "card" ignore %}{% endembed %}`, "expected 'missing'"},
		{`{% embed "card" foo %}{% endembed %}`, "expected block end"},
	} {
		_, err := (&Parser{}).Parse(c.tpl)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", c.tpl, err, c.want)
		}
	}
}
