package twig

import (
	"strings"
	"sync"
	"testing"
)

// renderString parses and renders tpl, failing the test on any error
func renderString(t *testing.T, tpl string, ctx map[string]interface{}) string {
	t.Helper()
	e := New()
	if err := e.RegisterString("t", tpl); err != nil {
		t.Fatalf("%s: parse error: %v", tpl, err)
	}
	got, err := e.Render("t", ctx)
	if err != nil {
		t.Fatalf("%s: render error: %v", tpl, err)
	}
	return got
}

func TestParserExpressions(t *testing.T) {
	ctx := map[string]interface{}{
		"name": "bob",
		"arr":  []int{1, 2},
		"grid": [][]string{{"a", "b"}, {"c", "d"}},
		"obj":  map[string]interface{}{"items": []map[string]interface{}{{"name": "x"}}},
	}
	cases := []struct{ tpl, want string }{
		// Precedence
		{`{{ 1 + 2 * 3 * 4 }}`, "25"},
		{`{{ 2 * 3 + 4 * 5 }}`, "26"},
		{`{{ 10 - 2 - 3 }}`, "5"},
		{`{{ (1 + 2) * 3 }}`, "9"},
		{`{{ -2 + 5 }}`, "3"},
		{`{{ 1 + 2 ~ 3 }}`, "24"}, // ~ binds tighter than +, as in Twig
		{`{{ 1 < 2 == true }}`, "1"},
		{`{{ not (1 == 2) }}`, "1"},
		{`{{ 1 == 1 and 2 > 1 }}`, "1"},
		// Filters, subscripts and attributes on the right of an operator
		{`{{ 'a' ~ name|upper }}`, "aBOB"},
		{`{{ 1 + arr[1] }}`, "3"},
		{`{{ -arr[1] }}`, "-2"},
		{`{{ obj.items[0].name }}`, "x"},
		{`{{ name|default('x')|upper ~ '!' }}`, "BOB!"},
		{`{{ obj.items|length > 0 and name == 'bob' }}`, "1"},
		// Ternaries
		{`{{ name is defined ? 'y' : 'n' }}`, "y"},
		{`{{ 'x' in ['x'] ? 1 : 2 }}`, "1"},
		{`{{ false ? 'y' }}|`, "|"},
		{`{{ '' ?: 'e' }}`, "e"},
		// ?: binds tighter than ? :, and is right associative, as Twig's
		{`{{ 1 ?: 0 ? 'a' : 'b' }}|{{ 'v' ?: 0 ? 'a' }}|{{ 1 ? : 0 ? 'a' : 'b' }}|{{ 0 ?: null ?: 'c' }}|{{ 0 ? 1 : 0 ?: 'e' }}`, "a|a|a|c|e"},
		// "? :" with spaces is ?:, as Twig's ternary_operator_nothen fixture
		{`{{ 'YES' ? : 'NO' }}{{ 0 ? : 'NO' }}{{ 'YES' ?  : 'NO' }}{{ 0 ?     : 'NO' }}`, "YESNOYESNO"},
		// ** binds tighter than a unary minus, as Twig's power fixture
		{`{% set a = 4 %}{{ -1**0 }} {{ (-1)**0 }} {{ -a**0 }} {{ (-a)**0 }} {{ (-2)**(-3) }} {{ -2**2**3 }} {{ -2 * 3 }}`, "-1 1 -1 1 -0.125 -256 -6"},
		// Tests
		{`{{ 6 is divisible by(3) ? 'd' : 'n' }}`, "d"},
		{`{{ 6 is divisible by 3 ? 'd' : 'n' }}{{ 7 is not divisible by 3 and true }}`, "d1"},
		{`{% set h = {n: 2} %}{{ 6 is divisible by h.n }}`, "1"},
		{`{{ false is same as false }}{{ name is same as 'bob' ? 'y' : 'n' }}`, "1y"},
		{`{{ name is not null ? 'y' : 'n' }}`, "y"},
		{`{{ zz not defined ? 'u' : 'd' }}`, "u"},
		{`{{ name starts with 'b' }}`, "1"},
		// Literals
		{`{% set h = {k: 1, 'j': 2,} %}{{ h.k }}{{ h['j'] }}`, "12"},
		{`{{ [1, 2,]|length }}`, "2"},
		{`{{ "a}}b" }}`, "a}}b"},
		{`{{ 'it\'s' }}`, "it's"},
		{`{{ 5 % 3 }}`, "2"},
		// Numeric attributes and slices
		{`{{ arr.1 }}`, "2"},
		{`{{ grid.1.0 }}`, "c"},
		{`{{ 'abcd'[1:2] }}`, "bc"},
		{`{{ 'abcd'[:2] }}`, "ab"},
		{`{{ 'abcd'[2:] }}`, "cd"},
		{`{{ [1, 2, 3][1:]|join(',') }}`, "2,3"},
		{`{{ arr[true ? 0 : 1] }}`, "1"},
		// Set forms
		{`{% set a, b = 1, 'x' ~ 2 %}{{ a }}{{ b }}`, "1x2"},
		{`{% set a, b = 1, 2 %}{% set a, b = b, a %}{{ a }}{{ b }}`, "21"},
		{`{% set x %}hi {{ name }}{% endset %}{{ x|upper }}`, "HI BOB"},
		{`{%- set x -%} y {%- endset -%}[{{ x }}]`, "[y]"},
		{`{% set x %}{% endset %}[{{ x }}]`, "[]"},
		{`{% set x = 5 + 10 %}{{ x }}`, "15"},
		// String interpolation
		{`{{ "a#{1 + 1}b" }}`, "a2b"},
		{`{{ 'a#{1 + 1}b' }}`, "a#{1 + 1}b"},
		{`{{ "#{name|upper} #{ {k: 'v'}.k } #{"q"}" }}`, "BOB v q"},
		{`{{ "x\#{name}" }}`, "x#{name}"},
		{`{{ "#{name}"|upper }}`, "BOB"},
		// with
		{`{% with {a: 1} %}{{ a }}{{ name }}{% endwith %}`, "1bob"},
		{`{% with {a: 1} only %}{{ a }}[{{ name }}]{% endwith %}`, "1[]"},
		{`{% with %}{% set z = 1 %}{% endwith %}[{{ z }}]`, "[]"},
		{`{%- with -%} a {%- endwith -%}`, "a"},
		// Bitwise operators
		{`{{ 5 b-and 3 }}{{ 5 b-or 3 }}{{ 5 b-xor 3 }}`, "176"},
		{`{{ 1 b-or 2 == 3 }}`, "1"}, // b-or binds looser than ==
		// Arrow functions
		{`{{ [1, 2]|map(x => x * 2)|join(',') }}`, "2,4"},
		{`{{ arr|map((v, k) => k ~ ':' ~ v)|join(',') }}`, "0:1,1:2"},
		{`{% set h = {a: 1, b: 2}|map(v => v + name|length) %}{{ h.a }}{{ h.b }}`, "45"},
		{`{{ [1, 2, 3, 4]|filter(v => v is even)|join(',') }}`, "2,4"},
		{`{{ [1, 2, 3]|reduce((c, v) => c ~ v) }}`, "123"},
		{`{{ [1, 2, 3]|reduce((c, v) => c + v, 10) }}`, "16"},
		{`{{ [1, 5, 7]|find(v => v > 3) }}`, "5"},
		{`{{ [1]|find(v => v > 3) }}|`, "|"},
		{`{% set x = 1 %}{{ [5]|map(x => x)|first }}{{ x }}`, "51"},
		// xor binds between or and and
		{`{{ true xor false ? 'y' : 'n' }}{{ true xor true ? 'y' : 'n' }}`, "yn"},
		{`{{ true or true xor true ? 'y' : 'n' }}`, "y"},
		// <=>
		{`{{ 1 <=> 2 }}{{ 2 <=> 2 }}{{ 'b' <=> 'a' }}`, "-101"},
		{`{{ [3, 1, 2]|sort((a, b) => b <=> a)|join }}`, "321"},
		// === and !==, as same as
		{`{{ 1 === 1 ? 'y' : 'n' }}{{ 1 === '1' ? 'y' : 'n' }}{{ 1 !== true ? 'y' : 'n' }}{{ 1 + 1 === 2 ? 'y' : 'n' }}`, "ynyy"},
		// A test argument without parentheses is an expression
		{`{{ -12 is same as -12 ? 'y' : 'n' }}{{ 4 is same as 2 ** 2 ? 'y' : 'n' }}{{ 6 is divisible by -3 ? 'y' : 'n' }}`, "yyy"},
		// starts with and ends with need two strings
		{`{{ 'foo' ends with 'o' ? 'y' : 'n' }}{{ 1 ends with true ? 'y' : 'n' }}{{ 12 starts with '1' ? 'y' : 'n' }}{{ '' starts with false ? 'y' : 'n' }}`, "ynnn"},
		{`{% set s %}ab{% endset %}{{ s starts with 'a' ? 'y' : 'n' }}{{ s|trim starts with 'a' ? 'y' : 'n' }}{{ s|upper starts with 'A' ? 'y' : 'n' }}`, "nny"},
		// Dynamic attribute: obj.(expr), macros.(name)(args)
		{`{% set k = 'name' %}{% set user = {name: 'bob'} %}{{ user.(k) }}{{ user.(k)|upper }}{{ arr.(1) }}{{ arr.(0 + 1) is defined ? 'y' : 'n' }}`, "bobBOB2y"},
		{`{% import _self as m %}{% set n = 'hel' %}{{ m.(n ~ 'lo')('x') }}{{ _self.(n ~ 'lo')('y') }}{{ m.(n) is defined ? 'y' : 'n' }}{% macro hello(a) %}hi {{ a }}{% endmacro %}`, "hi xhi yn"},
		// has some, has every
		{`{{ ([1, 2] has some v => v > 1) ? 'y' : 'n' }}{{ ([1, 2] has every v => v > 1) ? 'y' : 'n' }}`, "yn"},
		{`{{ ([] has some v => v) ? 'y' : 'n' }}{{ ([] has every v => v) ? 'y' : 'n' }}`, "ny"},
		{`{{ ({a: 1, b: 2} has every (v, k) => k != 'c') ? 'y' : 'n' }}`, "y"},
		// Spread
		{`{{ [1, ...[2, 3], 4, ...arr]|join }}`, "123412"},
		{`{{ [...arr]|join }}{{ [...[]]|length }}`, "120"},
		{`{% set h = {a: 1, ...{b: 2, a: 3}} %}{{ h.a }}{{ h.b }}`, "32"},
		{`{% set h = {...{a: 1, b: 2}, a: 3} %}{{ h.a }}{{ h.b }}`, "32"},
		{`{{ {...arr}|keys|join }}`, "01"},
		// Number literals
		{`{{ 1e3 }} {{ 1_000 + 1 }} {{ 2.5E-1 }} {{ 1_0.5 }}`, "1000 1001 0.25 10.5"},
		{`{{ (1..3)|join }}{{ arr.1 }}`, "1232"},
		// Tags with no effect
		{`a{% flush %}b{% deprecated 'gone' package='x' version='1' %}c{% types {x: 'int', y?: 'string'} %}d`, "abcd"},
		{`a{% deprecated 'gone' ~ s %}b{% types x: 'int', y ?: 'string', %}c{% types {} %}d`, "abcd"},
	}
	for _, c := range cases {
		if got := renderString(t, c.tpl, ctx); got != c.want {
			t.Errorf("%s: got %q, want %q", c.tpl, got, c.want)
		}
	}
}

func TestParserTernaryOfNames(t *testing.T) {
	// The old tokenizer took "c ? a : b" for a single variable name
	tpl := `{% macro m(c, a, b) %}{{ c ? a : b }}{% endmacro %}{{ _self.m(true, 'x', 'y') }}|{{ c ? a : b }}`
	got := renderString(t, tpl, map[string]interface{}{"c": false, "a": "p", "b": "q"})
	if got != "x|q" {
		t.Errorf("got %q, want %q", got, "x|q")
	}
}

func TestParserNewOperators(t *testing.T) {
	cases := []struct{ expr, op string }{
		{"a ?? b", "??"},
		{"2 ** 3", "**"},
		{"7 // 2", "//"},
		{"1..3", ".."},
	}
	for _, c := range cases {
		p := &Parser{}
		root, err := p.Parse("{{ " + c.expr + " }}")
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		print, ok := root.(*RootNode).Children()[0].(*PrintNode)
		if !ok {
			t.Fatalf("%s: expected a print node", c.expr)
		}
		bin, ok := print.expression.(*BinaryNode)
		if !ok || bin.operator != c.op {
			t.Errorf("%s: got %#v, want binary %q", c.expr, print.expression, c.op)
		}
	}

	// ** is right associative
	p := &Parser{}
	root, err := p.Parse("{{ 2 ** 3 ** 2 }}")
	if err != nil {
		t.Fatal(err)
	}
	bin := root.(*RootNode).Children()[0].(*PrintNode).expression.(*BinaryNode)
	if _, ok := bin.right.(*BinaryNode); !ok {
		t.Errorf("2 ** 3 ** 2 should parse as 2 ** (3 ** 2)")
	}
}

func TestParserTrimVariants(t *testing.T) {
	cases := []struct{ tpl, want string }{
		{"[{{ name -}} ]", "[bob]"},
		{"{% set x = 1 -%}  {{ x }}", "1"},
		{"{%- for i in [1,2] -%} {{ i }} {%- else -%} e {%- endfor -%}", "12"},
		{"{%- if true -%} a {%- elseif false -%} b {%- else -%} c {%- endif -%}", "a"},
		{"{%- spaceless -%} <b> x </b> {%- endspaceless -%}", "<b> x </b>"},
		{"{%- do 1 + 1 -%}ok", "ok"},
		{"{%- apply upper -%} a {%- endapply -%}", "A"},
	}
	ctx := map[string]interface{}{"name": "bob"}
	for _, c := range cases {
		if got := renderString(t, c.tpl, ctx); got != c.want {
			t.Errorf("%q: got %q, want %q", c.tpl, got, c.want)
		}
		// Templates over 4KB used to take a different tokenizer path
		big := strings.Repeat("x", 5000) + c.tpl
		if got := renderString(t, big, ctx); got != strings.Repeat("x", 5000)+c.want {
			t.Errorf("large %q: got %q", c.tpl, strings.TrimLeft(got, "x"))
		}
	}
}

func TestParserErrors(t *testing.T) {
	cases := []struct{ tpl, want string }{
		{"{{ 'abc }}", "unterminated string"},
		{"{{ a @ b }}", "unexpected character"},
		{"line1\n{{ a + }}", "line 2"},
		{"{{ a b }}", `found "b"`},
		{"{{ 42.field }}", "no attributes"},
		{"{% set a, b = 1 %}", "same number"},
		{"{% set x %}hi", "missing endset"},
		{`{{ "a#{b" }}`, "unterminated string"},
		{"{% with %}hi", "missing endwith"},
	}
	for _, c := range cases {
		p := &Parser{}
		_, err := p.Parse(c.tpl)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got error %v, want it to contain %q", c.tpl, err, c.want)
		}
	}
}

// guard renders its body when the function, filter or test exists, and its
// else body when not; the body may call what does not exist
func TestSequenceMappingTrueFalseTests(t *testing.T) {
	type user struct{ Name string }
	ctx := map[string]interface{}{
		"list": []string{"a"}, "hash": map[string]int{"a": 1}, "user": user{"x"}, "ptr": &user{"y"},
		"t": true, "f": false, "n": nil, "s": "a", "zero": 0, "empty": map[string]int{},
	}
	for src, want := range map[string]string{
		`{{ [] is sequence }}{{ list is sequence }}{{ hash is sequence }}{{ s is sequence }}{{ n is sequence }}`:     "11",
		`{{ {a: 1} is mapping }}{{ hash is mapping }}{{ user is mapping }}{{ ptr is mapping }}{{ list is mapping }}`: "1111",
		`{{ n is mapping }}{{ s is mapping }}`: "",
		// as Twig's array_is_list: an empty hash or one keyed 0, 1, 2... in
		// order is a sequence, not a mapping
		`{{ {} is sequence ? 'y':'n' }}{{ {0: 1, 1: 2} is sequence ? 'y':'n' }}{{ {1: 1} is sequence ? 'y':'n' }}{{ {} is mapping ? 'y':'n' }}{{ {0: 1} is mapping ? 'y':'n' }}{{ {1: 1} is mapping ? 'y':'n' }}`: "yynnny",
		`{{ empty is sequence ? 'y':'n' }}{{ empty is mapping ? 'y':'n' }}{{ [1, 2]|filter(v => v > 1) is sequence ? 'y':'n' }}`:                                                                                  "ynn",
		// as Twig's TrueTest: true in a condition; Twig has no false test
		`{{ t is true ? 'y':'n' }}{{ 1 is true ? 'y':'n' }}{{ s is true ? 'y':'n' }}{{ f is true ? 'y':'n' }}{{ zero is true ? 'y':'n' }}{{ '0' is true ? 'y':'n' }}{{ n is true ? 'y':'n' }}`: "yyynnnn",
		// PHP's truthiness in arrow functions and bool arguments too
		`{{ ['0', 'a', 0, '']|filter(v => v)|join(',') }}|{{ [1, 2]|reverse('0')|keys|join }}`:                     "a|01",
		`{{ t is not true ? 'y' : 'n' }}{{ (1 == 1) is true ? 'y' : 'n' }}{% guard test mapping %}g{% endguard %}`: "nyg",
	} {
		if got := renderString(t, src, ctx); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

// Assignment is an expression, as Twig 3.23's SetBinary and its sequence
// and mapping destructuring
func TestAssignmentExpression(t *testing.T) {
	for src, want := range map[string]string{
		`{{ (y = 3) + 1 }}{{ y }}`:                                    "43",
		`{% do [a, , b] = [1, 2, 3] %}{{ a }}{{ b }}`:                 "13",
		`{% do {p, q: r} = {p: 1, q: 2} %}{{ p }}{{ r }}`:             "12",
		`{% do {"k": v} = {k: 7} %}{{ v }}`:                           "7",
		`{% do [a, b] = [1, 2, 3] %}{{ a }}{{ b }}`:                   "12",
		`{{ ([a, b] = [1])|json_encode }}{{ b is null ? 'N' }}`:       "[1,null]N",
		`{{ ({p} = {p: 5})|json_encode }}`:                            "[5]",
		`{% do [a, b] = {0: 'x', 1: 'y'} %}{{ a }}{{ b }}`:            "xy",
		`{% set x = y = 2 %}{{ x }}{{ y }}`:                           "22",
		`{{ a = 1 ? 2 : 3 }}{{ a }}`:                                  "22",
		`{% if (z = 0) %}t{% else %}f{% endif %}{{ z }}`:              "f0",
		`{% set c = 0 %}{% do c = c + 1 %}{% do c = c + 1 %}{{ c }}`:  "2",
		`{% for i in 1..3 %}{% do s = i %}{% endfor %}{{ s ?? 'U' }}`: "U",
		`{{ a = '<b>' }}`: "&lt;b&gt;",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}

	engine := New()
	for _, src := range []string{
		`{{ [a, , b] }}`, `{% do 1 = 2 %}`, `{{ (1 + a) = 3 }}`, `{{ true = 1 }}`,
		`{% do [] = [1] %}`, `{% do [,] = [1] %}`, `{% do {} = {a: 1} %}`,
		`{% do [a.b] = [1] %}`, `{% do [true] = [1] %}`, `{% do {k: v.x} = {k: 7} %}`,
		`{{ n ?: y = 1 }}`,
	} {
		if _, err := engine.ParseTemplate(src); err == nil {
			t.Errorf("%s: expected a syntax error", src)
		}
	}
	for _, src := range []string{`{% do [a] = 'str' %}`, `{{ [a, b] = 5 }}`} {
		tmpl, err := engine.ParseTemplate(src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if _, err := tmpl.Render(nil); err == nil {
			t.Errorf("%s: expected an error", src)
		}
	}
}

func TestGuardTag(t *testing.T) {
	for src, want := range map[string]string{
		`{% guard function range %}y{% endguard %}`:                                                "y",
		`{% guard function nope %}{{ nope() }}{% endguard %}.`:                                     ".",
		`{% guard function nope %}{{ nope() }}{% else %}n{% endguard %}`:                           "n",
		`{% guard filter upper %}{{ 'a'|upper }}{% else %}n{% endguard %}`:                         "A",
		`{% guard filter nope %}{{ 'a'|nope }}{% else %}n{% endguard %}`:                           "n",
		`{% guard test odd %}{{ 1 is odd }}{% endguard %}`:                                         "1",
		`{% guard test nope %}y{% else %}n{% endguard %}`:                                          "n",
		`{% guard test same as %}y{% else %}n{% endguard %}`:                                       "y",
		`{% guard test divisible by %}y{% else %}n{% endguard %}`:                                  "y",
		`{% guard test same is %}y{% else %}n{% endguard %}`:                                       "n",
		`{% guard test two words %}{{ 'a' is two words('b') }}{% else %}n{% endguard %}`:           "n",
		`{% guard function block %}y{% endguard %}`:                                                "y",
		`{% for i in 1..2 %}{% guard function nope %}y{% else %}{{ i }}{% endguard %}{% endfor %}`: "12",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}

	engine := New()
	engine.AddFilter("shout", func(v interface{}, args ...interface{}) (interface{}, error) {
		return "!", nil
	})
	engine.RegisterString("custom", `{% guard filter shout %}{{ 'a'|shout }}{% endguard %}`)
	if got, err := engine.Render("custom", nil); got != "!" || err != nil {
		t.Errorf("custom filter: got %q, %v", got, err)
	}

	// The guard is decided when the template is parsed, as Twig: the blocks
	// and macros of the discarded branch do not exist, and a block of the
	// same name is not defined twice
	for src, want := range map[string]string{
		`{% guard function range %}{% else %}{% block b %}{% endblock %}{% macro m() %}{% endmacro %}{% endguard %}` +
			`{{ block('b') is defined ? 'y' : 'n' }}{{ _self.m is defined ? 'y' : 'n' }}`: "nn",
		`{% guard function nope %}{% block b %}1{% endblock %}{% else %}{% block b %}2{% endblock %}{% endguard %}`: "2",
		`{% macro m() %}{% endmacro %}{{ _self.m is defined ? 'y' : 'n' }}{{ _self.x is defined ? 'y' : 'n' }}`:     "yn",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
	late := New()
	late.RegisterString("late", `{% guard filter shout %}y{% else %}n{% endguard %}`)
	late.AddFilter("shout", func(v interface{}, args ...interface{}) (interface{}, error) { return v, nil })
	if got, err := late.Render("late", nil); got != "n" || err != nil {
		t.Errorf("filter added after parsing: got %q, %v", got, err)
	}

	for src, want := range map[string]string{
		`{% guard macro m %}{% endguard %}`:      "guard type must be function, filter or test",
		`{% guard function %}{% endguard %}`:     "expected a type and a name",
		`{% guard function f %}y`:                "unclosed tag",
		`{% guard function f %}{% endif %}`:      "expected else or endguard",
		`{% guard function f x %}{% endguard %}`: "expected block end after guard",
	} {
		p := &Parser{}
		_, err := p.Parse(src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want %q", src, err, want)
		}
	}
}

// {% block name expr %} is short for {% block name %}{{ expr }}{% endblock %}
func TestBlockShorthand(t *testing.T) {
	e := New()
	for name, src := range map[string]string{
		"base":  `[{% block t %}B{% endblock %}|{% block u "<u>" %}]`,
		"child": `{% extends "base" %}{% block t title|title %}{% block u %}{{ parent() }}!{% endblock %}`,
		"esc":   `{% block t title %}{{ block('t') }}`,
	} {
		if err := e.RegisterString(name, src); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for name, want := range map[string]string{
		"base":  "[B|<u>]",
		"child": "[My &lt;Page&gt;|<u>!]",
		"esc":   "my &lt;page&gt;my &lt;page&gt;",
	} {
		got, err := e.Render(name, map[string]interface{}{"title": "my <page>"})
		if got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
	if err := New().RegisterString("bad", `{% block t a b %}`); err == nil || !strings.Contains(err.Error(), "expected block end token after block t") {
		t.Errorf("bad: got %v", err)
	}
}

// _context is the current variables as a hash and _charset is UTF-8, as in Twig
func TestSpecialVariables(t *testing.T) {
	for src, want := range map[string]string{
		`{{ _charset }}`:                                 "UTF-8",
		`{{ _context|keys|join(',') }}`:                  "a,g",
		`{% set z = 3 %}{{ _context.z ~ _context.a }}`:   "31",
		`{% for i in [5] %}{{ _context.i }}{% endfor %}`: "5",
		`{{ _context is defined ? 'y' }}`:                "y",
		`{% macro m(x) %}{{ _context.x }}{{ _context.a ?? 'n' }}{% endmacro %}{{ _self.m(2) }}`: "2n",
		`{{ include('inc', _context) }}`:         "17",
		`{% set _charset = 'x' %}{{ _charset }}`: "x",
	} {
		e := New()
		e.AddGlobal("g", 7)
		e.RegisterString("inc", "{{ a }}{{ g }}")
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		got, err := e.Render("t", map[string]interface{}{"a": 1})
		if got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// {a, b} is the hash {a: a, b: b}, as in Twig 3
func TestHashShorthand(t *testing.T) {
	for src, want := range map[string]string{
		`{{ {a, b}|json_encode|raw }}`:                         `{"a":1,"b":"x"}`,
		`{{ {a}|json_encode|raw }}`:                            `{"a":1}`,
		`{{ {a, c: 3, b,}|json_encode|raw }}`:                  `{"a":1,"c":3,"b":"x"}`,
		`{{ {a, ...{b}}|json_encode|raw }}`:                    `{"a":1,"b":"x"}`,
		`{% set h = {a, b} %}{{ h.b }}`:                        "x",
		`{{ {missing}.missing ?? 'n' }}`:                       "n",
		`{% for k, v in {b, a} %}{{ k }}={{ v }};{% endfor %}`: "b=x;a=1;",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		got, err := e.Render("t", map[string]interface{}{"a": 1, "b": "x"})
		if got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// A hash key is a name, a string, a number or an expression in parentheses,
// as in Twig
func TestHashKeys(t *testing.T) {
	for src, want := range map[string]string{
		`{{ {'a': 1, "b": 2, 3: 4, c: 5, null: 6}|json_encode|raw }}`: `{"a":1,"b":2,"3":4,"c":5,"null":6}`,
		`{{ {(1 + 1): 2, ('a' ~ 'b'): 3}|json_encode|raw }}`:          `{"2":2,"ab":3}`,
		`{{ {(1) + 1: 2}|json_encode|raw }}`:                          `{"2":2}`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
	for _, src := range []string{
		`{{ {1 + 1: 2} }}`, `{{ {'a' ~ 'b': 1} }}`, `{{ {'a'|upper: 1} }}`,
		`{{ {-1: 2} }}`, `{{ {a.b: 1} }}`, `{{ {[1]: 1} }}`, `{{ {f(): 1} }}`,
	} {
		if _, err := New().ParseTemplate(src); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
}

// A block defined twice and a misplaced extends are parse errors, as in Twig
func TestInheritanceParseErrors(t *testing.T) {
	for src, want := range map[string]string{
		"{% block a %}1{% endblock %}\n{% block a %}2{% endblock %}":                             "block 'a' at line 2 is already defined at line 1",
		"{% block a %}{% block a 'x' %}{% endblock %}":                                           "block 'a' at line 1 is already defined",
		"{% extends 'base' %}\n{% extends 'base' %}":                                             "multiple extends tags are forbidden at line 2",
		"{% block a %}{% extends 'base' %}{% endblock %}":                                        "cannot use extends in a block",
		"{% macro m() %}{% extends 'base' %}{% endmacro %}":                                      "cannot use extends in a macro",
		"{% if 0 %}{% extends 'base' %}{% endif %}":                                              "extends must be a top-level tag",
		"{% for i in [1] %}{% extends 'base' %}{% endfor %}":                                     "extends must be a top-level tag",
		"{% embed 'base' %}{% extends 'base' %}{% endembed %}":                                   "multiple extends tags are forbidden",
		"{% embed 'base' %}{% block b %}{% endblock %}{% block b %}{% endblock %}{% endembed %}": "block 'b'",
		// An end tag without its opening one, as Twig (the rest was dropped)
		"a\n{% endif %}b":                           `unexpected "endif" tag at line 2`,
		"a{%- endfor -%}b":                          `unexpected "endfor" tag at line 1`,
		"{% if 1 %}a{% endif %}{% else %}":          `unexpected "else" tag`,
		"{% block a %}{% endblock %}{% endblock %}": `unexpected "endblock" tag`,
		// The arguments of flush, deprecated and types, as Twig
		"{% flush 1 %}":                    "expected block end after flush",
		"{% deprecated %}":                 "",
		"{% deprecated 'x' package 'y' %}": "expected '=' after package",
		"{% deprecated 'x' since='1' %}":   `unknown "since" option of deprecated`,
		"{% deprecated 'x' 1 %}":           "expected block end after deprecated",
		"{% types 1 %}":                    "expected a variable name in types",
		"{% types {x: 1} %}":               "expected a type string in types",
		"{% types {'x': 'int'} %}":         "expected a variable name in types",
		"{% types {x: 'int' %}":            "expected '}' closing types",
		"{% types {x: 'int' y: 'int'} %}":  "expected ',' between types",
		"{% types {x: 'int'} 1 %}":         "expected block end after types",
	} {
		_, err := New().ParseTemplate(src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", src, err, want)
		}
	}

	// An embed body is a template of its own: its blocks may have the
	// names of the outer template's ones
	e := New()
	e.RegisterString("base", "[{% block a %}b{% endblock %}]")
	e.RegisterString("t", "{% extends 'base' %}{% block a %}{% embed 'base' %}{% block a %}e{% endblock %}{% endembed %}{% endblock %}")
	if got, err := e.Render("t", nil); got != "[[e]]" || err != nil {
		t.Errorf("embed: got %q, %v", got, err)
	}
}

// apply takes a filter chain with arguments, as in Twig
func TestApplyFilterChain(t *testing.T) {
	for src, want := range map[string]string{
		`{% apply upper %}ab{% endapply %}`:                              "AB",
		`{% apply lower|replace({'b': 'x'})|title %}aB cd{% endapply %}`: "Ax Cd",
		`{% apply trim('-', side='left') %}--a--{% endapply %}`:          "a--",
		`{% apply upper|escape %}{{ '<b>' }}{% endapply %}`:              "&lt;B&gt;",
		`{% apply split(',')|join('+')|upper %}a,{{ v }}{% endapply %}`:  "A+&amp;LT;I&amp;GT;",
		`{% apply spaceless|upper %}<b> x </b> <i></i>{% endapply %}`:    "&lt;B&gt; X &lt;/B&gt;&lt;I&gt;&lt;/I&gt;",
		`{% apply spaceless %}<b> {{ v }} </b> <i></i>{% endapply %}`:    "<b> &lt;i&gt; </b><i></i>",
		`{% apply json_encode %}test{% endapply %}`:                      "&quot;test&quot;",
		`{% apply json_encode|raw %}test{% endapply %}`:                  `"test"`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got, err := e.Render("t", map[string]interface{}{"v": "<i>"}); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
	for src, want := range map[string]string{
		`{% apply %}x{% endapply %}`:         "expected filter name in apply tag",
		`{% apply upper| %}x{% endapply %}`:  "expected filter name in apply tag",
		`{% apply upper x %}x{% endapply %}`: "expected block end token after apply filter",
	} {
		if err := New().RegisterString("bad", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want %q", src, err, want)
		}
	}
}

// The ~ modifier trims spaces and tabs around a tag, not newlines, as Twig
func TestLineWhitespaceTrim(t *testing.T) {
	for src, want := range map[string]string{
		"a \t {{~ 'x' ~}} \t b":                      "axb",
		"a \n {{~ 'x' ~}} \n b":                      "a \nx\n b",
		"a  {%~ if 1 ~%}  x  {%~ endif ~%}  b":       "axb",
		"<li>\n  {%~ if 1 %}x{% endif ~%}  \n</li>":  "<li>\nx\n</li>",
		"a {#~ c ~#} b":                              "ab",
		"a {{~ 'x' }} b {{ 'y' ~}} c":                "ax b yc",
		"a {{- 'x' ~}} \n b":                         "ax\n b",
		"{% verbatim ~%} {{ x }} {%~ endverbatim %}": "{{ x }}",
		"{{ 'a' ~ 'b' ~}} c":                         "abc",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// The first newline after %} or #} is removed, not after }}; {#- c -#}
// trims whitespace as the other tags do, as in Twig
func TestNewlineAfterTag(t *testing.T) {
	for src, want := range map[string]string{
		"{% if 1 %}\nx\n{% endif %}\ny":       "x\ny",
		"{% if 1 %}\n\nx{% endif %}":          "\nx",
		"{# c #}\nq":                          "q",
		"{{ 1 }}\nz":                          "1\nz",
		"{% set a = 1 %}\r\nz":                "z",
		"{% if 1 %}\r\nx\r\n{% endif %}\r\ny": "x\ny",
		// Text, verbatim and strings read \r\n and \r as \n, as Twig's lexer
		"a\rb{{ 'x\r\ny' }}{% verbatim %}\r\nv\r{% endverbatim %}": "a\nbx\ny\nv\n",
		"{{ \"p\r\nq#{1}\r\" }}{{ 'a\\rb'|length }}":               "p\nq1\n3",
		"{# c #}\rq":                    "q",
		"a {#- c -#} \n b":              "ab",
		"a {#- c #}\n b":                "a b",
		"{% if 1 ~%}  \n  x{% endif %}": "\n  x",
		"{# c ~#} \nq":                  "\nq",
		"{% verbatim ~%} \n{{ x }}{% endverbatim %}":     "\n{{ x }}",
		"{% verbatim %}\n{{ x }}\n{% endverbatim %}\ny":  "\n{{ x }}\n\ny", // Twig's lexer keeps both newlines
		"{% verbatim %}\nx\n {%- endverbatim -%}\n y":    "\nxy",
		"{% for i in [1, 2] %}\n{{ i }}\n{% endfor %}\n": "1\n2\n",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
	// Line numbers count the removed newlines
	src := "{% if 1 %}\n{#- c -#}\n\n{% if %}"
	if err := New().RegisterString("t", src); err == nil || !strings.Contains(err.Error(), "line 4") {
		t.Errorf("%q: got %v, want an error at line 4", src, err)
	}
}

// # starts a comment to the end of the line in an expression, as in Twig 3.15
func TestInlineComment(t *testing.T) {
	for src, want := range map[string]string{
		"{{ 1 # one\n + 2 }}":                                 "3",
		"{{ 1 # it's }} not the end\n }}":                     "1",
		"{% set a = [\n 1, # first\n 2 # }\n] %}{{ a|join }}": "12",
		"{% if true # yes %}\n %}y{% endif %}":                "y",
		"{{ 'a#b' ~ \"#{1}\" }}":                              "a#b1",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
	// Line numbers count the comment's newline
	if err := New().RegisterString("t", "{{ 1 # c\n + }}"); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("got %v, want an error at line 2", err)
	}
}

// source() returns a template's source as is, unescaped
func TestSourceFunction(t *testing.T) {
	e := New()
	if err := e.RegisterString("raw.twig", "<b>{{ x }}</b>"); err != nil {
		t.Fatal(err)
	}
	for src, want := range map[string]string{
		"{{ source('raw.twig') }}":                                          "<b>{{ x }}</b>",
		"{{ source('missing.twig', true) }}|":                               "|",
		"{{ source('missing.twig', ignore_missing = true) }}|":              "|",
		"{{ source(['missing.twig', 'raw.twig'])|length }}":                 "14",
		"{% autoescape false %}{{ source('raw.twig') }}{% endautoescape %}": "<b>{{ x }}</b>",
	} {
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
	if err := e.RegisterString("t", "{{ source('missing.twig') }}"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Render("t", nil); err == nil {
		t.Error("a missing template without ignore_missing renders")
	}
}

// _self is the name of the template the expression is in
func TestSelfName(t *testing.T) {
	e := New()
	for name, src := range map[string]string{
		"base.twig":  `[{{ _self }}]{% block b %}{{ _self }}{% endblock %}`,
		"child.twig": `{% extends 'base.twig' %}{% block b %}{{ _self }}|{{ parent() }}{% endblock %}`,
		"inc.twig":   `{{ _self }}`,
		"m.twig":     `{% macro f() %}{{ _self }}{% endmacro %}`,
		"t":          `{{ _self }}|{{ include('inc.twig') }}|{% import 'm.twig' as m %}{{ m.f() }}|{% macro g() %}{{ _self }}{% endmacro %}{{ _self.g() }}`,
	} {
		if err := e.RegisterString(name, src); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{
		"t":          "t|inc.twig|m.twig|t",
		"child.twig": "[base.twig]child.twig|base.twig",
	} {
		if got, err := e.Render(name, nil); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
}

// keys of a sequence, shuffle and invoke, as Twig
func TestKeysShuffleInvoke(t *testing.T) {
	for src, want := range map[string]string{
		"{{ [5, 6]|keys|join(',') }}":                       "0,1",
		"{{ [3, 1, 2]|shuffle|sort|join }}":                 "123",
		"{{ {a: 1, b: 2}|shuffle|sort|join }}":              "12",
		"{{ 'aab'|shuffle|split('')|sort|join }}":           "aab",
		"{% set f = (a, b) => a + b %}{{ f|invoke(1, 2) }}": "3",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// json_encode encodes as PHP's json_encode with its flags; % stands for
// the \u of an escape below
func TestJsonEncodePHP(t *testing.T) {
	for src, want := range map[string]string{
		`{{ {a: '<b>/é', b: [1, 2.5, true, null]}|json_encode|raw }}`:                      `{"a":"<b>\/%00e9","b":[1,2.5,true,null]}`,
		`{{ 'é😀'|json_encode|raw }}`:                                                       `"%00e9%d83d%de00"`,
		`{{ 'a/é'|json_encode(64 b-or 256)|raw }}`:                                         `"a/é"`,
		`{{ '<a & \'b\'>'|json_encode(1 b-or 2 b-or 4)|raw }}`:                             `"%003Ca %0026 %0027b%0027%003E"`,
		`{{ 'q"\\"'|json_encode(8)|raw }}`:                                                 `"q%0022\\%0022"`,
		`{{ {a: [1], b: []}|json_encode(128)|raw }}`:                                       "{\n    \"a\": [\n        1\n    ],\n    \"b\": []\n}",
		`{{ '<b>'|json_encode }}`:                                                          `&quot;&lt;b&gt;&quot;`,
		`{{ {}|json_encode|raw }}{{ {a: {}, '{}': '"{}'}|json_encode(128)|raw }}`:          "[]{\n    \"a\": [],\n    \"{}\": \"\\\"{}\"\n}",
		`{{ [1e20, 1e-5, 1e17, 1e16, 0.0001, -2e30, 2.0, {a: 1.25e-7}]|json_encode|raw }}`: `[1.0e+20,1.0e-5,1.0e+17,10000000000000000,0.0001,-2.0e+30,2,{"a":1.25e-7}]`,
	} {
		want = strings.ReplaceAll(want, "%", "\\"+"u")
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestCompareAsPHP8(t *testing.T) {
	src := `{{ 1 < 'a' }}|{{ 'b' > 'a' }}|{{ 'abc' < 'abd' }}|{{ '10' > '9' }}|{{ 'a' <=> 1 }}|` +
		`{{ null < 'a' }}|{{ null < -1 }}|{{ true > 0 }}|{{ [] == false }}|{{ [1] == true }}|{{ 'a' == true }}|{{ '0' == false }}|{{ null <=> '0' }}|{{ null <=> '-1' }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "1|1|1|1|1|1|1|1|1|1|1|1|-1|-1"
	if got, err := e.Render("t", nil); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

func TestNumericStringsAsPHP8(t *testing.T) {
	src := `{{ ' 1' == 1 }}|{{ '1 ' == 1 }}|{{ "\n2" < 3 }}|{{ '1e3' == '1000' }}|{{ ' 1' + 1 }}|` +
		`{{ '0x1A' == 26 ? 'y' : 'n' }}|{{ 'inf' == 'INF' ? 'y' : 'n' }}|{{ '1_0' == 10 ? 'y' : 'n' }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "1|1|1|1|2|n|n|n"
	if got, err := e.Render("t", nil); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

func TestSortMaxMinSplitLengthAsPHP(t *testing.T) {
	for src, want := range map[string]string{
		`{{ ['b', 10, 'a', 2]|sort|join(',') }}`:   `2,10,a,b`,
		`{{ [3, '10', 2]|sort|join(',') }}`:        `2,3,10`,
		`{{ max('a', 'b') }}{{ min('b', 'a') }}`:   `ba`,
		`{{ max({a: 3, b: 5}) }}{{ min([4, 2]) }}`: `52`,
		`{{ max(1, '2') }}{{ max(1, 2.5) }}`:       `22.5`,
		`{{ 'a,b,c,d'|split(',', -2)|join('|') }}`: `a|b`,
		`{{ 'a,b'|split(',', -5)|length }}`:        `0`,
		`{{ 'a,b'|split(',', 0)|join('|') }}`:      `a,b`,
		`{{ 123|length }}{{ 1.5|length }}`:         `33`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestSameAsArrays(t *testing.T) {
	for src, want := range map[string]string{
		`{{ [1] is same as([1]) ? 1 : 0 }}{{ [1] is same as(['1']) ? 1 : 0 }}{{ [1] is same as [1, 2] ? 1 : 0 }}`: `100`,
		`{{ {a: [1]} is same as({a: [1]}) ? 1 : 0 }}{{ {a: 1} is same as({a: 2}) ? 1 : 0 }}`:                      `10`,
		`{{ [1] is same as({a: 1}) ? 1 : 0 }}{{ 1 is same as(1.0) ? 1 : 0 }}{{ none is same as(none) ? 1 : 0 }}`:  `001`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestSameAsGoNumberKinds(t *testing.T) {
	e := New()
	src := `{{ i64 is same as(1) ? 1 : 0 }}{{ u8 is same as(1) ? 1 : 0 }}{{ f32 is same as(1.5) ? 1 : 0 }}{{ i64 is same as(1.0) ? 1 : 0 }}{{ f32 is same as('1.5') ? 1 : 0 }}`
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	got, err := e.Render("t", map[string]interface{}{"i64": int64(1), "u8": uint8(1), "f32": float32(1.5)})
	if got != "11100" || err != nil {
		t.Errorf("got %q, %v, want 11100", got, err)
	}
}

func TestFormatExponentAndUnsigned(t *testing.T) {
	for src, want := range map[string]string{
		`{{ '%e|%E|%.2e|%e'|format(1234.5, 0.00012, 1234.5, -1.5e100) }}`:                                  `1.234500e+3|1.200000E-4|1.23e+3|-1.500000e+100`,
		`[{{ '%12.2e'|format(1234.5) }}][{{ '%-12.2e'|format(1234.5) }}][{{ '%012.2e'|format(-1234.5) }}]`: `[     1.23e+3][1.23e+3     ][-00001.23e+3]`,
		`{{ "%'*12.2e"|format(1234.5) }}`:                                                                  `*****1.23e+3`,
		`{{ '%x|%X|%o|%b|%u|%d|%5x'|format(-1, 255, 8, 5, -1, -1, 255) }}`:                                 `ffffffffffffffff|FF|10|101|18446744073709551615|-1|   ff`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestRangeOfFloats(t *testing.T) {
	for src, want := range map[string]string{
		`{{ range(1, 2, 0.5)|join(',') }}`:   `1,1.5,2`,
		`{{ range(2, 1, -0.5)|join(',') }}`:  `2,1.5,1`,
		`{{ range(0, 1, 0.1)|length }}`:      `11`,
		`{{ range(0.5, 3)|join(',') }}`:      `0.5,1.5,2.5`,
		`{{ (0.5..2)|join(',') }}`:           `0.5,1.5`,
		`{{ range(1, 3)|join(',') }}`:        `1,2,3`,
		`{{ range(1, 2, '0.5')|join(',') }}`: `1,1.5,2`,
		`{{ range('1', '3')|join(',') }}`:    `1,2,3`,
		`{{ range(1, 2, 0)|join(',') }}`:     ``,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		got, err := e.Render("t", nil)
		if want == "" {
			if err == nil {
				t.Errorf("%q: got %q, want an error", src, got)
			}
			continue
		}
		if got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestUrlEncodeQueryAndReverseNumber(t *testing.T) {
	for src, want := range map[string]string{
		`{{ {a: 'x y', b: [1, 2], c: {d: true, e: false, f: none}}|url_encode|raw }}`: `a=x%20y&b%5B0%5D=1&b%5B1%5D=2&c%5Bd%5D=1&c%5Be%5D=0`,
		`{{ ['a', 'b']|url_encode|raw }}`:                                             `0=a&1=b`,
		`{{ 'a b&'|url_encode }}`:                                                     `a%20b%26`,
		`{{ 123|reverse }}`:                                                           `321`,
		`{{ 1.5|reverse }}`:                                                           `5.1`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestStriptagsAllowedAndMergeErrors(t *testing.T) {
	for src, want := range map[string]string{
		`{{ '<p>a<br>b</p><BR/><b>c</b>'|striptags('<br><b>')|raw }}`: `a<br>b<BR/><b>c</b>`,
		`{{ '<p>a</p>'|striptags|raw }}`:                              `a`,
		`{{ [1]|merge(none, [2])|join }}`:                             `error`,
		`{{ none|merge([1]) }}`:                                       `error`,
		`{{ 'x'|merge([1]) }}`:                                        `error`,
		`{{ [1]|merge('x') }}`:                                        `error`,
		`{{ {a: 1}|merge(2) }}`:                                       `error`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		got, err := e.Render("t", nil)
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// String escapes are those of Twig's lexer
func TestStringEscapes(t *testing.T) {
	for src, want := range map[string]string{
		`{{ "\x41|\x4a\x4|\xg|\101|\0|\400|\18" }}`: "A|J\x04|xg|A|\x00|\x00|\x018",
		`{{ '\n|\r|\t|\f|\v|\q|\\|\'' }}`:           "\n|\r|\t|\f|\v|q|\\|'",
	} {
		e := New()
		e.SetAutoescape(false)
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// loop.parent is the context the loop started in, as in Twig
func TestLoopParent(t *testing.T) {
	for src, want := range map[string]string{
		"{% for i in [1, 2] %}{% for j in [3] %}{{ loop.parent.loop.index }}{{ loop.parent.i }}{{ loop.index }}{% endfor %}{% endfor %}": "111221",
		"{% for i in [1] %}{{ loop.parent.x }}{{ loop.parent.i ?? 'n' }}{% endfor %}":                                                    "xn",
		"{% for i in [1] %}{{ loop.parent is defined ? 'y' : 'n' }}{% endfor %}{{ loop.index ?? 'z' }}":                                  "yz",
		"{% for i in [1] %}{% for j in [2] %}{{ loop['parent'].i }}{{ loop[\"parent\"].i }}{% endfor %}{% endfor %}":                     "11",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got, err := e.Render("t", map[string]interface{}{"x": "x"}); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestConcurrentParse(t *testing.T) {
	tpl := `{% if a %}{{ a ~ "x" }}{% endif %}{% for i in [1,2,3] %}{{ i }}{% endfor %}`
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				e := New()
				if err := e.RegisterString("t", tpl); err != nil {
					t.Error(err)
					return
				}
				got, err := e.Render("t", map[string]interface{}{"a": "q"})
				if err != nil || got != "qx123" {
					t.Errorf("got %q, %v", got, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestRandomAsTwig(t *testing.T) {
	for src, want := range map[string]string{
		`{{ random([5]) }}|{{ random('x') }}|{{ random({a: 7}) }}|{{ random('') }}|{{ random(true) }}`:                                          "5|x|7||1",
		`{{ random(0) }}|{{ random(3, 3) }}|{{ random(null, 0) }}|{{ random(-1) <= 0 }}`:                                                        "0|3|0|1",
		`{% for i in 1..50 %}{{ random(2) <= 2 and random(-2) >= -2 and random(1, 2) >= 1 and random('ab') in 'ab' ? '' : 'bad' }}{% endfor %}`: "",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%q: got %q, %v, want %q", src, got, err, want)
		}
	}
	for _, src := range []string{`{{ random([]) }}`, `{{ random(3, 2) }}`} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Render("t", nil); err == nil {
			t.Errorf("%q: want an error", src)
		}
	}
}

func TestMatchesPCRE(t *testing.T) {
	src := `{{ 'ABC' matches '#^abc$#i' }}|{{ "a\nb" matches '/^b$/m' }}|{{ "a\nb" matches '/a.b/s' }}|` +
		`{{ 'x' matches '{x}' }}|{{ 'aa' matches '{^a{2}$}' }}|{{ 'a' matches '/ai/' }}|{{ 'ab' matches '/a\\\\?b/' }}|` +
		`{{ 'a/b' matches '/a\\/b/' }}|{{ "a\nb" matches '/a.b/' }}|{{ 'aab' matches ' (a+?)U ' }}|` +
		`{{ "12\n" matches '/^\\d+$/' }}|{{ "a\n" matches '/a$/D' }}|{{ "a\n\n" matches '/a$/' }}|{{ "a$" matches '/a[$]/' }}|{{ "q\n" matches '/[^]$]$/' }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "1|1|1|1|1||1|1||1|1|||1|1"
	if got, err := e.Render("t", nil); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
	for src, msg := range map[string]string{
		`{{ 'abc' matches 'abc' }}`: "alphanumeric",
		`{{ 'x' matches '/x/x' }}`:  "unknown modifier 'x'",
		`{{ 'x' matches '/x' }}`:    "no ending delimiter '/'",
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Render("t", nil); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%q: got %v, want %q", src, err, msg)
		}
	}
}

func TestEscapeFilterAsAutoescape(t *testing.T) {
	src := `{{ x|e }}|{{ x|escape('html') }}|{{ x }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "q&quot;&#039;&lt;|q&quot;&#039;&lt;|q&quot;&#039;&lt;"
	if got, err := e.Render("t", map[string]interface{}{"x": `q"'<`}); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

func TestTitleAsPHP(t *testing.T) {
	src := `{{ "mc-donald o'neil hello123world a.b ǆemal éCOLE"|title }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "Mc-Donald O&#039;neil Hello123World A.b ǅemal École"
	if got, err := e.Render("t", nil); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// A missing item of a sequence is null, as in Twig: not an error, and not
// item 0 for a key that is not an index
func TestMissingSequenceItem(t *testing.T) {
	src := `[{{ s[5] }}{{ s[-1] }}{{ s['a'] }}{{ s['01'] }}{{ s[null] }}{{ s.5 }}]` +
		`{{ s[-1] ?? 'none' }}|{{ s[3] is defined ? 'd' : 'nd' }}|{{ s['1'] }}{{ s[1.7] }}{{ s[true] }}{{ t[9] ?? 'none' }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	ctx := map[string]interface{}{"s": []interface{}{1, 2, 3}, "t": []string{"x"}}
	want := "[]none|nd|222none"
	if got, err := e.Render("t", ctx); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// Values convert to strings as PHP: true is "1", false "", an array "Array"
func TestStringConversionAsPHP(t *testing.T) {
	src := `{{ [1, null, true, false, 1.5]|join(',') }}|{{ [1, [2, 3]]|join(',') }}|{{ 'a' ~ [1] }}|` +
		`{{ {a: 1} }}|{{ x }}|{{ true|upper }}|{{ [1, {a: 1}]|join(',', ' and ') }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "1,,1,,1.5|1,Array|aArray|Array|Array|1|1 and Array"
	if got, err := e.Render("t", map[string]interface{}{"x": []string{"a"}}); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// Arrays compare as in PHP 8; the wants are PHP's
func TestArrayCompareAsPHP(t *testing.T) {
	src := `{% for c in [[1]==[2], {a:1}=={a:2}, [1]!=[2], [3] in [[1],[2]], [2] in [[1],[2]], [1]<[2], [1,2]<[3], ` +
		`[3]>[1,2], {a:1}<{b:1}, {a:1}>{b:1}, {a:1}<={b:1}, [1]==1, [1]>5, 5<[1], [1]==['1'], {a:1,b:2}=={b:2,a:1}, ` +
		`[]==null, [0]==true, [1,2]<=>[1,3], [[1]]==[[1]], [1]>=[1]] %}{{ c ? 'T' : 'F' }}{% endfor %}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "FFTFTTFFFFFFTTTTTTTTT"
	if got, err := e.Render("t", nil); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// number_format casts its value to float, as Twig
func TestNumberFormatCast(t *testing.T) {
	src := `{{ '1,234'|number_format }}|{{ ' 12.5abc'|number_format(1) }}|{{ 'abc'|number_format }}|{{ null|number_format }}|{{ '1e3'|number_format }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "1|12.5|0|0|1,000"
	if got, err := e.Render("t", nil); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// An item whose value is null exists, so it is defined, as array_key_exists
func TestNullItemDefined(t *testing.T) {
	src := `{% set s = [null] %}{% set h = {a: null} %}` +
		`{{ s[0] is defined ? 'y' : 'n' }}{{ s[0] is not defined ? 'y' : 'n' }}{{ s[1] is defined ? 'y' : 'n' }}` +
		`{{ h['a'] is defined ? 'y' : 'n' }}{{ h['b'] is defined ? 'y' : 'n' }}{{ g[0] is defined ? 'y' : 'n' }}`
	e := New()
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	want := "ynnynn"
	if got, err := e.Render("t", nil); got != want || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

type definedUser struct {
	Name string
	P    *int
}

func (definedUser) Hi() string { return "hi" }

// An attribute is defined when the value has it, as Twig: a field (even nil),
// a method, a map key; a number or a string has no attributes
func TestMissingAttributeNotDefined(t *testing.T) {
	ctx := map[string]interface{}{
		"u": definedUser{}, "pu": &definedUser{}, "m": map[string]int{"a": 1},
		"h": map[string]interface{}{"a": 1}, "n": 3, "s": "abc",
	}
	src := `{{ u.zz is defined ? 'y':'n' }}{{ u.Name is defined ? 'y':'n' }}{{ u.P is defined ? 'y':'n' }}{{ u.hi is defined ? 'y':'n' }}` +
		`{{ pu.zz is defined ? 'y':'n' }}{{ pu.name is defined ? 'y':'n' }}{{ m.zz is defined ? 'y':'n' }}{{ m.a is defined ? 'y':'n' }}|` +
		`{{ h.a.b is defined ? 'y':'n' }}{{ n.x is defined ? 'y':'n' }}{{ s.x is defined ? 'y':'n' }}{{ s.length is defined ? 'y':'n' }}`
	if got, want := renderString(t, src, ctx), "nyyynyny|nnnn"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The wants are PHP 8's mb_strtoupper and mb_strtolower output
func TestCaseAsPHP(t *testing.T) {
	tests := []struct{ src, want string }{
		{`{{ 'straße ﬁx ŉ'|upper }}`, "STRASSE FIX ʼN"},
		{`{{ "İSTANBUL ΟΔΟΣ ΣΑΣ. ΑΣ'Α AΣ Σ 1Σ ΑΣ1"|lower|raw }}`, "i̇stanbul οδος σας. ασ'α aς σ 1σ ας1"},
		{`{{ 'ßig'|capitalize }}|{{ 'ΑΣ'|capitalize }}|{{ 'İX'|capitalize }}`, "SSig|Ασ|İx"},
		{`{{ 'ßig ǆemal ﬁne straße ΑΣ ΟΔΟΣ ΣΑΣ. İX aİ'|title }}`, "Ssig ǅemal Fine Straße Ας Οδος Σας. İx Ai̇"},
	}
	for _, tt := range tests {
		e := New()
		if err := e.RegisterString("t", tt.src); err != nil {
			t.Fatal(err)
		}
		if got, err := e.Render("t", nil); got != tt.want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", tt.src, got, err, tt.want)
		}
	}
}

// The wants are PHP 8's sprintf output
func TestFormatAsPHP(t *testing.T) {
	tests := []struct{ src, want string }{
		{`{{ '%g|%g|%g|%g|%g|%g'|format(0.00001234, 1234567.0, 1e25, 100000.0, 0.0001, -2.5e-10) }}`, "1.234e-5|1.23457e+6|1.0e+25|100000|0.0001|-2.5e-10"},
		{`{{ '%G|%.3g|%10.2g|%-10g|%010g'|format(1e6, 100000.0, 1234567.0, 1e25, -2.5e-10) }}`, "1.0E+6|1.0e+5|    1.2e+6|1.0e+25   |-002.5e-10"},
		{`{{ '%d|%d|%d|%d|%d|%d|%d|%x'|format('abc', ' 7', '12.7abc', '1e3x', '-.5e1', '1e', "\n3", '12.7abc') }}`, "0|7|12|1000|-5|1|3|c"},
		{`{{ '%.2f|%e|%g'|format('12.7abc', 'abc', '1e3x') }}`, "12.70|0.000000e+0|1000"},
	}
	for _, tt := range tests {
		e := New()
		if err := e.RegisterString("t", tt.src); err != nil {
			t.Fatal(err)
		}
		if got, err := e.Render("t", nil); got != tt.want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", tt.src, got, err, tt.want)
		}
	}
}

// A directive without a width allocates no more than one with a width
func TestFormatWithoutWidthAllocs(t *testing.T) {
	args := []interface{}{"a", "b", 3}
	plain := testing.AllocsPerRun(100, func() { phpSprintf("%s-%s: %d", args) })
	width := testing.AllocsPerRun(100, func() { phpSprintf("%3s-%3s: %3d", args) })
	if plain > width {
		t.Errorf("%%s allocates %v, %%3s %v", plain, width)
	}
}

// include, with and embed take their variables as any expression giving a
// sequence or a mapping, as Twig
func TestWithVariablesExpression(t *testing.T) {
	e := New()
	e.RegisterString("inc", `{{ x ?? '-' }}{{ y ?? '-' }}{{ z ?? '-' }}`)
	data := map[string]interface{}{"vars": map[string]interface{}{"z": 3}, "k": "x", "y": "Y"}
	for src, want := range map[string]string{
		`{% include 'inc' with vars %}`:                      "-Y3",
		`{% include 'inc' with {x: 1}|merge(vars) only %}`:   "1-3",
		`{% include 'inc' with {(k): 1} %}`:                  "1Y-",
		`{% include 'inc' ignore missing with ['a'] only %}`: "---",
		`{% with [] %}{{ y }}{% endwith %}`:                  "Y",
		`{% embed 'inc' with vars only %}{% endembed %}`:     "--3",
	} {
		e.RegisterString("t", src)
		if got, err := e.Render("t", data); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
	for _, src := range []string{
		`{% include 'inc' with 'a' %}`,
		`{% include 'inc' with nothing %}`,
		`{% with null %}{% endwith %}`,
		`{% embed 'inc' with 1 %}{% endembed %}`,
	} {
		e.RegisterString("t", src)
		if _, err := e.Render("t", data); err == nil || !strings.Contains(err.Error(), "must be a mapping") {
			t.Errorf("%s: got %v", src, err)
		}
	}
}

// A literal's name cannot be assigned, as Twig
func TestAssignLiteralName(t *testing.T) {
	for _, src := range []string{
		`{% set true = 1 %}`,
		`{% set a, FALSE = 1, 2 %}`,
		`{% set none %}x{% endset %}`,
		`{% for null in [1] %}{% endfor %}`,
		`{% for k, none in [1] %}{% endfor %}`,
		`{% import _self as true %}`,
		`{% from _self import m as null %}`,
		`{% from _self import Null %}`,
		`{% macro m(true) %}{% endmacro %}`,
		`{% macro m(...true) %}{% endmacro %}`,
		`{{ [1]|map(true => 1)|join }}`,
		`{{ [1]|map((a, none) => 1)|join }}`,
	} {
		err := New().RegisterString("t", src)
		if err == nil || !strings.Contains(err.Error(), "you cannot assign a value to") {
			t.Errorf("%s: got %v", src, err)
		}
	}
}

// from takes its template as an expression, as Twig
func TestFromExpression(t *testing.T) {
	e := New()
	e.RegisterString("mac", `{% macro m() %}M{% endmacro %}{% macro n() %}N{% endmacro %}`)
	for src, want := range map[string]string{
		`{% from tpl import m %}{{ m() }}`:                         "M",
		`{% from 'm' ~ 'ac' import m, n as k %}{{ m() }}{{ k() }}`: "MN",
	} {
		if err := e.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if got, err := e.Render("t", map[string]interface{}{"tpl": "mac"}); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
	for _, src := range []string{`{% from "mac" import %}`, `{% from "mac" m %}`, `{% from "mac" import m as %}`} {
		if err := e.RegisterString("t", src); err == nil {
			t.Errorf("%s: want a syntax error", src)
		}
	}
}

// A name after a test name, not an operator, is its second word, as Twig
func TestTwoWordTest(t *testing.T) {
	e := New()
	e.AddTest("multi word", func(v interface{}, args ...interface{}) (bool, error) {
		return v == "foo bar", nil
	})
	for src, want := range map[string]string{
		`{{ 'foo' is multi word ? 'y' : 'n' }}{{ 'foo bar' is multi word ? 'y' : 'n' }}`: "ny",
		`{{ 'foo' is not multi word ? 'y' : 'n' }}`:                                      "y",
		`{% guard test multi word %}y{% else %}n{% endguard %}`:                          "y",
		`{{ a is defined and b }}{{ 1 is odd or false }}{{ 1 is odd in [true] }}`:        "111",
		`{{ 1 is odd b-and 1 }}{{ 1 is odd not in [false] }}{{ 1 is odd is odd }}`:       "111",
		`{{ 1 is odd starts with 'a' }}{{ 1 is odd ends with 'a' }}`:                     ""} {
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got, err := e.Render("t", map[string]interface{}{"a": 1, "b": 1}); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
	// As Twig, a name that does not make a known two-word test is not taken
	if err := e.RegisterString("t", `{{ 1 is odd thing }}`); err == nil || !strings.Contains(err.Error(), "thing") {
		t.Errorf("unknown two-word test: got %v", err)
	}
}

// TestNonASCIIName checks that a name may hold bytes from 0x7f, as Twig
func TestNonASCIIName(t *testing.T) {
	e := New()
	e.AddFilter("§", func(v interface{}, args ...interface{}) (interface{}, error) {
		return "§" + v.(string) + "§", nil
	})
	for src, want := range map[string]string{
		`{% block § %}§{% endblock § %}`: "§",
		`{% import _self as macros %}{{ macros.§('foo') }}{% macro §(foo) %}§{{ foo }}§{% endmacro %}`: "§foo§",
		`{{ 'foo'|§ }}`: "§foo§",
		`{% set café = 'x' %}{{ café }}{{ résumé.ü }}`:               "xy",
		`{% for ключ, 値 in {'a': 1} %}{{ ключ }}{{ 値 }}{% endfor %}`: "a1",
	} {
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		got, err := e.Render("t", map[string]interface{}{"résumé": map[string]interface{}{"ü": "y"}})
		if got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// TestDynamicCallables checks that a * in a filter, function or test name
// matches any part of a name, which the callable gets, as Twig
func TestDynamicCallables(t *testing.T) {
	e := New()
	join := func(parts ...interface{}) string {
		s := make([]string, len(parts))
		for i, p := range parts {
			s[i] = p.(string)
		}
		return strings.Join(s, "/")
	}
	e.AddFilter("*_path", func(v interface{}, args ...interface{}) (interface{}, error) {
		return join(append(args, v)...), nil
	})
	e.AddFilter("*_foo_*_bar", func(v interface{}, args ...interface{}) (interface{}, error) {
		return join(append(args, v)...), nil
	})
	e.AddFunction("*_path", func(args ...interface{}) (interface{}, error) {
		return join(args...), nil
	})
	e.AddTest("test_*", func(v interface{}, args ...interface{}) (bool, error) {
		return args[0] == v, nil
	})
	e.AddTest("is *", func(v interface{}, args ...interface{}) (bool, error) {
		return args[0] == v, nil
	})
	for src, want := range map[string]string{
		`{{ 'bar'|foo_path }} {{ 'bar'|bar_path }} {{ 'bar'|a_foo_b_bar }}`:                                                        "foo/bar bar/bar a/b/bar",
		`{{ foo_path('bar') }} {{ a_path('b', 'c') }}`:                                                                             "foo/bar a/b/c",
		`{{ 'bar' is test_bar ? 'y' : 'n' }}{{ 'bar' is test_foo ? 'y' : 'n' }}`:                                                   "yn",
		`{{ 'x' is is x ? 'y' : 'n' }}`:                                                                                            "y",
		`{% guard filter q_path %}y{% endguard %}{% guard test test_q %}y{% endguard %}{% guard function z_path %}y{% endguard %}`: "yyy",
		`{% guard filter path %}y{% else %}n{% endguard %}`:                                                                        "n",
	} {
		if err := e.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got, err := e.Render("t", nil); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}

	// An extension adds its names in sorted order: *_path before a_*, on
	// every run
	for i := 0; i < 20; i++ {
		e := New()
		e.AddExtension(&CustomExtension{Name: "dyn", Filters: map[string]FilterFunc{
			"a_*":    func(v interface{}, args ...interface{}) (interface{}, error) { return "a_*", nil },
			"*_path": func(v interface{}, args ...interface{}) (interface{}, error) { return "*_path", nil },
		}})
		if err := e.RegisterString("t", `{{ 1|a_path }}`); err != nil {
			t.Fatal(err)
		}
		if got, err := e.Render("t", nil); got != "*_path" || err != nil {
			t.Fatalf("got %q, %v, want *_path", got, err)
		}
	}
}
