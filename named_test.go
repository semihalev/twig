package twig

import (
	"strings"
	"testing"
)

// Named arguments of filters, functions and macros, as in Twig
func TestNamedArguments(t *testing.T) {
	templates := map[string]string{
		"macros": `{% macro m(a, b='B') %}{{ a }}{{ b }}{% endmacro %}`,
		"inc":    `{{ x ?? 'none' }}`,
	}
	cases := []struct{ src, want string }{
		{`{{ [1,2,3]|join(and=' and ') }}`, "12 and 3"},
		{`{{ [1,2,3]|join(', ', and=' and ') }}`, "1, 2 and 3"},
		{`{{ [1,2,3]|join(glue: '-') }}`, "1-2-3"},
		{`{{ missing|default(default='z') }}`, "z"},
		{`{{ range(low=1, high=3)|join }}`, "123"},
		{`{{ range(1, high=7, step=3)|join }}`, "147"},
		{`{{ 3.14159|round(method='floor', precision=2) }}`, "3.14"},
		{`{{ 2.5|round(method='floor') }}`, "2"},
		{`{{ 1234.6|number_format(thousand_sep=' ') }}`, "1 235"},
		{`{{ 'abcdef'|slice(start=1, length=2) }}`, "bc"},
		{`{{ ' x '|trim(side='left') }}`, "x "},
		{`{{ '<b>'|escape(strategy='url') }}`, "%3Cb%3E"},
		// Names as Twig normalises them: case and underscores do not count
		{`{{ [1, 2]|reverse(preserveKeys=true)|json_encode|raw }}`, `{"1":2,"0":1}`},
		{`{{ 1234.6|number_format(thousandSep=' ') }}`, "1 235"},
		{`{{ [1,2]|map(arrow=v => v * 2)|join }}`, "24"},
		{`{{ include('inc', variables={x: 'y'}, with_context=false) }}`, "y"},
		{`{% macro m(a, b='B') %}{{ a }}{{ b }}{% endmacro %}{{ _self.m(b='x', a='y') }}`, "yx"},
		{`{% macro m(a, b='B') %}{{ a }}{{ b }}{% endmacro %}{{ _self.m(a: 'y') }}`, "yB"},
		{`{% macro m(a, b='B') %}{{ a }}{{ b }}{% endmacro %}{{ _self.m('p', b='q') }}`, "pq"},
		{`{% import 'macros' as f %}{{ f.m(b=2, a=1) }}`, "12"},
		{`{% from 'macros' import m %}{{ m(b=2) }}`, "2"},
		{`{% macro m(a) %}{{ a }}:{{ varargs|join(',') }}{% endmacro %}{{ _self.m(1, 2, 3) }}|{{ _self.m(1) }}|{{ _self.m() }}`, "1:2,3|1:|:"},
		{`{% macro m(a) %}{{ varargs|length }}{% endmacro %}{{ _self.m(1, 2, 3) }}{{ _self.m(a=1) }}`, "20"},
		// An unknown named argument goes into varargs under its name, as Twig
		{`{% macro m(a) %}{{ a ?? 'u' }}{{ varargs|json_encode|raw }}{% endmacro %}{{ _self.m(b=1) }}|{{ _self.m(1, 2, b=3) }}|{{ _self.m(c=2, b=3) }}`, `u{"b":1}|1{"0":2,"b":3}|u{"c":2,"b":3}`},
		{`{% set a = 1 %}{{ a == 1 ? 'y' : 'n' }}{{ [a]|join(a ? ',' : '') }}`, "y1"},
		{`{{ max(...[1, 5], 3) }}|{{ max(0, ...[4]) }}`, "5|4"},
		{`{% macro m(a, b) %}{{ a }}{{ b }}{% endmacro %}{{ _self.m(...[1, 2]) }}`, "12"},
		{`{% macro m(a, b) %}{{ a }}{{ b }}{% endmacro %}{{ _self.m(...{b: 2, a: 1}) }}`, "12"},
		{`{% macro m(a, b) %}{{ a }}{{ b }}{% endmacro %}{{ _self.m(1, ...{b: 2}) }}{{ _self.m(...[1], b=3) }}`, "1213"},
		{`{% macro m(a) %}{{ a }}{{ varargs|join }}{% endmacro %}{% macro w() %}{{ _self.m(...varargs) }}{% endmacro %}{{ _self.w(1, 2, 3) }}`, "123"},
		{`{% import 'macros' as f %}{{ f.m(...['x', 'y']) }}`, "xy"},
		{`{{ [1,2,3]|join(...[',']) }}|{{ 6 is divisible by(...[3]) ? 'y' : 'n' }}`, "1,2,3|y"},
		{`{{ range(...[1, 3])|join }}`, "123"},
		// ...name takes the extra arguments instead of varargs; a trailing comma
		{`{% macro m(a, ...r,) %}{{ a }}:{{ r|join(',') }}{{ varargs is defined ? 'V' }}{% endmacro %}{{ _self.m(1, 2, 3,) }}|{{ _self.m() }}`, "1:2,3|:"},
		{`{% macro m(a, ...r) %}{% for k, v in r %}{{ k }}={{ v }} {% endfor %}{% endmacro %}{{ _self.m(1, 2, varargs: 3) }}`, "0=2 varargs=3 "},
	}
	for _, c := range cases {
		engine := New()
		templates["t"] = c.src
		engine.RegisterLoader(NewArrayLoader(templates))
		got, err := engine.Render("t", nil)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}

	errs := []struct{ src, want string }{
		{`{{ [1]|join(nope=1) }}`, `unknown argument "nope"`},
		{`{{ [1]|join(glue='a', ',') }}`, "a positional argument follows a named one"},
		{`{{ [1]|join(',', glue='a') }}`, "given twice"},
		{`{{ [1]|reverse(preserveKeys=true, preserve_keys=false) }}`, "given twice"},
		{`{{ range(high=3) }}`, `missing argument "low"`},
		{`{{ 'a'|upper(x=1) }}`, "does not take named arguments"},
		{`{{ 6 is divisible by(num=3) }}`, "does not take named arguments"},
		{`{% macro m(a) %}{% endmacro %}{{ _self.m(1, a=2) }}`, "given twice"},
		{`{% macro m(a, ...r) %}{% endmacro %}{{ _self.m(1, a=2) }}`, "given twice"},
		{`{% macro m(a, b, a) %}{% endmacro %}`, `argument "a" is defined twice`},
		{`{% macro m(varargs) %}{% endmacro %}`, `"varargs" is reserved`},
		{`{% macro m(...r = []) %}{% endmacro %}`, "cannot have a default value"},
		{`{% macro m(a, ...r, b) %}{% endmacro %}`, "must be the last one"},
		{`{% macro m(a, ...a) %}{% endmacro %}`, "the same name as another argument"},
		{`{{ max(a=1) }}`, "does not take named arguments"},
		{`{{ max(...1) }}`, "only a sequence or a hash can be spread"},
		{`{{ max(...'ab') }}`, "only a sequence or a hash can be spread"},
		{`{{ [1]|join(...{glue: ','}) }}`, "a hash spreads named arguments"},
		{`{{ max(...{a: 1}) }}`, "does not take named arguments"},
		{`{{ [1]|join(...[','], and='a') }}`, "a named argument follows a spread one"},
		{`{% macro m(a, b) %}{% endmacro %}{{ _self.m(...{a: 1}, 2) }}`, "a positional argument follows a named one"},
	}
	for _, c := range errs {
		engine := New()
		templates["t"] = c.src
		engine.RegisterLoader(NewArrayLoader(templates))
		_, err := engine.Render("t", nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got error %v, want %q", c.src, err, c.want)
		}
	}
}
