package twig

import (
	"strings"
	"testing"
)

type strictTestUser struct{ Name string }

// SetStrictVars(true) is Twig's strict_variables: reading what does not
// exist is an error, except for is defined, ?? and default
func TestStrictVariables(t *testing.T) {
	var nilUser *strictTestUser
	data := map[string]interface{}{
		"u":    nil,
		"v":    map[string]interface{}{"a": 1},
		"e":    map[string]interface{}{},
		"seq":  []int{1, 2},
		"n":    5,
		"s":    "str",
		"user": &strictTestUser{"al"},
		"nil":  nilUser,
	}
	errs := map[string]string{
		`{{ nope }}`:                    `variable "nope" does not exist at line 1`,
		`{% if nope %}{% endif %}`:      `variable "nope" does not exist`,
		`{{ u.a }}`:                     `impossible to access an attribute ("a") on a null variable`,
		`{{ nil.Name }}`:                `impossible to access an attribute ("Name") on a null variable`,
		`{{ u[0] }}`:                    `impossible to access a key ("0") on a null variable`,
		`{{ v.missing }}`:               `key "missing" for sequence/mapping with keys "a" does not exist`,
		`{{ e.x }}`:                     `key "x" does not exist as the sequence/mapping is empty`,
		`{{ seq[5] }}`:                  `key "5" for sequence/mapping with keys "0, 1" does not exist`,
		`{{ n.x }}`:                     `impossible to access an attribute ("x") on a int variable ("5")`,
		`{{ s.x }}`:                     `impossible to access an attribute ("x") on a string variable ("str")`,
		`{{ user.Missing }}`:            `an attribute "Missing" does not exist on *twig.strictTestUser`,
		`{{ u.m() }}`:                   `impossible to invoke a method ("m") on a null variable`,
		`{{ v.m() }}`:                   `impossible to invoke a method ("m") on a sequence/mapping`,
		`{{ n.m(1) }}`:                  `impossible to invoke a method ("m") on a int variable ("5")`,
		`{{ user.Nope() }}`:             `a method "Nope" does not exist on *twig.strictTestUser`,
		`{{ (nope ~ 'x') ?? 'd' }}`:     `variable "nope" does not exist`,
		`{{ nope|upper|default('d') }}`: `variable "nope" does not exist`,
		`{{ attribute(v, 'missing') }}`: `key "missing" for sequence/mapping with keys "a" does not exist`,
		`{{ attribute(u, 'a') }}`:       `impossible to access an attribute ("a") on a null variable`,
		`{{ v[nope] ?? 'd' }}`:          `variable "nope" does not exist`,
		`{{ v.(nope)|default('d') }}`:   `variable "nope" does not exist`,
		`{{ v[nope].a is defined }}`:    `variable "nope" does not exist`,
		`{{ v[seq[9]] is defined }}`:    `key "9" for sequence/mapping`,
	}
	ok := map[string]string{
		`{{ nope ?? 'd' }}|{{ v.x.y ?? 'd' }}|{{ u.a ?? 'd' }}|{{ seq[5] ?? 'd' }}`:                            "d|d|d|d",
		`{{ nope|default('d') }}|{{ v.x.y|default('d') }}|{{ u.a|default('d') }}`:                              "d|d|d",
		`{{ nope is defined ? 1 : 0 }}{{ v.x.y is defined ? 1 : 0 }}{{ v.a is defined ? 1 : 0 }}`:              "001",
		`{% if nope is not defined %}n{% endif %}{{ u?.a.b }}{{ user.Name }}{{ v.a }}{{ seq[1] }}`:             "nal12",
		`{{ attribute(nope, 'a') ?? 'd' }}|{{ attribute(v, 'x') is defined ? 1 : 0 }}|{{ attribute(v, 'a') }}`: "d|0|1",
		`{% set x = 1 %}{{ x }}{% for i in seq %}{{ loop.index }}{% endfor %}{{ _self }}`:                      "112t",
	}
	e := New()
	e.SetStrictVars(true)
	for src, want := range errs {
		e.RegisterString("t", src)
		if got, err := e.Render("t", data); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %q, %v, want the error %q", src, got, err, want)
		}
	}
	for src, want := range ok {
		e.RegisterString("t", src)
		if got, err := e.Render("t", data); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}

	// Without strict variables, what does not exist is null
	e.SetStrictVars(false)
	for src := range errs {
		e.RegisterString("t", src)
		if _, err := e.Render("t", data); err != nil {
			t.Errorf("not strict, %s: %v", src, err)
		}
	}
}
