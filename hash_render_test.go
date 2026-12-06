package twig

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

type hashArgObject struct{}

func (hashArgObject) Count(m map[string]interface{}) int { return len(m) }

// A hash literal keeps its written order, as in Twig; the core filters and
// tests read it, and Go code gets it as a map
func TestOrderedHash(t *testing.T) {
	describe := func(v interface{}) string {
		m, ok := v.(map[string]interface{})
		if !ok {
			return fmt.Sprintf("%T", v)
		}
		keys := make([]string, 0, len(m))
		for k, item := range m {
			keys = append(keys, fmt.Sprintf("%s:%T", k, item))
		}
		sort.Strings(keys)
		return strings.Join(keys, ",")
	}

	engine := New()
	engine.AddFilter("go", func(v interface{}, args ...interface{}) (interface{}, error) {
		return describe(v) + "|" + describe(args[0]), nil
	})
	engine.AddFunction("gofn", func(args ...interface{}) (interface{}, error) {
		return describe(args[0]), nil
	})
	engine.AddTest("gomap", func(v interface{}, args ...interface{}) (bool, error) {
		_, ok := v.(map[string]interface{})
		return ok, nil
	})
	engine.RegisterString("inc", `{{ v }}{{ w }}`)

	cases := map[string]string{
		// order
		`{% for k, v in {b: 2, a: 1} %}{{ k }}{% endfor %}`:                           "ba",
		`{{ {b: 2, a: 1}|keys|join }}`:                                                "ba",
		`{{ {b: 2, a: 1}|json_encode|raw }}`:                                          `{"b":2,"a":1}`,
		`{{ {a: '<b>'}|json_encode|raw }}`:                                            `{"a":"<b>"}`,
		`{{ {a: 1, ...{a: 2}}.a }}{{ {...{a: 2}, a: 1}.a }}`:                          "21",
		`{{ {b: 2, a: 1}|url_encode|raw }}`:                                           "b=2&a=1",
		`{{ {b: 2, a: 1}|first }}{{ {b: 2, a: 1}|last }}`:                             "21",
		`{% macro m(...r) %}{{ r|keys|join }}{% endmacro %}{{ _self.m(c: 3, b: 2) }}`: "cb",
		// readers
		`{% set h = {b: 2, a: 1} %}{{ h|length }}{{ h.a }}{{ h['b'] }}{{ h.z is defined ? 'y' : 'n' }}{{ h.a is defined ? 'y' : 'n' }}`:                                                      "212ny",
		`{% set h = {b: 2} %}{{ h is empty ? 'y' : 'n' }}{{ {} is empty ? 'y' : 'n' }}{{ h is iterable ? 'y' : 'n' }}{{ h is mapping ? 'y' : 'n' }}{{ h ? 'y' : 'n' }}{{ {}|default('d') }}`: "nyyyyd",
		`{{ 2 in {b: 2} ? 'y' : 'n' }}{{ 'b' in {b: 2} ? 'y' : 'n' }}`:                                                                                                                       "yn",
		`{{ {b: 2, a: 1} == {a: 1, b: 2} ? 'y' : 'n' }}{{ {b: 2, a: 1} is same as({a: 1, b: 2}) ? 'y' : 'n' }}`:                                                                              "yn",
		`{{ {a: 1} }}|{{ {}|json_encode|raw }}|{{ max({a: 3, b: 5}) }}`:                                                                                                                      "Array|[]|5",
		`{% include 'inc' with {v: 1, w: 2} %}{% with {w: 3} %}{{ w }}{% endwith %}`:                                                                                                         "123",
		// Go code gets a map
		`{{ {a: {b: 1}}|go({c: [{d: 1}]}) }}`:                 "a:map[string]interface {}|c:[]interface {}",
		`{{ gofn({a: 1}) }}{{ {a: 1} is gomap ? 'y' : 'n' }}`: "a:inty",
		`{{ obj.count({a: 1, b: 2}) }}`:                       "2",
		`{{ [{a: 1}]|go({}) }}`:                               "[]interface {}|",
		// dump prints a hash in its order
		`{{ dump({b: 2, a: {c: 'x'}}) }}|{{ dump([{}]) }}`: `twig.Hash{"b":2, "a":twig.Hash{"c":"x"}}|[]interface {}{twig.Hash{}}`,
	}
	for src, want := range cases {
		if err := engine.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		got, err := engine.Render("t", map[string]interface{}{"obj": hashArgObject{}})
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}
