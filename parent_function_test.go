package twig

import (
	"testing"
)

func TestParentFunction(t *testing.T) {
	engine := New()

	// Create a simple parent-child template relationship
	baseTemplate := `
<!-- BASE TEMPLATE -->
<div class="base">
    {% block test %}
    <p>This is the parent content</p>
    {% endblock %}
</div>
`

	childTemplate := `
{# CHILD TEMPLATE: as in Twig, nothing but blocks is output #}
{% extends "base.twig" %}

{% block test %}
    <h2>Child heading</h2>
    {{ parent() }}
    <p>Child footer</p>
{% endblock %}
`

	// Register the templates
	engine.RegisterString("base.twig", baseTemplate)
	engine.RegisterString("child.twig", childTemplate)

	// Render the child template
	output, err := engine.Render("child.twig", nil)
	if err != nil {
		t.Fatalf("Failed to render template: %v", err)
	}

	// Print the output for debugging
	t.Logf("Rendered output:\n%s", output)

	// Check for expected content
	mustContain(t, output, "BASE TEMPLATE")
	mustContain(t, output, "Child heading")
	mustContain(t, output, "This is the parent content")
	mustContain(t, output, "Child footer")

	// Verify ordering
	inOrderCheck(t, output, "Child heading", "This is the parent content")
	inOrderCheck(t, output, "This is the parent content", "Child footer")
}

func TestNestedParentFunction(t *testing.T) {
	// Test multi-level inheritance with parent() functionality
	engine := New()

	// Create a simple parent-child relationship
	baseTemplate := `<!-- BASE TEMPLATE -->
{% block content %}
<p>Base content</p>
{% endblock %}
`

	// Skip the middle template and test direct parent-child
	childTemplate := `{# CHILD TEMPLATE #}
{% extends "base.twig" %}
{% block content %}
<h1>Child content</h1>
{{ parent() }}
<p>More child content</p>
{% endblock %}
`

	engine.RegisterString("base.twig", baseTemplate)
	engine.RegisterString("child.twig", childTemplate)

	// Render the child template
	output, err := engine.Render("child.twig", nil)
	if err != nil {
		t.Fatalf("Failed to render template: %v", err)
	}

	// Print the output for debugging
	t.Logf("Rendered output:\n%s", output)

	// Check that content from parent and child is properly included
	mustContain(t, output, "BASE TEMPLATE")
	mustContain(t, output, "Base content")
	mustContain(t, output, "Child content")
	mustContain(t, output, "More child content")

	// Verify ordering
	inOrderCheck(t, output, "Child content", "Base content")
	inOrderCheck(t, output, "Base content", "More child content")
}

func TestSimpleMultiLevelParentFunction(t *testing.T) {
	// A simpler test with just two levels to isolate the issue
	engine := New()

	// Enable debug mode
	SetDebugLevel(DebugInfo)
	engine.SetDebug(true)

	// Create a simpler template hierarchy with just parent and child
	baseTemplate := `<!-- BASE TEMPLATE -->
{% block content %}
<div>Base content</div>
{% endblock %}
`

	// Middle template with parent() call
	middleTemplate := `{# MIDDLE TEMPLATE #}
{% extends "base.twig" %}
{% block content %}
<div class="middle">
    {{ parent() }}
    <p>Middle content</p>
</div>
{% endblock %}
`

	// Register the templates
	engine.RegisterString("base.twig", baseTemplate)
	engine.RegisterString("middle.twig", middleTemplate)

	// Render the middle template
	output, err := engine.Render("middle.twig", nil)
	if err != nil {
		t.Fatalf("Failed to render template: %v", err)
	}

	// Print the output for debugging
	t.Logf("Rendered output:\n%s", output)

	// Test the output
	mustContain(t, output, "BASE TEMPLATE")
	mustContain(t, output, "Base content")
	mustContain(t, output, "Middle content")
	inOrderCheck(t, output, "Base content", "Middle content")
}

// parent() renders the next definition up the chain, at any depth
func TestThreeLevelParentFunction(t *testing.T) {
	templates := map[string]string{
		"base":   `[{% block t %}base{% endblock %}]`,
		"middle": `{% extends "base" %}{% block t %}mid {{ parent() }}{% endblock %}`,
		"plain":  `{% extends "base" %}{% block t %}plain{% endblock %}`,
		"empty":  `{% extends "base" %}{% block t %}{% endblock %}`,
		"show":   `[{% block t %}{{ v }}{% endblock %}]`,
		"again":  `[{% block t %}b{% endblock %}]{{ block('t') }}`,
		"nested": `[{% block t %}base{% block inner %}I{% endblock %}{% endblock %}]`,
		"outer":  `{% extends "nested" %}{% block t %}o{{ parent() }}{% endblock %}`,
		"spl":    `{% spaceless %}[{% block t %}base{% endblock %}]{% endspaceless %}`,
	}
	cases := []struct{ name, tpl, want string }{
		{"middle uses parent", `{% extends "middle" %}`, "[mid base]"},
		{"both use parent", `{% extends "middle" %}{% block t %}p {{ parent() }}{% endblock %}`, "[p mid base]"},
		{"parent twice", `{% extends "middle" %}{% block t %}{{ parent() }}|{{ parent() }}{% endblock %}`, "[mid base|mid base]"},
		{"middle without parent", `{% extends "plain" %}{% block t %}p {{ parent() }}{% endblock %}`, "[p plain]"},
		{"filtered", `{% extends "middle" %}{% block t %}{{ parent()|upper }}{% endblock %}`, "[MID BASE]"},
		{"in a loop", `{% extends "middle" %}{% block t %}{% for i in [1, 2] %}{{ i }}{{ parent() }}{% endfor %}{% endblock %}`, "[1mid base2mid base]"},
		{"sees variables", `{% extends "show" %}{% block t %}{% set v = 'x' %}{{ parent() }}{% endblock %}`, "[x]"},
		{"empty override", `{% extends "empty" %}`, "[]"},
		{"empty override, parent", `{% extends "empty" %}{% block t %}p{{ parent() }}{% endblock %}`, "[p]"},
		{"block() function", `{% extends "again" %}{% block t %}p{{ parent() }}{% endblock %}`, "[pb]pb"},
		{"nested block", `{% extends "nested" %}{% block inner %}n{{ parent() }}{% endblock %}`, "[basenI]"},
		{"nested block, two levels", `{% extends "outer" %}{% block inner %}2{{ parent() }}{% endblock %}`, "[obase2I]"},
		{"in spaceless", `{% extends "spl" %}{% block t %}s{{ parent() }}{% endblock %}`, "[sbase]"},
		{"escaped once", `{% extends "base" %}{% block t %}<{{ parent() }}>{% endblock %}`, "[<base>]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := New()
			for name, src := range templates {
				if err := e.RegisterString(name, src); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.RegisterString("page", c.tpl); err != nil {
				t.Fatal(err)
			}
			got, err := e.Render("page", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestParentFunctionErrors(t *testing.T) {
	engine := New()

	// Test parent() outside of a block
	template := `{{ parent() }}`
	engine.RegisterString("bad.twig", template)

	_, err := engine.Render("bad.twig", nil)
	if err == nil {
		t.Errorf("Expected an error when calling parent() outside of a block")
	}

	// Test parent() in a template without inheritance
	template2 := `{% block test %}{{ parent() }}{% endblock %}`
	engine.RegisterString("no_parent.twig", template2)

	_, err = engine.Render("no_parent.twig", nil)
	if err == nil {
		t.Errorf("Expected an error when calling parent() in a template without inheritance")
	}
}

// Twig's recursive_block_with_inheritance fixture: block() and parent()
// over a nested list; a string item is not iterable, so it ends
func TestRecursiveBlockWithInheritance(t *testing.T) {
	engine := New()
	engine.RegisterString("index.twig", `{% extends "ordered_menu.twig" %}
{% block label %}"{{ parent() }}"{% endblock %}
{% block list %}{% set class = 'b' %}{{ parent() }}{% endblock %}`)
	engine.RegisterString("ordered_menu.twig", `{% extends "menu.twig" %}
{% block list %}{% set class = class|default('a') %}<ol class="{{ class }}">{{ block('children') }}</ol>{% endblock %}`)
	engine.RegisterString("menu.twig", `{% extends "base.twig" %}
{% block list %}<ul>{{ block('children') }}</ul>{% endblock %}
{% block children %}{% set currentItem = item %}{% for item in currentItem %}{{ block('item') }}{% endfor %}{% set item = currentItem %}{% endblock %}
{% block item %}<li>{% if item is not iterable %}{{ block('label') }}{% else %}{{ block('list') }}{% endif %}</li>{% endblock %}
{% block label %}{{ item }}{% endblock %}`)
	engine.RegisterString("base.twig", `{{ block('list') }}`)

	got, err := engine.Render("index.twig", map[string]interface{}{
		"item": []interface{}{"1", "2", []interface{}{"3.1", []interface{}{"3.2.1", "3.2.2"}, "3.4"}},
	})
	want := `<ol class="b"><li>"1"</li><li>"2"</li><li><ol class="b"><li>"3.1"</li><li><ol class="b"><li>"3.2.1"</li><li>"3.2.2"</li></ol></li><li>"3.4"</li></ol></li></ol>`
	if err != nil || got != want {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// Helper functions for tests
func stringContains(haystack, needle string) bool {
	return stringIndexOf(haystack, needle) >= 0
}

func stringIndexOf(haystack, needle string) int {
	for i := 0; i <= len(haystack)-len(needle); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func inOrder(haystack, firstNeedle, secondNeedle string) bool {
	firstIndex := stringIndexOf(haystack, firstNeedle)
	secondIndex := stringIndexOf(haystack, secondNeedle)
	return firstIndex != -1 && secondIndex != -1 && firstIndex < secondIndex
}

func mustContain(t *testing.T, haystack, needle string) {
	if !stringContains(haystack, needle) {
		t.Errorf("Expected output to contain '%s', but it didn't", needle)
	}
}

func inOrderCheck(t *testing.T, haystack, firstNeedle, secondNeedle string) {
	if !inOrder(haystack, firstNeedle, secondNeedle) {
		if !stringContains(haystack, firstNeedle) {
			t.Errorf("First string '%s' not found in output", firstNeedle)
		} else if !stringContains(haystack, secondNeedle) {
			t.Errorf("Second string '%s' not found in output", secondNeedle)
		} else {
			t.Errorf("Expected '%s' to come before '%s' in output", firstNeedle, secondNeedle)
		}
	}
}
