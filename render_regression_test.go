package twig

import (
	"fmt"
	"strings"
	"testing"
)

type renderTestInner struct{ City string }

type renderTestUser struct {
	renderTestInner
	Name string
	Age  int
}

func (u renderTestUser) Greeting() string       { return "hi " + u.Name }
func (u *renderTestUser) IsAdult() bool         { return u.Age >= 18 }
func (u renderTestUser) Add(a, b int) int       { return a + b }
func (u renderTestUser) Suffix(s string) string { return u.Name + s }

type renderTestList []int

func (l renderTestList) Total() int { return len(l) }

func TestRenderGoValues(t *testing.T) {
	big := make([]interface{}, 60)
	for i := range big {
		big[i] = map[string]interface{}{"i": i}
	}
	context := map[string]interface{}{
		"user":     renderTestUser{renderTestInner{"Istanbul"}, "Ali", 3},
		"userPtr":  &renderTestUser{renderTestInner{"Ankara"}, "Veli", 40},
		"nilPtr":   (*renderTestUser)(nil),
		"strMap":   map[string]string{"key": "value"},
		"intMap":   map[int]string{1: "one"},
		"anyMap":   map[interface{}]interface{}{"a": 1, 2: "two", "n": nil},
		"u8Map":    map[uint8]string{255: "U", 0: "Z"},
		"i8Map":    map[int8]string{0: "Z"},
		"goMap":    map[string]interface{}{"b": 2, "a": 1, "c": 3},
		"list":     renderTestList{1, 2},
		"maps":     big,
		"float0":   0.0,
		"int8zero": int8(0),
		"zeroStr":  "0",
	}

	tests := []struct {
		name, source, want string
	}{
		{"field by Twig name", "{{ user.name }}|{{ user.age }}", "Ali|3"},
		{"field by Go name", "{{ user.Name }}", "Ali"},
		{"embedded field", "{{ user.city }}|{{ userPtr.City }}", "Istanbul|Ankara"},
		{"pointer fields", "{{ userPtr.name }}", "Veli"},
		{"nil pointer", "[{{ nilPtr.name }}]", "[]"},
		{"method as attribute", "{{ user.greeting }}", "hi Ali"},
		{"is-prefixed pointer method", "{{ user.adult ? 'y' : 'n' }}{{ userPtr.adult ? 'y' : 'n' }}", "ny"},
		{"method call", "{{ user.Greeting() }}", "hi Ali"},
		{"method call with arguments", "{{ user.add(2, 3) }}|{{ user.suffix('!') }}", "5|Ali!"},
		{"attribute through subscript", "{{ user['name'] }}", "Ali"},
		{"typed map attribute", "{{ strMap.key }}|{{ strMap['key'] }}", "value|value"},
		{"int map with null key", "{{ intMap[1] }}|{{ intMap[missing] }}", "one|"},
		// '1' and 1 are one key, as in PHP, whatever the map's key type
		{"int map key as string", "{{ intMap.1 }}|{{ intMap['1'] }}|{{ intMap[1.0] }}", "one|one|one"},
		{"interface map", "{{ anyMap.a }}|{{ anyMap['2'] }}|{{ anyMap.2 }}|{{ anyMap.n is defined ? 1 : 0 }}{{ anyMap['n'] is defined ? 1 : 0 }}{{ anyMap.z is defined ? 1 : 0 }}", "1|two|two|110"},
		// An int that does not fit the key type is no key (it would wrap)
		{"small int map", "[{{ u8Map[-1] }}{{ u8Map[256] }}{{ i8Map[256] }}]{{ u8Map[255] }}{{ i8Map[0] }}", "[]UZ"},
		{"in over many maps", "{{ 5 in maps ? 'y' : 'n' }}", "n"},
		{"in looks at a Go map's values", "{{ 2 in goMap ? 'y' : 'n' }}{{ 'a' in goMap ? 'y' : 'n' }}{{ 'value' in strMap ? 'y' : 'n' }}{{ 'key' in strMap ? 'y' : 'n' }}", "ynyn"},
		{"defined item of a sequence by attribute", "{% set items = ['a', 'b'] %}{{ items.3 is defined ? 'y' : 'n' }}{{ items.1 is defined ? 'y' : 'n' }}{{ ['a'].1 is defined ? 'y' : 'n' }}", "nyn"},
		{"defined method of a slice type", "{{ list.Total is defined ? 'y' : 'n' }}{{ list.1 is defined ? 'y' : 'n' }}{{ list.2 is defined ? 'y' : 'n' }}{{ list.foo is defined ? 'y' : 'n' }}", "yynn"},
		{"falsy values", "{{ float0 ? 'T' : 'F' }}{{ int8zero ? 'T' : 'F' }}{{ zeroStr ? 'T' : 'F' }}", "FFF"},
		{"hash loop in written order", "{% for k, v in {'b': 2, 'a': 1, 'c': 3} %}{{ k }}{{ v }}{% endfor %}", "b2a1c3"},
		{"Go map loop in key order", "{% for k, v in goMap %}{{ k }}{{ v }}{% endfor %}", "a1b2c3"},
		{"loop restores outer variable", "{% set i = 'outer' %}{% for i in [1, 2] %}{{ i }}{% endfor %}{{ i }}", "12outer"},
		{"loop variable does not leak", "{% for i in [1] %}{% endfor %}[{{ i }}][{{ loop }}]", "[][]"},
		{"a string is not iterated", "{% for c in 'ağb' %}{{ c }}{% else %}e{% endfor %}{{ 'ab' is iterable ? 'y' : 'n' }}{{ 'a' in 'ab' ? 'y' : 'n' }}", "eny"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderString(t, tt.source, context); got != tt.want {
				t.Errorf("%s\n got: %q\nwant: %q", tt.source, got, tt.want)
			}
		})
	}
}

func TestRenderDoesNotModifyContext(t *testing.T) {
	context := map[string]interface{}{"name": "Ali"}
	renderString(t, "{% set name = 'Veli' %}{% set other = 1 %}{{ name }}", context)
	if len(context) != 1 || context["name"] != "Ali" {
		t.Errorf("context changed: %v", context)
	}
}

func TestIncludeWithVariablesDoesNotLeak(t *testing.T) {
	engine := New()
	engine.RegisterString("partial", "{{ title }}")
	engine.RegisterString("page", "{% include 'partial' with {'title': 'inner'} %}|{{ title }}")
	got, err := engine.Render("page", map[string]interface{}{"title": "outer"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "inner|outer" {
		t.Errorf("got %q, want %q", got, "inner|outer")
	}
}

func TestDefinedTestSeesNullVariables(t *testing.T) {
	got := renderString(t, "{{ x is defined ? 'y' : 'n' }}{{ y is defined ? 'y' : 'n' }}", map[string]interface{}{"x": nil})
	if got != "yn" {
		t.Errorf("got %q, want %q", got, "yn")
	}
}

func TestBinaryOperators(t *testing.T) {
	ctx := NewRenderContext(New().environment, map[string]interface{}{"set": "v", "null": nil}, nil)
	defer ctx.Release()

	lit := func(v interface{}) Node { return NewLiteralNode(v, 1) }
	tests := []struct {
		name string
		node Node
		want string
	}{
		{"floor division", NewBinaryNode("//", lit(7), lit(2), 1), "3"},
		{"negative floor division", NewBinaryNode("//", lit(-7), lit(2), 1), "-4"},
		{"power", NewBinaryNode("**", lit(2), lit(10), 1), "1024"},
		{"range", NewBinaryNode("..", lit(1), lit(3), 1), "[1 2 3]"},
		{"coalesce undefined", NewBinaryNode("??", NewVariableNode("missing", 1), lit("d"), 1), "d"},
		{"coalesce null", NewBinaryNode("??", NewVariableNode("null", 1), lit("d"), 1), "d"},
		{"coalesce set", NewBinaryNode("??", NewVariableNode("set", 1), lit("d"), 1), "v"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ctx.EvaluateExpression(tt.node)
			if err != nil {
				t.Fatal(err)
			}
			if s := fmt.Sprint(got); s != tt.want {
				t.Errorf("got %q, want %q", s, tt.want)
			}
		})
	}

	// The right side of ?? is not evaluated when the left is set
	if _, err := ctx.EvaluateExpression(NewBinaryNode("??", lit("x"), NewFunctionNode("nope", nil, 1), 1)); err != nil {
		t.Errorf("right side of ?? evaluated: %v", err)
	}
}

func TestMatchesUsesGoRegexpClasses(t *testing.T) {
	ctx := NewRenderContext(nil, nil, nil)
	defer ctx.Release()
	for pattern, want := range map[string]bool{`/^\d+$/`: true, `/^[\d]+$/`: true, `/^\w+$/`: true, `/^\s+$/`: false} {
		got, err := ctx.evaluateBinaryOp("matches", "123", pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%q matches %s = %v, want %v", "123", pattern, got, want)
		}
	}
}

// null is 0 in arithmetic, so reduce works without an initial value
func TestNullArithmetic(t *testing.T) {
	for src, want := range map[string]string{
		`{{ null + 1 }}`:    "1",
		`{{ -missing }}`:    "0",
		`{{ -0 }}`:          "0",
		`{{ missing * 2 }}`: "0",
		`{{ [1, 2, 3]|reduce((c, v) => c + v) }}`: "6",
		`{{ null < 1 ? 'y' : 'n' }}`:              "y",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

// null compares as in PHP 8: equal to "", 0, false and [], not to "0"
func TestNullEquality(t *testing.T) {
	for src, want := range map[string]string{
		`{{ missing == 0 ? 'y' : 'n' }}`:  "y",
		`{{ null == '' ? 'y' : 'n' }}`:    "y",
		`{{ null == false ? 'y' : 'n' }}`: "y",
		`{{ null == [] ? 'y' : 'n' }}`:    "y",
		`{{ null == null ? 'y' : 'n' }}`:  "y",
		`{{ null == 'a' ? 'y' : 'n' }}`:   "n",
		`{{ null == '0' ? 'y' : 'n' }}`:   "n",
		`{{ 1 == null ? 'y' : 'n' }}`:     "n",
		`{{ missing != 0 ? 'y' : 'n' }}`:  "n",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

// A filter that returns null gives null, not an empty string
func TestFilterReturnsNull(t *testing.T) {
	for src, want := range map[string]string{
		`{% set y = x|default(null) %}{{ y ?? 'n' }}`: "n",
		`{{ []|first is null ? 'y' : 'n' }}`:          "n",
		// An empty array's first and last are false, as PHP's current()
		`{{ []|first is same as(false) ? 'y' : 'n' }}`:       "y",
		`{{ {}|last is same as(false) ? 'y' : 'n' }}`:        "y",
		`{{ null|first is same as('') ? 'y' : 'n' }}`:        "y",
		`{{ ([]|first) == '' ? 'y' : 'n' }}`:                 "y",
		`{% for v in x|default(null) %}{{ v }}{% endfor %}.`: ".",
		`{{ []|first }}|{{ []|last|upper }}`:                 "|",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

// import _self imports the current template's macros, also when they are
// defined after the import
func TestImportSelf(t *testing.T) {
	engine := New()
	sources := map[string]string{
		"import": `{% import _self as f %}{{ f.m(3) }}{% macro m(v) %}<{{ v }}>{% endmacro %}`,
		"from":   `{% from _self import m as g %}{{ g(4) }}{% macro m(v) %}<{{ v }}>{% endmacro %}`,
	}
	wants := map[string]string{"import": "<3>", "from": "<4>"}
	for name, src := range sources {
		if err := engine.RegisterString(name, src); err != nil {
			t.Fatal(err)
		}
		got, err := engine.Render(name, nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got != wants[name] {
			t.Errorf("%s: got %q, want %q", name, got, wants[name])
		}
	}

	// A parsed, unnamed template too
	if got := renderString(t, sources["import"], nil); got != "<3>" {
		t.Errorf("parsed: got %q, want %q", got, "<3>")
	}
}

// A child template's top-level tags run before its parent renders, and its
// blocks render as part of it: _self and relative paths are the child's
func TestChildTemplateTopLevel(t *testing.T) {
	engine := New()
	templates := map[string]string{
		"base":           `[{% block b %}{% endblock %}]{% macro m(v) %}base{{ v }}{% endmacro %}`,
		"macros":         `{% macro m(v) %}<{{ v }}>{% endmacro %}`,
		"pages/part":     `pages/part`,
		"part":           `part`,
		"pages/import":   `{% extends 'base' %}{% import 'macros' as f %}{% block b %}{{ f.m(1) }}{% endblock %}`,
		"pages/from":     `{% extends 'base' %}{% from 'macros' import m as g %}{% block b %}{{ g(2) }}{% endblock %}`,
		"pages/set":      `{% extends 'base' %}{% set x = 3 %}{% block b %}{{ x }}{% endblock %}`,
		"pages/self":     `{% extends 'base' %}{% block b %}{% import _self as f %}{{ f.m(4) }}{% endblock %}{% macro m(v) %}<{{ v }}>{% endmacro %}`,
		"pages/selfcall": `{% extends 'base' %}{% block b %}{{ _self.n(5) }}{% endblock %}{% macro n(v) %}<{{ v }}>{% endmacro %}`,
		"pages/include":  `{% extends '../base' %}{% block b %}{% include './part' %}{% endblock %}`,
		"pages/parent":   `{% extends 'pages/mid' %}{% block b %}{{ parent() }}{% endblock %}`,
		"pages/mid":      `{% extends 'base' %}{% block b %}{% import _self as f %}{{ f.m(6) }}{% include './part' %}{% endblock %}{% macro m(v) %}mid{{ v }}{% endmacro %}`,
		"base2":          `{% macro m(v) %}base{{ v }}{% endmacro %}[{% block b %}{% endblock %}]{{ _self.m(0) }}`,
		"pages/clash":    `{% extends 'base2' %}{% block b %}{{ _self.m(7) }}{% endblock %}{% macro m(v) %}<{{ v }}>{% endmacro %}`,
	}
	for name, src := range templates {
		if err := engine.RegisterString(name, src); err != nil {
			t.Fatal(name, err)
		}
	}
	for name, want := range map[string]string{
		"pages/import":   "[<1>]",
		"pages/from":     "[<2>]",
		"pages/set":      "[3]",
		"pages/self":     "[<4>]",
		"pages/selfcall": "[<5>]",
		"pages/include":  "[pages/part]",
		"pages/parent":   "[mid6pages/part]",
		"pages/clash":    "[<7>]base0",
	} {
		got, err := engine.Render(name, nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

// A macro call is a value, its output, not a func pointer
func TestMacroCallAsValue(t *testing.T) {
	macro := `{% macro m(v) %}<{{ v }}>{% endmacro %}`
	for src, want := range map[string]string{
		`{{ [_self.m(2)]|join }}`:                   "&lt;2&gt;",
		`{{ [_self.m(2)]|join|raw }}`:               "<2>",
		`{% set r = _self.m(1) %}[{{ r }}]`:         "[<1>]",
		`{% if _self.m(1) == '<1>' %}eq{% endif %}`: "eq",
		`{{ [m(3)]|first }}`:                        "<3>",
	} {
		if got := renderString(t, macro+src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

// }} closing a hash inside a variable tag, or in a string, does not end the tag
func TestTagEndInsideBraces(t *testing.T) {
	for src, want := range map[string]string{
		`{{ {a:{b:1}}|length }}`:                  "1",
		`{{ {a:1, ...{b:2}}|join }}`:              "12",
		`{{ {a:1}|length}}`:                       "1",
		`{{ {a:{b:'x'}}.a.b -}} |`:                "x|",
		`{{ '}}' }}{{ "{" }}`:                     "}}{",
		`{% set x = {a:{b:1}} %}{{ x.a.b }}`:      "1",
		`{% set s = '%}' %}{{ s }}`:               "%}",
		`{{ include('p', {v: {w: 2}}) }}`:         "2",
		`{% include 'p' with {v: {w: 3}} only %}`: "3",
	} {
		engine := New()
		engine.RegisterLoader(NewArrayLoader(map[string]string{"t": src, "p": "{{ v.w }}"}))
		if got, err := engine.Render("t", nil); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// Arithmetic on integers gives an int, as in PHP; it falls back to floats
// on overflow and for a division that is not exact
func TestIntegerArithmetic(t *testing.T) {
	ctx := map[string]interface{}{"i64": int64(5), "u8": uint8(250), "big": uint64(1 << 63)}
	for src, want := range map[string]string{
		`{{ 9007199254740993 + 0 }}`:                    "9007199254740993",
		`{{ 9007199254740993 - 2 * 1 }}`:                "9007199254740991",
		`{{ 9223372036854775807 + 1 }}`:                 "9.2233720368548E+18",
		`{{ -9223372036854775807 - 2 }}`:                "-9.2233720368548E+18",
		`{{ 4611686018427387904 * 2 }}`:                 "9.2233720368548E+18",
		`{{ 2 ** 62 }} {{ 2 ** 64 }} {{ 2 ** -1 }}`:     "4611686018427387904 1.844674407371E+19 0.5",
		`{{ (2 ** 3) is same as(8) ? 'y' : 'n' }}`:      "y",
		`{{ (10 / 2) is same as(5) ? 'y' : 'n' }}`:      "y",
		`{{ 7 / 2 }} {{ 1 / 3 > 0.33 ? 'y' : 'n' }}`:    "3.5 y",
		`{{ 7.5 % 2 }} {{ -7 % 3 }} {{ 7 % -3 }}`:       "1 -1 1",
		`{{ 7 // 2 }} {{ -7 // 2 }} {{ 7 // -2 }}`:      "3 -4 -4",
		`{{ 3 * 1.5 }} {{ '3' + 4 }} {{ null + true }}`: "4.5 7 1",
		`{{ i64 + 1 }} {{ u8 + 10 }} {{ big + 0 > 0 }}`: "6 260 1",
		`{% for i in 1..4 %}{{ i % 2 }}{% endfor %}`:    "1010",
		// Floats print with PHP's 14 significant digits
		`{{ 0.1 + 0.2 }} {{ 1 / 3 }} {{ 0.0001 }}`:      "0.3 0.33333333333333 0.0001",
		`{{ 1e20 }} {{ 0.00001 }} {{ 1e13 }}`:           "1.0E+20 1.0E-5 10000000000000",
		`{{ [0.1 + 0.2]|join }} {{ (0.1 + 0.2) ~ '' }}`: "0.3 0.3",
	} {
		if got := renderString(t, src, ctx); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
	for _, src := range []string{`{{ 1 / 0 }}`, `{{ 1 % 0 }}`, `{{ 1 // 0 }}`, `{{ 1 % 0.5 }}`} {
		engine := New()
		engine.RegisterString("t", src)
		if _, err := engine.Render("t", nil); err == nil {
			t.Errorf("%s: want a division by zero error", src)
		}
	}
}

// A child template outputs nothing outside its blocks, and no block of it is
// under another tag, as Twig's CorrectnessNodeVisitor
func TestChildBodyOutsideBlocks(t *testing.T) {
	base := `[{% block a %}A{% endblock %}]`
	for src, want := range map[string]string{
		"{% extends 'b' %}  \n {# c #} {% set x = 1 %}{% set y %}t{% endset %}{% do 1 %}{% block a %}{{ x }}{{ y }}{% endblock %}\n": "[1t]",
		"{% extends 'b' %}{% if true %} {% set x = 2 %}{% endif %}{% for i in [] %}{% endfor %}{% block a %}{{ x }}{% endblock %}":   "[2]",
		"{% extends 'b' %}{% block a %}{% if true %}{% block c %}C{% endblock %}{% endif %}{% endblock %}":                           "[C]",
		"{% extends 'b' %}\f\v{% block a %}F{% endblock %}":                                                                          "[F]",
		"{% extends 'b' %}\x00{% block a %}N{% endblock %}":                                                                          "content outside Twig blocks",
		"\xEF\xBB\xBF{% extends 'b' %}\n{% block a %}BOM{% endblock %}":                                                              "[BOM]",
		"{% embed 'b' %} {% set x = 3 %}{% block a %}{{ x }}{% endblock %}{% endembed %}":                                            "[3]",
		"{% extends 'b' %}text{% block a %}P{% endblock %}":                                                                          "content outside Twig blocks",
		"{% extends 'b' %}{{ 'x' }}{% block a %}P{% endblock %}":                                                                     "content outside Twig blocks",
		"{% extends 'b' %}{% include 'b' %}":                                                                                         "content outside Twig blocks",
		"{% extends 'b' %}{% if true %}x{% endif %}":                                                                                 "content outside Twig blocks",
		"{% embed 'b' %}text{% endembed %}":                                                                                          "content outside Twig blocks",
		"{% extends 'b' %}{% if true %}{% block a %}P{% endblock %}{% endif %}":                                                      `a "block" tag cannot be under a "if" tag (line 1)`,
		"{% extends 'b' %}{% for i in [1] %}\n{% block a %}P{% endblock %}{% endfor %}":                                              `a "block" tag cannot be under a "for" tag (line 1) at line 2`,
	} {
		engine := New()
		engine.RegisterString("b", base)
		err := engine.RegisterString("p", src)
		got := ""
		if err == nil {
			got, err = engine.Render("p", nil)
		}
		if strings.HasPrefix(want, "[") {
			if got != want || err != nil {
				t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %q, %v, want an error with %q", src, got, err, want)
		}
	}
}

// import and from take the macros of a template without rendering it, as
// Twig: its output, its errors and its parent do not matter
func TestImportDoesNotRender(t *testing.T) {
	engine := New()
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"forms": `{% do missing_function() %}{% extends 'nope' %}` +
			`{% macro input(n) %}<{{ n }}>{{ _self.label(n) }}{% endmacro %}` +
			`{% macro label(n) %}[{{ n }}]{% endmacro %}`,
		"import": `{% import 'forms' as f %}{{ f.input('a') }}`,
		"from":   `{% from 'forms' import input as i, label %}{{ i('b') }}{{ label('c') }}`,
	}))
	for name, want := range map[string]string{"import": "<a>[a]", "from": "<b>[b][c]"} {
		if got, err := engine.Render(name, nil); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
}

// A macro sees its arguments, the globals and the imports of its template,
// not the variables of the template that calls it, as in Twig
func TestMacroScope(t *testing.T) {
	engine := New()
	engine.AddGlobal("site", "S")
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"forms": `{% macro input(n) %}<{{ n }}>{% endmacro %}`,
		"lib": `{% import 'forms' as forms %}{% from 'forms' import input as inp %}` +
			`{% macro wrap(n) %}{{ forms.input(n) }}{{ inp(n) }}{{ g ?? 'none' }}{% endmacro %}`,
		"vars":    `{% set g = 1 %}{% macro m(a) %}{{ a }}|{{ g ?? 'undef' }}|{{ site }}|{{ v ?? 'undef' }}{% endmacro %}{{ _self.m(2) }}`,
		"import":  `{% import 'forms' as forms %}{% macro m() %}{{ forms.input('x') }}{% endmacro %}{{ _self.m() }}`,
		"from":    `{% from 'forms' import input %}{% macro m() %}{{ input('y') }}{% endmacro %}{{ _self.m() }}`,
		"other":   `{% import 'lib' as lib %}{% set g = 'caller' %}{{ lib.wrap('z') }}`,
		"arg":     `{% import 'forms' as forms %}{% macro m(forms) %}{{ forms }}{{ missing ?? '-' }}{{ forms }}{% endmacro %}{{ _self.m('P') }}`,
		"fromarg": `{% from 'forms' import input, input as i %}{% macro m(input, i) %}{{ missing ?? '-' }}{{ input }}-{{ i }}{% endmacro %}{{ _self.m('Q', 'R') }}`,
		"self": `{% macro label(t) %}[{{ t }}]{% endmacro %}{% macro input(label) %}{{ label }}{% endmacro %}` +
			`{{ _self.input('L') }} {% set label = 'top' %}{{ label }}`,
		"set": `{% macro m(a) %}{% set a = a ~ '!' %}{{ a }}{% endmacro %}{% set a = 'outer' %}{{ _self.m('in') }}{{ a }}`,
		"loop": `{% import 'forms' as forms %}{% from 'forms' import input %}` +
			`{% macro m() %}{% for i in 1..2 %}{{ forms.input(i) }}{% endfor %}{{ forms.input('e') }}{{ input('f') }}{% endmacro %}{{ _self.m() }}`,
	}))
	for name, want := range map[string]string{
		"vars":    "2|undef|S|undef",
		"import":  "<x>",
		"from":    "<y>",
		"other":   "<z><z>none",
		"arg":     "P-P",
		"fromarg": "-Q-R",
		"self":    "L top",
		"set":     "in!outer",
		"loop":    "<1><2><e><f>",
	} {
		if got, err := engine.Render(name, map[string]interface{}{"v": "V"}); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
}

// TestBlockScope checks that variables a block sets end with it, as in Twig
func TestBlockScope(t *testing.T) {
	engine := New()
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"new":      `{% block x %}{% set q = 1 %}{{ q }}{% endblock %}{{ q ?? 'n' }}`,
		"existing": `{% set q = 0 %}{% block x %}{{ q }}{% set q = 1 %}{{ q }}{% endblock %}{{ q }}`,
		"nested":   `{% block a %}{% set q = 1 %}{% block b %}{% set q = 2 %}{{ q }}{% endblock %}{{ q }}{% endblock %}{{ q ?? 'n' }}`,
		"loop":     `{% block a %}{% for i in 1..2 %}{% set q = i %}{% endfor %}{% set r = 1 %}{{ q ?? 'n' }}{% endblock %}{{ r ?? 'n' }}`,
		"inloop":   `{% set q = 0 %}{% for i in 1..2 %}{% block a %}{% set q = q + i %}{{ q }}{% endblock %}{% endfor %}{{ q }}`,
		"base":     `{% block a %}{% set p = 1 %}{% endblock %}{{ q ?? 'n' }}{{ p ?? 'n' }}`,
		"child":    `{% extends 'base' %}{% block a %}{% set q = 1 %}{{ parent() }}{{ p ?? 'n' }}{{ q }}{% endblock %}`,
	}))
	for name, want := range map[string]string{
		"new":      "1n",
		"existing": "010",
		"nested":   "21n",
		"loop":     "nn",
		"inloop":   "120",
		"child":    "n1nn",
	} {
		if got, err := engine.Render(name, nil); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
}

// A filter chain evaluates as Twig's nested calls: the base value first, then
// each filter's arguments, innermost filter first
func TestFilterChainEvaluationOrder(t *testing.T) {
	engine := New()
	var order []interface{}
	engine.AddFunction("f", func(args ...interface{}) (interface{}, error) {
		order = append(order, args[0])
		return args[0], nil
	})
	engine.AddFilter("pass", func(value interface{}, args ...interface{}) (interface{}, error) {
		return value, nil
	})
	engine.RegisterString("t", `{{ f('base')|pass(f('a1'))|pass(f('a2'), f('a3')) }}`)
	got, err := engine.Render("t", nil)
	if err != nil || got != "base" || fmt.Sprint(order) != "[base a1 a2 a3]" {
		t.Errorf("got %q, %v, order %v, want base, order [base a1 a2 a3]", got, err, order)
	}
}
