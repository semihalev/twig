package twig

import "testing"

// A macro's _self is the template that defines it, and loops are scoped
func TestMacroSelfAndLoopScope(t *testing.T) {
	templates := map[string]string{
		"macros":     `{% macro m(v) %}<{{ v }}>{% endmacro %}{% macro n(v) %}{{ _self.m(v) }}{% endmacro %}{% macro i() %}{{ include('./inc') }}{% endmacro %}`,
		"dir/macros": `{% macro i() %}{{ include('./inc') }}{% endmacro %}`,
		"dir/inc":    `dir`,
		"inc":        `root`,
		"imported":   `{% import 'macros' as f %}{{ f.n(5) }}`,
		"from":       `{% from 'macros' import n %}{{ n(6) }}`,
		"relative":   `{% import 'dir/macros' as f %}{{ f.i() }}`,
		"leak":       `{% for i in [1, 2] %}{% set z = i %}{% endfor %}{{ z is defined ? 'leak' : 'ok' }}`,
		"outer":      `{% set z = 0 %}{% for i in [1, 2] %}{% set z = z + i %}{% endfor %}{{ z }}`,
		"data":       `{% for i in [1, 2] %}{% set d = i %}{% endfor %}{{ d }}`,
		"iter":       `{% for i in [1, 2] %}{% if i == 2 %}{{ z }}{% endif %}{% set z = i %}{% endfor %}`,
		"nested":     `{% for i in [1] %}{% for j in [2] %}{% set y = j %}{% endfor %}{{ y is defined ? 'leak' : 'ok' }}{% set w = i %}{% endfor %}{{ w is defined ? 'leak' : 'ok' }}`,
		"macroin":    `{% import 'macros' as f %}{% for i in [1] %}{{ f.m(i) }}{% endfor %}`,
		"with":       `{% set z = 1 %}{% with {a: 1} %}{% for i in [1] %}{% set z = 5 %}{% endfor %}{{ z }}{% endwith %}`,
		"global":     `{% for i in [1] %}{% set g = 2 %}{% endfor %}{{ g }}`,
	}
	engine := New()
	engine.AddGlobal("g", 9)
	engine.RegisterLoader(NewArrayLoader(templates))

	cases := []struct{ name, want string }{
		{"imported", "<5>"},
		{"from", "<6>"},
		{"relative", "dir"},
		{"leak", "ok"},
		{"outer", "3"},
		{"data", "2"},
		{"iter", "1"},
		{"nested", "okok"},
		{"macroin", "<1>"},
		{"with", "5"},
		{"global", "2"},
	}
	for _, c := range cases {
		got, err := engine.Render(c.name, map[string]interface{}{"d": 0})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// Text a macro prints is not rendered again as a template
func TestMacroTextIsLiteral(t *testing.T) {
	for src, want := range map[string]string{
		`{% macro m(x) %}{{ '{{' }} x }}{% endmacro %}{{ _self.m(1) }}`:                        "{{ x }}",
		`{% macro m(x) %}{% verbatim %}{{ x }}{% endverbatim %}{% endmacro %}{{ _self.m(1) }}`: "{{ x }}",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}
