package twig

import (
	"strings"
	"testing"
)

// Arithmetic takes its operands as PHP 8: a string that starts with a number
// is that number, any other string is an error, and + of arrays is a union
func TestArithmeticOperands(t *testing.T) {
	for src, want := range map[string]string{
		`{{ '5a' + 2 }}|{{ '5a' - 1 }}|{{ '5a' * 2 }}|{{ ' 5' + 1 }}|{{ -'5a' }}|{{ '1.5x' * 2 }}|{{ '-3abc' + 1 }}`:   "7|4|10|6|-5|3|-2",
		`{{ ([1] + [2, 3])|join }}|{{ ({a: 1} + {a: 2, b: 3})|json_encode|raw }}|{{ ({b: 1} + [5])|json_encode|raw }}`: `13|{"a":1,"b":3}|{"b":1,"0":5}`,
		`{{ ('5'|raw) * 2 }}|{{ ('5'|raw) + 2 }}|{% set x = '5'|raw %}{{ x - 1 }}|{{ -('5a'|raw) }}`:                   "10|7|4|-5",
	} {
		engine := New()
		if err := engine.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if got, err := engine.Render("t", nil); got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
	for _, src := range []string{`{{ 'ab1' + 2 }}`, `{{ 2 + 'a' }}`, `{{ '' + 1 }}`, `{{ 'abc' - 1 }}`, `{{ -'abc' }}`, `{{ 'abc' b-and 1 }}`, `{{ [1] + 1 }}`} {
		engine := New()
		if err := engine.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if got, err := engine.Render("t", nil); err == nil {
			t.Errorf("%s: got %q, want an error", src, got)
		}
	}
}

func TestBasicOperators(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		context  map[string]interface{}
		expected string
	}{
		{
			name:     "Simple addition",
			source:   "{{ 1 + 2 }}",
			expected: "3",
		},
		{
			name:     "Simple subtraction",
			source:   "{{ 5 - 2 }}",
			expected: "3",
		},
		{
			name:     "Simple multiplication",
			source:   "{{ 2 * 3 }}",
			expected: "6",
		},
		{
			name:     "Simple division",
			source:   "{{ 6 / 2 }}",
			expected: "3",
		},
		{
			name:     "Simple modulo",
			source:   "{{ 7 % 3 }}",
			expected: "1",
		},
		{
			name:     "String concatenation",
			source:   "{{ 'hello' ~ ' ' ~ 'world' }}",
			expected: "hello world",
		},
		{
			name:     "Complex expression",
			source:   "{{ 1 + 2 * 3 }}",
			expected: "7",
		},
		{
			name:     "Parenthesized expression",
			source:   "{{ (1 + 2) * 3 }}",
			expected: "9",
		},
		{
			name:     "Variable addition",
			source:   "{{ a + b }}",
			context:  map[string]interface{}{"a": 5, "b": 3},
			expected: "8",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine := New()
			template, err := engine.ParseTemplate(test.source)
			if err != nil {
				t.Fatalf("Error parsing template: %s", err)
			}

			output, err := template.Render(test.context)
			if err != nil {
				t.Fatalf("Error rendering template: %s", err)
			}

			if strings.TrimSpace(output) != test.expected {
				t.Errorf("Expected '%s', got '%s'", test.expected, strings.TrimSpace(output))
			}
		})
	}
}

func TestComparisonOperators(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		context  map[string]interface{}
		expected string
	}{
		{
			name:     "Equal",
			source:   "{% if 1 == 1 %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Not equal",
			source:   "{% if 1 != 2 %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Less than",
			source:   "{% if 1 < 2 %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Greater than",
			source:   "{% if 2 > 1 %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Less than or equal",
			source:   "{% if 1 <= 1 %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Greater than or equal",
			source:   "{% if 1 >= 1 %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Contains",
			source:   "{% if 'hello' in 'hello world' %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Not contains",
			source:   "{% if 'xyz' not in 'hello world' %}true{% else %}false{% endif %}",
			expected: "true",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine := New()
			template, err := engine.ParseTemplate(test.source)
			if err != nil {
				t.Fatalf("Error parsing template: %s", err)
			}

			output, err := template.Render(test.context)
			if err != nil {
				t.Fatalf("Error rendering template: %s", err)
			}

			if strings.TrimSpace(output) != test.expected {
				t.Errorf("Expected '%s', got '%s'", test.expected, strings.TrimSpace(output))
			}
		})
	}
}

func TestLogicalOperators(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		context  map[string]interface{}
		expected string
	}{
		{
			name:     "Simple AND",
			source:   "{% if true and true %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Simple OR",
			source:   "{% if true or false %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "Simple NOT",
			source:   "{% if not false %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "AND with first operand false (short-circuit)",
			source:   "{% if false and nonexistentvar %}true{% else %}false{% endif %}",
			expected: "false",
		},
		{
			name:     "OR with first operand true (short-circuit)",
			source:   "{% if true or nonexistentvar %}true{% else %}false{% endif %}",
			expected: "true",
		},
		{
			name:     "AND with variable existence check (short-circuit)",
			source:   "{% if foo is defined and foo > 5 %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{},
			expected: "false",
		},
		{
			name:     "AND with variable existence check (positive case)",
			source:   "{% if foo is defined and foo > 5 %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{"foo": 10},
			expected: "true",
		},
		{
			name:     "AND with variable existence check (negative case)",
			source:   "{% if foo is defined and foo > 5 %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{"foo": 3},
			expected: "false",
		},
		{
			name:     "OR with variable existence check",
			source:   "{% if foo is not defined or foo > 5 %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{},
			expected: "true",
		},
		{
			name:     "Multiple conditions with AND",
			source:   "{% if foo is defined and bar is defined and foo > 5 and bar < 10 %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{"foo": 7, "bar": 3},
			expected: "true",
		},
		{
			name:     "Multiple conditions with AND (short-circuit)",
			source:   "{% if foo is defined and bar is defined and foo > 5 and bar < 10 %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{},
			expected: "false",
		},
		{
			name:     "Complex mixed conditions",
			source:   "{% if (foo is defined and foo > 5) or (bar is defined and bar < 10) %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{"bar": 5},
			expected: "true",
		},
		{
			name:     "Nested conditions with undefined variables",
			source:   "{% if foo is defined and (bar is defined and bar > foo) %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{"foo": 3},
			expected: "false",
		},
		{
			name:     "Nested conditions with all variables",
			source:   "{% if foo is defined and (bar is defined and bar > foo) %}true{% else %}false{% endif %}",
			context:  map[string]interface{}{"foo": 3, "bar": 5},
			expected: "true",
		},
		{
			name:     "Multiple operations with precedence",
			source:   "{% if 1 < 2 and 3 > 2 or 5 < 4 %}true{% else %}false{% endif %}",
			expected: "true",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine := New()
			template, err := engine.ParseTemplate(test.source)
			if err != nil {
				t.Fatalf("Error parsing template: %s", err)
			}

			output, err := template.Render(test.context)
			if err != nil {
				t.Fatalf("Error rendering template: %s", err)
			}

			if strings.TrimSpace(output) != test.expected {
				t.Errorf("Expected '%s', got '%s'", test.expected, strings.TrimSpace(output))
			}
		})
	}
}
