package twig

import "testing"

// Twig's capturing_block, parent_isolation and block_with_template_parent fixtures.
func TestInheritanceFixtures(t *testing.T) {
	cases := []struct {
		name      string
		templates map[string]string
		want      string
	}{
		{"capturing_block", map[string]string{
			"index.twig":  "{% extends \"layout.twig\" %}\n\n{% set foo %}\n    {%- block content %}FOO{% endblock %}\n{% endset %}\n\n{% block content1 %}BAR{{ foo }}{% endblock %}\n",
			"layout.twig": "{% block content %}{% endblock %}\n{% block content1 %}{% endblock %}\n",
		}, "FOOBARFOO"},
		{"parent_isolation", map[string]string{
			"index.twig":    "{% extends \"base.twig\" %}\n{% block content %}{% include \"included.twig\" %}{% endblock %}\n\n{% block footer %}Footer{% endblock %}\n",
			"included.twig": "{% extends \"base.twig\" %}\n{% block content %}Included Content{% endblock %}\n",
			"base.twig":     "{% block content %}Default Content{% endblock %}\n\n{% block footer %}Default Footer{% endblock %}\n",
		}, "Included Content\nDefault Footer\nFooter"},
		{"block_with_template_parent", map[string]string{
			"index.twig":      "{{ block('block1', 'theme.html.twig') }}\n",
			"theme.html.twig": "{% extends 'base.html.twig' %}\n\n{%- block block1 -%}\n    {{- parent() -}}\n    BLOCK1THEME/\n{%- endblock -%}\n\n{%- block block2 -%}\n    BLOCK2THEME/\n{%- endblock -%}\n",
			"base.html.twig":  "{%- block block1 -%}\n    BLOCK1BASE/\n    {{- block('block2') -}}\n{%- endblock -%}\n\n{%- block block2 -%}\n    BLOCK2BASE/\n{%- endblock -%}\n",
		}, "BLOCK1BASE/BLOCK2THEME/BLOCK1THEME/\n"},
		{"parent_isolation with the include function", map[string]string{
			"index.twig":    "{% extends \"base.twig\" %}{% block content %}{{ include('included.twig') }}{% endblock %}{% block footer %}Footer{% endblock %}",
			"included.twig": "{% extends \"base.twig\" %}{% block content %}Included{% endblock %}",
			"base.twig":     "{% block content %}Default{% endblock %}/{% block footer %}Default Footer{% endblock %}",
		}, "Included/Default Footer/Footer"},
		{"block(name, template) with a block the template inherits", map[string]string{
			"index.twig": "[{{ block('x', 't.twig') }}][{{ block('x', 't.twig') is defined ? 1 : 0 }}][{{ block('y', 't.twig') is defined ? 1 : 0 }}]",
			"t.twig":     "{% extends 'b.twig' %}",
			"b.twig":     "{% block x %}B{{ block('z') }}{% endblock %}{% block z %}Z{% endblock %}",
		}, "[BZ][1][0]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			engine := New()
			engine.RegisterLoader(NewArrayLoader(c.templates))
			got, err := engine.Render("index.twig", nil)
			if err != nil || got != c.want {
				t.Errorf("got %q, %v, want %q", got, err, c.want)
			}
		})
	}

	// block() with templates extending each other fails, without hanging
	engine := New()
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"index.twig": "{{ block('x', 'a.twig') }}",
		"a.twig":     "{% extends 'b.twig' %}{% block x %}a{% endblock %}",
		"b.twig":     "{% extends 'a.twig' %}",
	}))
	if _, err := engine.Render("index.twig", nil); err == nil {
		t.Error("block() over an extends cycle: want an error")
	}

	// block(name, template) is defined with a missing template fails, as Twig
	engine = New()
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"index.twig": "{{ block('x', 'missing.twig') is defined ? 1 : 0 }}",
	}))
	if _, err := engine.Render("index.twig", nil); err == nil {
		t.Error("block('x', 'missing.twig') is defined: want an error")
	}
}
