package twig

import "testing"

func TestAutoescape(t *testing.T) {
	context := map[string]interface{}{
		"html": `<b class="x">Tom & 'Jerry'</b>`,
		"safe": SafeString("<i>ok</i>"),
		"flag": true,
		"off":  false,
		"user": map[string]interface{}{"name": "<script>"},
	}

	tests := []struct {
		name, source, want string
	}{
		{"variable", "{{ html }}", "&lt;b class=&quot;x&quot;&gt;Tom &amp; &#039;Jerry&#039;&lt;/b&gt;"},
		{"attribute", "{{ user.name }}", "&lt;script&gt;"},
		{"raw", "{{ html|raw }}", `<b class="x">Tom & 'Jerry'</b>`},
		{"escape is not doubled", "{{ '<'|e }}{{ user.name|escape }}", "&lt;&lt;script&gt;"},
		{"filter after raw escapes again", "{{ user.name|raw|upper }}", "&lt;SCRIPT&gt;"},
		{"other filters escape", "{{ user.name|upper }}", "&lt;SCRIPT&gt;"},
		{"literal", "{{ '<br>' }}", "<br>"},
		{"ternary of literals", "{{ flag ? '<b>' : '' }}", "<b>"},
		{"ternary with a variable", "{{ flag ? html : '' }}", "&lt;b class=&quot;x&quot;&gt;Tom &amp; &#039;Jerry&#039;&lt;/b&gt;"},
		{"the literal branch of a ternary", "{{ flag ? '<b>' : html }}|{{ off ? '<b>' : user.name }}|{{ flag ? (off ? html : '<i>') : '' }}", "<b>|&lt;script&gt;|<i>"},
		{"the literal side of ?: and ??", "{{ '<b>' ?: html }}|{{ off ?: '<i>' }}|{{ missing ?? '<u>' }}|{{ '<s>' ?? html }}|{{ user.name ?? '<u>' }}", "<b>|<i>|<u>|<s>|&lt;script&gt;"},
		{"trim keeps a safe string safe", "{% set s %} <b>{{ user.name }}</b> {% endset %}{{ s|trim }}|{{ user.name|trim }}|{{ s|trim('x') }}", "<b>&lt;script&gt;</b>|&lt;script&gt;| &lt;b&gt;&amp;lt;script&amp;gt;&lt;/b&gt; "},
		{"trim keeps only a runtime safe string safe", "{% set s %} <b> {% endset %}{{ s|raw|trim }}|{{ s|e|trim }}|{{ user.name|raw|trim }}|{{ '<a>'|e|trim }}|{{ '<a>'|nl2br|trim }}|{% apply raw|trim %} <i> {% endapply %}|{% apply e|trim %}<i>{% endapply %}", "<b>|&amp;lt;b&amp;gt;|&lt;script&gt;|&amp;lt;a&amp;gt;|&lt;a&gt;|<i>|&amp;lt;i&amp;gt;"},
		{"default passes a safe string on", "{% set s %}<b>{% endset %}{% set e %}{% endset %}{{ s|default('x') }}|{{ s|default('x')|trim }}|{{ e|default('<i>') }}|{{ user.name|default('x') }}", "<b>|<b>|&lt;i&gt;|&lt;script&gt;"},
		{"trim of a literal is escaped", "{{ '<a>'|trim }}|{{ ('<a>'|trim) }}|{{ '<a>'|nl2br }}|{{ '<a>'|spaceless }}", "&lt;a&gt;|&lt;a&gt;|<a>|<a>"},
		{"concatenation", "{{ '<p>' ~ user.name }}", "&lt;p&gt;&lt;script&gt;"},
		{"SafeString value", "{{ safe }}", "<i>ok</i>"},
		// As Twig, raw and escape are safe only where printed
		{"raw is safe only where printed", "{% set s = user.name|raw %}{{ s }}|{{ [user.name|raw]|first }}|{{ 1 ? user.name|raw }}|{{ ('<b>'|raw) ~ '' }}", "&lt;script&gt;|&lt;script&gt;|<script>|&lt;b&gt;"},
		{"escape is safe only where printed", "{% set s = user.name|e %}{{ s }}|{{ s|raw }}", "&amp;lt;script&amp;gt;|&lt;script&gt;"},
		{"block set is safe", "{% set s %}<b>{{ user.name }}</b>{% endset %}{{ s }}", "<b>&lt;script&gt;</b>"},
		{"nl2br escapes its input", "{{ user.name|nl2br }}", "&lt;script&gt;"},
		{"booleans", "[{{ flag }}][{{ off }}]", "[1][]"},
		{"numbers", "{{ 1.5 + 1 }}", "2.5"},
		{"autoescape false", "{% autoescape false %}{{ user.name }}{% endautoescape %}{{ user.name }}", "<script>&lt;script&gt;"},
		{"autoescape js", "{% autoescape 'js' %}{{ user.name }}{% endautoescape %}", "\\u003Cscript\\u003E"},
		{"autoescape html", "{% autoescape %}{{ user.name }}{% endautoescape %}", "&lt;script&gt;"},
		{"e is safe only for html", "{% autoescape 'js' %}{{ user.name|e }}{% endautoescape %}", "\\u0026lt\\u003Bscript\\u0026gt\\u003B"},
		{"e('js') is safe for js", "{% autoescape 'js' %}{{ user.name|e('js') }}{{ user.name|raw }}{% endautoescape %}", "\\u003Cscript\\u003E<script>"},
		{"e('html_attr') is safe for html", "{{ 'a&b'|e('html_attr') }}{{ 'a&b'|e('html_attr_relaxed') }}", "a&amp;ba&amp;b"},
		{"e('html_attr') is safe for html_attr_relaxed", "{% autoescape 'html_attr_relaxed' %}{{ 'a:b'|e('html_attr') }}{{ user.name }}{% endautoescape %}", "a&#x3A;b&lt;script&gt;"},
		{"e('html_attr_relaxed') is not safe for html_attr", "{% autoescape 'html_attr' %}{{ 'a:b'|e('html_attr_relaxed') }}{% endautoescape %}", "a&#x3A;b"},
		{"nl2br is safe only for html", "{% autoescape 'js' %}{{ user.name|nl2br }}{% endautoescape %}", "\\u0026lt\\u003Bscript\\u0026gt\\u003B"},
		{"nl2br escapes without autoescape", "{% autoescape false %}{{ user.name|nl2br }}{{ '<b>'|nl2br }}{% endautoescape %}", "&lt;script&gt;<b>"},
		{"pre-escape skips html-safe without autoescape", "{% autoescape false %}{{ user.name|e|nl2br }}{% endautoescape %}", "&lt;script&gt;"},
		{"pre-escape skips html-safe in js", "{% autoescape 'js' %}{{ user.name|nl2br|spaceless }}{% endautoescape %}", "\\u0026lt\\u003Bscript\\u0026gt\\u003B"},
		{"apply pre-escape skips html-safe", "{% autoescape false %}{% apply e|nl2br %}<{% endapply %}{% endautoescape %}", "&lt;"},
		{"e without autoescape is not safe", "{% autoescape false %}{% set s = user.name|e %}{% endautoescape %}{{ s }}", "&amp;lt;script&amp;gt;"},
		{"apply output is escaped", "{% apply upper %}<b>{% endapply %}{% autoescape 'js' %}{% apply e %}<{% endapply %}{% endautoescape %}", "&lt;B&gt;\\u0026lt\\u003B"},
		{"loop", "{% for x in ['<a>', '&'] %}{{ x }}{% endfor %}", "&lt;a&gt;&amp;"},
		{"macro output is not escaped twice", "{% macro m(v) %}<i>{{ v }}</i>{% endmacro %}{{ _self.m(user.name) }}", "<i>&lt;script&gt;</i>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderString(t, tt.source, context); got != tt.want {
				t.Errorf("%s\n got: %q\nwant: %q", tt.source, got, tt.want)
			}
		})
	}
}

func TestAutoescapeIncludeAndExtends(t *testing.T) {
	engine := New()
	engine.RegisterString("partial", "<p>{{ v }}</p>")
	engine.RegisterString("base", "<main>{% block body %}{% endblock %}</main>")
	engine.RegisterString("include_tag", "{% include 'partial' %}")
	engine.RegisterString("child", "{% extends 'base' %}{% block body %}{{ v }}{% endblock %}")

	for name, want := range map[string]string{
		"include_tag": "<p>&lt;x&gt;</p>",
		"child":       "<main>&lt;x&gt;</main>",
	} {
		got, err := engine.Render(name, map[string]interface{}{"v": "<x>"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestSetAutoescapeOff(t *testing.T) {
	engine := New()
	engine.SetAutoescape(false)
	engine.RegisterString("t", "{{ v }}|{{ v|e }}")
	got, err := engine.Render("t", map[string]interface{}{"v": "<x>"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "<x>|&lt;x&gt;"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
