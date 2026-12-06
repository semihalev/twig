package twig

import "testing"

type nullSafeTestObject struct{ Name string }

func (o *nullSafeTestObject) Greet() string { return "hi " + o.Name }

// a?.b is null when a is null, and so is the rest of its attribute chain,
// as Twig's null-safe operator; a filter after the chain gets the null
func TestNullSafeOperator(t *testing.T) {
	data := map[string]interface{}{
		"u": nil,
		"v": map[string]interface{}{"name": "V", "list": []int{7}, "w": nil},
		"o": &nullSafeTestObject{"o"},
	}
	for _, strict := range []bool{false, true} {
		for src, want := range map[string]string{
			`{{ u?.name ?? 'n' }}|{{ v?.name }}`:                                   "n|V",
			`{{ u?.a.b }}|{{ u?.a[0] }}|{{ u?.m() }}|{{ u?.a.m(1) }}|{{ u?.(k) }}`: "||||",
			`{{ v?.list[0] }}|{{ v.w?.x.y }}|{{ v?.w?.x }}|{{ v?.('name') }}`:      "7|||V",
			`{{ u?.a|default('d') }}|{{ u?.a is null ? 'y' : 'n' }}`:               "d|y",
			`{{ o?.Greet() }}|{{ o?.Name|upper }}|{{ (u?.a ?? 'z') ~ '!' }}`:       "hi o|O|z!",
			`{{ u?.a.b ? 1 : 2 }}|{{ u ?: 'e' }}|{{ v ? 'T' : 'F' }}`:              "2|e|T",
		} {
			e := New()
			e.SetStrictVars(strict)
			if err := e.RegisterString("t", src); err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			if got, err := e.Render("t", data); err != nil || got != want {
				t.Errorf("strict %v, %s: got %q, %v, want %q", strict, src, got, err, want)
			}
		}
	}
}
