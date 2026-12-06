package twig

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Filters and functions whose output did not match Twig's
func TestFilterRegressions(t *testing.T) {
	cases := []struct{ src, want string }{
		// date: format codes were replaced one after another, so
		// "D" became "Mon" and its "n" became a month number
		{`{{ "2020-03-04 05:06:07"|date("D, d M Y H:i:s") }}`, "Wed, 04 Mar 2020 05:06:07"},
		{`{{ "2020-03-04"|date("jS F, l") }}`, "4th March, Wednesday"},
		{`{{ "2020-03-04 15:06:07"|date("g:i a G") }}`, "3:06 pm 15"},
		{`{{ "2020-03-04"|date("\\Y\\e\\a\\r: Y") }}`, "Year: 2020"},
		{`{{ "2020-03-22"|date("jS") }}`, "22nd"},
		{`{{ "2020-03-13"|date("jS") }}`, "13th"},
		// number_format and round round halves away from zero, on the
		// number as written (2.675 is 2.67499999... as a float64), as PHP
		{`{{ 1234.5|number_format }}`, "1,235"},
		{`{{ 2.675|number_format(2) }}`, "2.68"},
		{`{{ 1.005|number_format(2) }}`, "1.01"},
		{`{{ (-0.5)|number_format }}`, "-1"},
		{`{{ (-0.4)|number_format }}`, "0"},
		{`{{ (-0.004)|number_format(2) }}`, "0.00"},
		{`{{ 0.1234567890123456789|round(17) }}`, "0.12345678901235"},
		{`{{ 2.675|round(2) }}`, "2.68"},
		{`{{ 0.285|round(2) }}`, "0.29"},
		{`{{ -2.5|round }}`, "-3"},
		{`{{ 1250|round(-2) }}`, "1300"},
		// cycle takes the values first, then the position
		{`{{ cycle(['a', 'b'], 1) }}{{ cycle(['a', 'b'], 3) }}`, "bb"},
		// ...and, as Twig's, takes the item whose key is position % count
		{`{{ cycle({1: 'x', 0: 'y'}, 1) }}|{{ cycle({a: 1, b: 2}, 1) is null ? 'n' }}|{{ cycle(['a', 'b'], -1) is null ? 'n' }}|{{ cycle(['a', 'b'], null) }}`, "x|n|n|a"},
		// trim with a side
		{`{{ "xxaxx"|trim("x", "left") }}`, "axx"},
		{`{{ "xxaxx"|trim("x", "right") }}`, "xxa"},
		{`{{ "  a  "|trim }}`, "a"},
		// PHP's trim set: \0 and \v go, \f and a no-break space stay
		{"{{ \"\\x00\\x0B a\\f\"|trim|length }}|{{ \" a \"|trim|length }}", "2|3"},
		// join with a last delimiter; Twig's default delimiter is empty
		{`{{ [1,2,3]|join(", ", " and ") }}`, "1, 2 and 3"},
		{`{{ [1]|join(", ", " and ") }}`, "1"},
		{`{{ [1,2,3]|join }}`, "123"},
		// join of a hash joins its values, in its order
		{`{{ {b: 2, a: 1}|join(",") }}`, "2,1"},
		{`{{ {a: 1, b: 2}|map(v => v * 10)|join(",") }}`, "10,20"},
		{`{{ [1, "x", 2.5]|join("-") }}`, "1-x-2.5"},
		{`{{ {c: 3, a: 1, b: 2}|join(", ", " and ") }}`, "3, 1 and 2"},
		// split with an empty delimiter makes chunks
		{`{{ "aabbcc"|split("", 2)|join("|") }}`, "aa|bb|cc"},
		{`{{ "héllo"|split("")|join("|") }}`, "h|é|l|l|o"},
		{`{{ ""|split("")|length }}{{ ""|split("", 2)|length }}`, "11"},
		// spaceless trims the whole, as Twig
		{`[{{ " x "|spaceless }}][{{ "\n<p>\n</p>\n"|spaceless }}]`, "[x][<p></p>]"},
		// A number is a string to slice, first and last, as Twig
		{`{{ 12345|slice(1, 2) }}|{{ 12345|first }}|{{ 12345|last }}|{{ 1.5|slice(1) }}|{{ true|first }}`, "23|1|5|.5|1"},
		// strings are counted and sliced by character, not byte
		{`{{ "héllo"|length }}`, "5"},
		{`{{ "héllo"|first }}`, "h"},
		{`{{ "hellö"|last }}`, "ö"},
		// slice without a length goes to the end
		{`{{ [1,2,3,4,5]|slice(-2)|join(",") }}`, "4,5"},
		{`{{ [1,2,3,4,5]|slice(1, -1)|join(",") }}`, "2,3,4"},
		{`{{ "abcdef"|slice(-3, 2) }}`, "de"},
		{`{{ "héllo wörld"|slice(1, 4) }}|{{ "héllo wörld"|slice(-5) }}|{{ "héllo"|slice(9) }}`, "éllo|wörld|"},
		// first, last and slice of a hash go in its order, as a for loop
		{`{{ {b: 2, a: 1}|first }}{{ {b: 2, a: 1}|last }}{{ {}|first }}`, "21"},
		{`{% for k, v in {b: 2, a: 1, c: 3}|slice(1, 1) %}{{ k }}={{ v }}{% endfor %}`, "a=1"},
		{`{{ {b: 2, a: 1, c: 3}|slice(-2)|join(",") }}`, "1,3"},
		// a Go map goes in key order
		{`{{ goMap|first }}{{ goMap|last }}|{% for k, v in goMap|slice(1, 1) %}{{ k }}={{ v }}{% endfor %}`, "13|b=2"},
		// numbers sort numerically
		{`{{ [10,9,1]|sort|join(",") }}`, "1,9,10"},
		// replace takes a map
		{`{{ "I like %this% and %that%"|replace({"%this%": "foo", "%that%": "bar"}) }}`, "I like foo and bar"},
		// an empty search is ignored, as strtr
		{`{{ "abc"|replace({"": "x", "b": "y"}) }}|{{ "abc"|replace("", "x") }}`, "ayc|abc"},
		// default and empty: 0 is not empty
		{`{{ 0|default("d") }}`, "0"},
		{`{{ ""|default("d") }}`, "d"},
		{`{{ 0 is empty ? "y" : "n" }}`, "n"},
		// range counts down and over characters
		{`{{ range(3,1)|join(",") }}`, "3,2,1"},
		{`{{ range(0,10,5)|join(",") }}`, "0,5,10"},
		{`{{ range("a","c")|join(",") }}`, "a,b,c"},
		// max and min of an array
		{`{{ max([1,5,3]) }}`, "5"},
		{`{{ min([4,2,8]) }}`, "2"},
		// escaping strategies
		{`{{ "a b"|escape("url")|raw }}`, "a%20b"},
		{`{{ "a\"b"|escape("js")|raw }}`, "a\\" + "u0022b"},
		{`{{ "a b"|escape("html_attr")|raw }}`, "a&#x20;b"},
		{"{{ \"a/b\\\\c\n\t\"|escape(\"js\")|raw }}", `a\/b\\c\n\t`},
		{"{{ \"é\x01\t\x7f\u0080Ω\"|escape(\"html_attr\")|raw }}", "&#x00E9;&#xFFFD;&#x09;&#xFFFD;&#x0080;&#x03A9;"},
		{`{{ "v:[a]@b c"|escape("html_attr_relaxed")|raw }}`, "v:[a]@b&#x20;c"},
		// url_encode of a map builds a query string
		{`{{ {"a":"b","c":1}|url_encode|raw }}`, "a=b&c=1"},
		// Twig compatibility (poll 1)
		{`{{ "hELLO wORLD"|capitalize }}`, "Hello world"},
		{`{{ "hello  wORLD"|title }}`, "Hello  World"},
		{`{{ "a b"|url_encode }}`, "a%20b"},
		{`{{ "a,;b;c"|split(",;")|join("|") }}`, "a|b;c"},
		{"{{ \"a\\nb\"|nl2br|raw }}", "a<br />\nb"},
		// constant() gives PHP's json_encode flags and date formats
		{"{{ {a: [1]}|json_encode(constant('JSON_PRETTY_PRINT'))|raw }}", "{\n    \"a\": [\n        1\n    ]\n}"},
		{`{{ 'é/'|json_encode(constant('JSON_UNESCAPED_UNICODE') b-or constant('JSON_UNESCAPED_SLASHES'))|raw }}|{{ 'é/'|json_encode|raw }}`, "\"é/\"|\"\\u00e9\\/\""},
		{`{{ "2020-03-04 05:06:07"|date(constant('DATE_RFC3339_EXTENDED'), "UTC") }}`, "2020-03-04T05:06:07.000+00:00"},
		{`{{ 128 is constant('JSON_PRETTY_PRINT') ? 'y' : 'n' }}{{ '128' is constant('JSON_PRETTY_PRINT') ? 'y' : 'n' }}`, "yn"},
		// constant(name) is defined is PHP's defined(name); keys of a scalar is []
		{`{{ constant('NOPE') is defined ? 1 : 0 }}|{{ constant('DATE_ATOM') is not defined ? 1 : 0 }}|{{ constant('PHP_INT_MAX') }}|{{ constant('M_PI') }}|{{ 'a' ~ constant('PHP_EOL') ~ 'b' }}|{{ 5|keys|length }}|{{ 'a'|keys|join }}`, "0|0|9223372036854775807|3.1415926535898|a\nb|0|"},
		{`{{ constant('NOPE') ?? 'd' }}|{{ constant('PHP_INT_SIZE') ?? 'd' }}|{{ constant('NOPE') ?? constant('NOPE2') ?? 'z' }}`, "d|8|z"},
		{`{{ null is defined ? 'y' : 'n' }}|{{ 'a' is defined ? 'y' : 'n' }}|{{ [nope] is defined ? 'y' : 'n' }}|{{ (nope) is defined ? 'y' : 'n' }}`, "y|y|y|n"},
		{`{{ 'a' ?? 'd' }}|{{ nope ?? x ?? 'd' }}|{{ 'a' ~ nope ?? 'x' }}|{{ nope?.a ?? 'd' }}|{{ nope ?? 'a'|upper }}`, "a|d|ax|d|A"},
		// A hash key from a bool or a float is PHP's: true is 1, 1.9 is 1, null is ''
		{`{% set h = {1: 'x', 0: 'z', '': 'e'} %}{{ h[true] }}{{ h[false] }}{{ h[1.9] }}{{ h[-0.5] }}{{ h[null] }}{{ h[0.5] is defined ? 1 : 0 }}{{ h['01'] ?? 'n' }}{{ h['1.0'] ?? 'n' }}`, "xzxze1nn"},
		{`{{ {(true): 'a', (false): 'b', (2.5): 'c', (null): 'n', ('01'): 'z'}|json_encode|raw }}`, `{"1":"a","0":"b","2":"c","":"n","01":"z"}`},
		// ...but a computed key is cast to a string, as Twig
		{`{% set f = false %}{% set k = 3.7 %}{{ {(f): 1, (k): 2, (-1.5): 3, (false): 4, (2.5): 5, (1 + 1.5): 6}|json_encode|raw }}`, `{"":1,"3.7":2,"-1.5":3,"0":4,"2":5,"2.5":6}`},
		{`{{ [2,1]|sort|join }}|{{ [2,1]|sort(arrow=(a, b) => b <=> a)|join }}`, "12|21"},
		// json_encode writes a hash keyed 0, 1, 2... as a list, as PHP
		{`{{ {0: 'a', 1: {0: 2.0}}|json_encode|raw }}|{{ {1: 'a', 0: 'b'}|json_encode|raw }}|{{ [3, 1, 2]|slice(1, 2, true)|json_encode|raw }}`, `["a",[2]]|{"1":"a","0":"b"}|{"1":1,"2":2}`},
		// A float's negative zero is -0, as PHP; round returns a float
		{`{{ -0.0 }}|{{ -0.4|round }}|{{ -0 }}|{{ -'0' }}|{{ -'0.0' }}|{{ (-0.0)|json_encode }}|{{ (2.5|round) is same as(3) ? 'int' : 'float' }}|{{ 2.5|round }}`, "-0|-0|0|0|-0|-0|float|3"},
	}

	for _, c := range cases {
		engine := New()
		if err := engine.RegisterString("t", c.src); err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		got, err := engine.Render("t", map[string]interface{}{"goMap": map[string]interface{}{"b": 2, "a": 1, "c": 3}})
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
}

// The js, css and html_attr strategies refuse invalid UTF-8, as Twig
func TestEscapeInvalidUTF8(t *testing.T) {
	for _, strategy := range []string{"js", "css", "html_attr", "html_attr_relaxed"} {
		engine := New()
		engine.RegisterString("t", "{{ v|e('"+strategy+"') }}")
		if _, err := engine.Render("t", map[string]interface{}{"v": "a\xffb"}); err == nil {
			t.Errorf("%s: want an error", strategy)
		}
	}
}

// date converts its value as Twig: timestamps, more string formats, a
// timezone argument, the default format, and an error for a bad date
func TestDateConversion(t *testing.T) {
	ctx := map[string]interface{}{
		"t":  time.Date(2020, 3, 4, 10, 0, 0, 0, time.UTC),
		"ts": int64(86400),
	}
	for src, want := range map[string]string{
		`{{ '2020-03-04 10:00'|date('Y-m-d H:i') }}`:                                "2020-03-04 10:00",
		`{{ '2020-03-04T10:00:30'|date('H:i:s') }}`:                                 "10:00:30",
		`{{ '2020-03-04 10:00:30.5'|date('s') }}`:                                   "30",
		`{{ '2020-03-04 10:00'|date }}`:                                             "March 4, 2020 10:00",
		`{{ 0|date('Y-m-d', 'UTC') }} {{ '0'|date('Y', 'UTC') }}`:                   "1970-01-01 1970",
		`{{ ts|date('Y-m-d H:i', 'Asia/Tokyo') }}`:                                  "1970-01-02 09:00",
		`{{ '2020-03-04T10:00:00Z'|date('H:i', 'Asia/Tokyo') }}`:                    "19:00",
		`{{ '2020-03-04T10:00:00+02:00'|date('H:i', false) }}`:                      "10:00",
		`{{ t|date('H:i') }} {{ t|date('H:i', 'Asia/Tokyo') }}`:                     "10:00 19:00",
		`{{ date('2020-03-04 10:00', 'UTC')|date('Y H:i') }}`:                       "2020 10:00",
		`{{ date(0, 'UTC')|date('Y') }}`:                                            "1970",
		`{{ 1700000000|date('B|p|x|X', 'UTC') }}`:                                   "967|Z|2023|+2023",
		`{{ 86399|date('B') }} {{ (-62198755200)|date('x X', 'UTC') }}`:             "041 -0001 -0001",
		`{{ (-86399)|date('B') }} {{ (-3601)|date('B') }} {{ (-90000)|date('B') }}`: "041 999 000",
		`{{ 253402300800|date('x', 'UTC') }}`:                                       "+10000",
		`{{ ts|date('p', 'Asia/Tokyo') }}`:                                          "+09:00",
		`{{ t|date('e') }} {{ ts|date('e', 'Asia/Tokyo') }}`:                        "UTC Asia/Tokyo",
		`{{ '2020-03-04T10:00:00+02:00'|date('e', false) }}`:                        "+02:00",
		`{{ date()|date('Y') == 'now'|date('Y') ? 'y' : 'n' }}`:                     "y",
		// more of PHP's formats: @timestamp, a zone after a space, slashes,
		// month names, am/pm
		`{{ '@1600000000'|date('Y-m-d H:i', 'UTC') }} {{ '@-86400'|date('Y-m-d', 'UTC') }}`:                            "2020-09-13 12:26 1969-12-31",
		`{{ '2020-01-01 10:00 +0200'|date('H:i', 'UTC') }} {{ '2020-01-01 10:00 Europe/Paris'|date('H:i P', false) }}`: "08:00 10:00 +01:00",
		// a timezone abbreviation in any case is a fixed offset, as PHP
		`{{ '2020-07-01 10:00 pst'|date('P e', false) }}|{{ '2020-07-01 10:00 utc'|date('P e', false) }}|{{ '2020-07-01 10:00 Z'|date('P e', false) }}|{{ '2020-07-01 10:00 CET'|date('P e', false) }}|{{ '2020-07-01 10:00 +0200'|date('P e', false) }}`: "-08:00 PST|+00:00 UTC|+00:00 Z|+01:00 CET|+02:00 +02:00",
		`{{ '2020/01/02 10:30'|date('Y-m-d H:i') }} {{ '2020-01-02 3:30pm'|date('H:i') }}`:                           "2020-01-02 10:30 15:30",
		`{{ '10 September 2000'|date('Y-m-d') }} {{ '1 feb 2020'|date('Y-m-d') }} {{ 'Feb 1, 2020'|date('Y-m-d') }}`: "2000-09-10 2020-02-01 2020-02-01",
	} {
		if got := renderString(t, src, ctx); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
	for _, src := range []string{`{{ 'nope'|date }}`, `{{ date('nope') }}`, `{{ '2020-01-01 Foo/Bar'|date }}`, `{{ '@abc'|date }}`, `{{ 0|date('Y', 'No/Where') }}`, `{{ [1]|date }}`} {
		engine := New()
		engine.RegisterString("t", src)
		if _, err := engine.Render("t", nil); err == nil {
			t.Errorf("%s: want an error", src)
		}
	}
}

// date's "e" names the local timezone as PHP does, not as Go's "Local"
func TestDateLocalZoneName(t *testing.T) {
	got := renderString(t, `{{ 0|date('e') }}`, nil)
	if got == "Local" || got == "" {
		t.Fatalf("got %q, want the local IANA name", got)
	}
	if loc, err := time.LoadLocation(got); err == nil && time.Unix(0, 0).In(loc).Format("-0700") != time.Unix(0, 0).Format("-0700") {
		t.Errorf("%q is not the local timezone", got)
	}
}

// sort orders any Go number type numerically
func TestSortInt32Numerically(t *testing.T) {
	engine := New()
	if err := engine.RegisterString("t", `{{ items|sort|join(",") }}`); err != nil {
		t.Fatal(err)
	}
	got, err := engine.Render("t", map[string]interface{}{"items": []interface{}{int32(10), int32(9), int32(1)}})
	if err != nil {
		t.Fatal(err)
	}
	if got != "1,9,10" {
		t.Fatalf("got %q, want %q", got, "1,9,10")
	}
}

type attrTestObject struct{ Name string }

func (o attrTestObject) Greet(greeting string) string { return greeting + " " + o.Name }

func (o attrTestObject) Count(s ...string) int { return len(s) }

func (o attrTestObject) Join(glue string, s ...string) string { return strings.Join(s, glue) }

// format converts arguments as PHP's sprintf; attribute() reads attributes
// and calls methods dynamically
func TestFormatAndAttribute(t *testing.T) {
	cases := []struct{ src, want string }{
		{`{{ "%s-%s"|format(1, 2) }}`, "1-2"},
		{`{{ "%05.1f|%d"|format(3.14159, "7") }}`, "003.1|7"},
		{`{{ "100%% %s"|format("sure") }}`, "100% sure"},
		{`{{ "a %%"|format }}|{{ "plain"|format }}`, "a %|plain"},
		// Padding as PHP: zeros after the sign, %d and %u aligned left pad
		// with spaces, %c has no width, space is a padding character
		{`{{ "%'05d|%05.1f|%+'05d|%'05s|%-05d|%-05u|%-05x|%-'05.1f|%5c|% d|%+u|%+05.1f|%'x5d"|format(-5, -2.5, 5, '-a', -5, 5, 255, 2.5, 65, 5, 5, 2.5, -5) }}`, "-0005|-02.5|+0005|000-a|-5   |5    |ff000|2.500|A|5|5|+02.5|xxx-5"},
		{`{{ "%x %c %-3s|"|format(255, 65, "a") }}`, "ff A a  |"},
		{`{{ "%2$s %1$s %2$s"|format("a", "b") }}`, "b a b"},
		{`{{ "%'*5d|%-'.4s|"|format(42, "x") }}`, "***42|x...|"},
		{`{{ "[%s][%s]"|format(true, false) }}`, "[1][]"},
		{`{{ attribute(obj, "name") }}`, "Ali"},
		{`{{ attribute(obj, "greet", ["hi"]) }}`, "hi Ali"},
		{`{{ attribute(map, "k") }}`, "v"},
		{`[{{ attribute(map, "missing") }}]`, "[]"},
		{`{{ attribute(map, "k", []) }}|{{ attribute(obj, "Name", [1]) }}`, "v|Ali"},
		{`{{ attribute(variable=map, attribute="k") }}`, "v"},
	}
	ctx := map[string]interface{}{
		"obj": attrTestObject{Name: "Ali"},
		"map": map[string]interface{}{"k": "v"},
	}
	for _, c := range cases {
		engine := New()
		if err := engine.RegisterString("t", c.src); err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		got, err := engine.Render("t", ctx)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}

	engine := New()
	if err := engine.RegisterString("t", `{{ "%s"|format }}`); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Render("t", nil); err == nil {
		t.Error("want an error for a format without arguments")
	}
	if err := engine.RegisterString("t", `{{ attribute(object=map, attribute="k") }}`); err == nil {
		t.Error("want a syntax error for an unknown attribute() argument")
	}
	// As Twig, a core filter or function needs its required arguments
	for _, src := range []string{`{{ 'abc'|split }}`, `{{ [1]|map }}`, `{{ [1]|slice }}`, `{% apply replace %}a{% endapply %}`,
		`{{ range(1) }}`, `{{ cycle([1]) }}`, `{{ block() }}`, `{{ range(low=1) }}`, `{{ cycle(values=[1]) }}`, `{{ max() }}`} {
		if err := engine.RegisterString("t", src); err == nil || !strings.Contains(err.Error(), "is required for") {
			t.Errorf("%s: want a required argument error, got %v", src, err)
		}
	}
	// A lone argument of max or min is the array, as PHP's
	for _, src := range []string{`{{ max(1) }}`, `{{ min('a') }}`, `{{ max([]) }}`} {
		if err := engine.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
		} else if got, err := engine.Render("t", nil); err == nil {
			t.Errorf("%s: want an error, got %q", src, got)
		}
	}
	// A method that needs arguments, read without them, is an error, as
	// Twig's ArgumentCountError; it is defined
	engine.RegisterString("t", `{{ obj.greet }}`)
	if _, err := engine.Render("t", ctx); err == nil || !strings.Contains(err.Error(), "method expects 1 arguments, got 0") {
		t.Errorf("obj.greet: want an argument count error, got %v", err)
	}
	engine.RegisterString("t", `{{ obj.greet is defined ? 'y' : 'n' }}{{ obj.greet('hi') }}`)
	if got, err := engine.Render("t", ctx); err != nil || got != "yhi Ali" {
		t.Errorf("obj.greet: got %q, %v", got, err)
	}
	// A variadic method takes the extra arguments, as PHP's ...$s
	engine.RegisterString("t", `{{ obj.count }}{{ obj.count('a', 'b') }}{{ obj.join(',') }}|{{ obj.join(',', 'a', 'b') }}`)
	if got, err := engine.Render("t", ctx); err != nil || got != "02|a,b" {
		t.Errorf("variadic: got %q, %v", got, err)
	}
	engine.RegisterString("t", `{{ obj.join }}`)
	if _, err := engine.Render("t", ctx); err == nil || !strings.Contains(err.Error(), "method expects at least 1 arguments, got 0") {
		t.Errorf("obj.join: want an argument count error, got %v", err)
	}
	// ...but not a macro imported under a core name, nor a filter or function Go code replaced
	own := New()
	own.AddFunction("cycle", func(args ...interface{}) (interface{}, error) { return "C", nil })
	own.AddFilter("split", func(v interface{}, args ...interface{}) (interface{}, error) { return "S", nil })
	for src, want := range map[string]string{
		`{% macro cycle() %}M{% endmacro %}{% from _self import cycle %}{{ cycle() }}`:           "M",
		`{% macro r(a) %}R{{ a }}{% endmacro %}{% from _self import r as range %}{{ range(1) }}`: "R1",
		`{{ cycle() }}{{ 'a'|split }}`: "CS",
	} {
		if err := own.RegisterString("t", src); err != nil {
			t.Errorf("%s: %v", src, err)
		} else if got, err := own.Render("t", nil); got != want {
			t.Errorf("%s: got %q (%v), want %q", src, got, err, want)
		}
	}
	// As Twig's DefinedTest, only simple expressions can be tested
	for _, src := range []string{`{{ 'a'|upper is defined }}`, `{{ (1 + 2) is defined }}`, `{{ -nope is defined }}`,
		`{{ (nope ?? 1) is defined }}`, `{{ "a#{nope}" is defined }}`, `{{ 'a'|upper is not defined }}`,
		`{{ 'a'|upper ?? 'd' }}`, `{{ (1 + nope) ?? 'd' }}`, `{{ (nope ?? 1) ?? 2 }}`, `{{ (nope ? 1 : 2) ?? 'd' }}`} {
		if err := engine.RegisterString("t", src); err == nil || !strings.Contains(err.Error(), `the "defined" test only works with simple variables`) {
			t.Errorf("%s: want the defined test syntax error, got %v", src, err)
		}
	}
	if err := engine.RegisterString("t", `{{ "%s %s"|format(1) }}`); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Render("t", nil); err == nil {
		t.Error("want an error for too few format arguments")
	}
}

// merge used to panic when element types differed
func TestMergeMixedTypes(t *testing.T) {
	engine := New()
	if err := engine.RegisterString("t", `{{ names|merge([1])|join(",") }}`); err != nil {
		t.Fatal(err)
	}
	got, err := engine.Render("t", map[string]interface{}{"names": []string{"a", "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if got != "a,b,1" {
		t.Fatalf("got %q, want %q", got, "a,b,1")
	}
}

// An unknown escaping strategy is an error, as in Twig
func TestEscapeUnknownStrategy(t *testing.T) {
	engine := New()
	if err := engine.RegisterString("t", `{{ "x"|escape("nope") }}`); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Render("t", nil); err == nil {
		t.Fatal("want error for unknown escaping strategy")
	}
}

// constant() of an unknown name or of a class errors, as Twig
// null given to a filter or test of items is an error, as Twig's "expects a
// sequence or a mapping"; an empty array is not
func TestNullSequenceErrors(t *testing.T) {
	for _, src := range []string{
		`{{ null|sort }}`, `{{ u|sort }}`, `{{ null|batch(2) }}`, `{{ null|column('a') }}`,
		`{{ null|filter(x => x) }}`, `{{ null|map(x => x) }}`, `{{ null|find(x => x) }}`,
		`{{ null|reduce((c, x) => c, 5) }}`, `{{ null has some x => x }}`, `{{ null has every x => x }}`,
	} {
		e := New()
		if err := e.RegisterString("t", src); err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got, err := e.Render("t", map[string]interface{}{"u": nil}); err == nil {
			t.Errorf("%s: got %q, want an error", src, got)
		}
	}
	e := New()
	src := `{{ []|sort|length }}{{ []|batch(2)|length }}{{ []|column('a')|length }}{{ []|filter(x => x)|length }}` +
		`{{ []|map(x => x)|length }}{{ []|find(x => x) is null ? 'n' }}{{ []|reduce((c, x) => c, 5) }}` +
		`{{ ([] has some x => x) ? 'y' : 'n' }}{{ ([] has every x => x) ? 'y' : 'n' }}`
	if err := e.RegisterString("t", src); err != nil {
		t.Fatal(err)
	}
	if got, err := e.Render("t", nil); got != "00000n5ny" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestConstantErrors(t *testing.T) {
	for src, want := range map[string]string{
		`{{ constant('NOPE') }}`:                  `constant "NOPE" is undefined`,
		`{{ 1 is constant('NOPE') }}`:             `constant "NOPE" is undefined`,
		`{{ constant('JSON_HEX_TAG', 'Class') }}`: "class constants are not supported",
		// A charset convert_encoding does not know is an error, not ''
		`{{ '€'|convert_encoding('Windows-1252', 'UTF-8') }}`:  `convert_encoding: unsupported charset "Windows-1252"`,
		`{{ 'a'|convert_encoding('UTF-8', 'ASCII//IGNORE') }}`: `convert_encoding: unsupported charset "ASCII//IGNORE"`,
		// Twig has a true test but no false one
		`{{ 1 is false }}`: `test 'false' not found`,
		// cycle needs a non-empty array
		`{{ cycle('a', 1) }}`: `the "cycle" function expects an array`,
		`{{ cycle([], 1) }}`:  `the "cycle" function expects a non-empty sequence`,
		// An arrow function has no string form
		`{{ x => 1 }}`:          "an arrow function cannot be printed",
		`{{ (x => 1) ?: 'a' }}`: "an arrow function cannot be printed",
		`{{ u ?? (x => x) }}`:   "an arrow function cannot be printed",
		// nor can it be used as a string
		`{{ (x => 1) ~ 'a' }}`:                 "cannot be converted to a string",
		`{% set f = x => 1 %}{{ "a#{f}" }}`:    "cannot be converted to a string",
		`{{ 'a' matches (x => 1) }}`:           "cannot be converted to a string",
		`{{ (x => 1)|upper }}`:                 "cannot be converted to a string",
		`{{ (x => 1)|e }}`:                     "cannot be converted to a string",
		`{{ [x => 1]|join }}`:                  "cannot be converted to a string",
		`{{ [1, x => 1]|join(',', ' and ') }}`: "cannot be converted to a string",
		`{{ [1, 2]|join(x => 1) }}`:            "cannot be converted to a string",
		`{{ 'a'|replace({a: x => 1}) }}`:       "cannot be converted to a string",
		`{{ '%s'|format(x => 1) }}`:            "cannot be converted to a string",
		`{{ {(x => 1): 1}|length }}`:           "cannot be converted to a string",
	} {
		engine := New()
		if err := engine.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if _, err := engine.Render("t", nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", src, err, want)
		}
	}
}

// Every filter of a chain is checked in a sandbox, not only the last one
func TestSandboxChecksWholeFilterChain(t *testing.T) {
	engine := New()
	policy := NewDefaultSecurityPolicy()
	engine.EnableSandbox(policy) // allows upper, not json_encode
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"page":    `{% include 'partial' sandboxed %}`,
		"partial": `{{ {"a": 1}|json_encode|upper }}`,
	}))

	_, err := engine.Render("page", nil)
	if err == nil || !strings.Contains(err.Error(), "json_encode") {
		t.Fatalf("want a sandbox violation for json_encode, got %v", err)
	}
}

// A for loop's sequence is an expression like any other: its filters run
// and are checked in a sandbox
func TestForSequenceFilters(t *testing.T) {
	for src, want := range map[string]string{
		`{% for x in [3,1,2]|sort %}{{ x }}{% endfor %}`:           "123",
		`{% for x in [3,1,2]|sort|reverse %}{{ x }}{% endfor %}`:   "321",
		`{% for x in []|sort %}a{% else %}e{% endfor %}`:           "e",
		`{% for x in 'a,b'|split(',') %}{{ x }}{% endfor %}`:       "ab",
		`{{ count([1, 2]) }} {{ count('çö') }} {{ length('çö') }}`: "2 2 2",
	} {
		if got := renderString(t, src, nil); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}

	engine := New()
	engine.EnableSandbox(NewDefaultSecurityPolicy())
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"page":    `{% include 'partial' sandboxed %}`,
		"partial": `{% for x in [1]|json_encode|split(',') %}{{ x }}{% endfor %}`,
	}))
	if _, err := engine.Render("page", nil); err == nil || !strings.Contains(err.Error(), "json_encode") {
		t.Fatalf("want a sandbox violation for json_encode, got %v", err)
	}
}

// The filters that build arrays keep keys and order as PHP's array functions
// do: a result whose keys are 0, 1, 2... is a list, any other a hash
func TestArrayFiltersKeepOrder(t *testing.T) {
	data := map[string]interface{}{"items": map[string]interface{}{"foo": "bar"}}
	cases := []struct{ src, want string }{
		// sort is asort (uasort with an arrow function)
		{`{% for k, v in {b:2,a:1,c:0}|sort %}{{ k }}={{ v }} {% endfor %}`, "c=0 a=1 b=2 "},
		{`{% for k, v in {b:2,a:1,c:0}|sort((x, y) => y <=> x) %}{{ k }}={{ v }} {% endfor %}`, "b=2 a=1 c=0 "},
		{`{% for k, v in [3, 1, 2]|sort %}{{ k }}={{ v }} {% endfor %}`, "1=1 2=2 0=3 "},
		{`{{ [4, 1]|sort|join }}{{ ['foo', 'bar']|sort|join }}{{ [3, '10', 2]|sort|join(',') }}`, "14barfoo2,3,10"},
		// slice is array_slice: integer keys are numbered again unless
		// preserve_keys, string keys stay
		{`{{ [3, 1, 2]|slice(1, 1, true)|json_encode|raw }}|{{ [3, 1, 2]|slice(1, preserve_keys: true)|keys|join }}|{{ [3, 1, 2]|sort|slice(0, 2)|json_encode|raw }}`, `{"1":1}|12|[1,2]`},
		// null is sliced as the string ''
		{`{{ (null|slice(0, 1)) is same as('') ? 'E' : 'X' }}`, "E"},
		{`{{ {5: 'a', 6: 'b', x: 'c'}|slice(1)|json_encode|raw }}|{{ {5: 'a', 6: 'b', x: 'c'}|slice(1, 2, true)|json_encode|raw }}`, `{"0":"b","x":"c"}|{"6":"b","x":"c"}`},
		// reverse is array_reverse
		{`{{ {a:1,b:2}|reverse|keys|join(',') }}`, "b,a"},
		{`{{ {'a': 'c', 'b': 'a'}|reverse|join(',') }}`, "a,c"},
		{`{% for k, v in [1, 2, 3]|reverse %}{{ k }}={{ v }} {% endfor %}`, "0=3 1=2 2=1 "},
		{`{% for k, v in [1, 2, 3]|reverse(true) %}{{ k }}={{ v }} {% endfor %}`, "2=3 1=2 0=1 "},
		{`{{ {'a': 'c', 'b': 'a'}|reverse(preserve_keys=true)|join(',') }}`, "a,c"},
		// merge is array_merge
		{`{% for k, v in {b:1}|merge({a:2,b:3}) %}{{ k }}={{ v }} {% endfor %}`, "b=3 a=2 "},
		{`{% for k, v in [1]|merge({a:2}) %}{{ k }}={{ v }} {% endfor %}`, "0=1 a=2 "},
		{`{% for k, v in {b:1,a:2}|merge([5]) %}{{ k }}={{ v }} {% endfor %}`, "b=1 a=2 0=5 "},
		{`{% for k, v in {'1':'x', b:1}|merge({'1':'y'}) %}{{ k }}={{ v }} {% endfor %}`, "0=x b=1 1=y "},
		{`{{ merge({b:1}, {a:2})|keys|join }}`, "ba"},
		{`{{ [1, 2, 3]|merge([4, 5, 6])|join }}`, "123456"},
		{`{{ items|merge({'bar': 'foo'})|join }} {{ items|merge({'bar': 'foo'})|keys|join }}`, "barfoo foobar"},
		{`{{ {'bar': 'foo'}|merge(items)|join }} {{ {'bar': 'foo'}|merge(items)|keys|join }}`, "foobar barfoo"},
		// filter and map keep the keys
		{`{% for k, v in [1, 5, 3, 4, 5]|filter(v => v > 3) %}{{ k }}={{ v }} {% endfor %}`, "1=5 3=4 4=5 "},
		{`{% for k, v in {b:1,a:2,c:3}|filter(v => v > 1) %}{{ k }}={{ v }} {% endfor %}`, "a=2 c=3 "},
		{`{% for k, v in {b:1,a:2}|map(v => v * 2) %}{{ k }}={{ v }} {% endfor %}`, "b=2 a=4 "},
		{`{{ ['a', 'b']|filter(v => v is same as('a'))|join(', ') }}`, "a"},
		// column with an index and batch keep the order and keys
		{`{% for k, v in [{id:'z',n:1},{id:'y',n:2},{n:3}]|column('n', 'id') %}{{ k }}={{ v }} {% endfor %}`, "z=1 y=2 0=3 "},
		{`{% for r in {b:1,a:2,c:3}|batch(2) %}{{ r|keys|join }};{% endfor %}`, "ba;c;"},
		{`{% for r in [1, 2, 3]|batch(2) %}{{ r|keys|join }};{% endfor %}`, "01;2;"},
		{`{% for r in [1, 2, 3]|batch(2, 'x') %}{{ r|keys|join }};{% endfor %}`, "01;23;"},
		{`{{ {'foo': 'bar', 'key': 'value'}|batch(4, 'fill')|first|keys|join(',') }}`, "foo,key,0,1"},
		// keys 0, 1, 2... in order make a list, as in PHP's json_encode
		{`{{ [3, 1]|sort|json_encode|raw }} {{ [3, 1]|sort|reverse|json_encode|raw }} {{ {a:1}|merge({b:2})|json_encode|raw }}`, `{"1":1,"0":3} [3,1] {"a":1,"b":2}`},
	}
	for _, c := range cases {
		engine := New()
		if err := engine.RegisterString("t", c.src); err != nil {
			t.Fatal(err)
		}
		got, err := engine.Render("t", data)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
		} else if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
}

type sumObject struct{}

func (sumObject) Sum(items []interface{}) int {
	total := 0
	for _, v := range items {
		n, _ := toFloat64(v)
		total += int(n)
	}
	return total
}

// Go code gets a hash with integer keys only, such as a sorted or filtered
// list, as a list of its values in order, and any other hash as a map
func TestHashWithIntegerKeysReachesGoAsList(t *testing.T) {
	engine := New()
	engine.AddFilter("show", func(value interface{}, args ...interface{}) (interface{}, error) {
		return fmt.Sprintf("%T %v", value, value), nil
	})
	data := map[string]interface{}{"obj": sumObject{}, "nums": []int{3, 1, 2}}
	for src, want := range map[string]string{
		`{{ [3, 1, 2]|sort|show }}`:                   "[]interface {} [1 2 3]",
		`{{ nums|sort|show }}`:                        "[]interface {} [1 2 3]",
		`{{ [1, 5, 7]|filter(v => v > 1)|show }}`:     "[]interface {} [5 7]",
		`{{ obj.sum([1, 5, 7]|filter(v => v > 1)) }}`: "12",
		`{{ {b: 2, a: 1}|sort|show }}`:                "map[string]interface {} map[a:1 b:2]",
		`{{ {}|show }}`:                               "map[string]interface {} map[]",
	} {
		if err := engine.RegisterString("t", src); err != nil {
			t.Fatal(err)
		}
		if got, err := engine.Render("t", data); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

// The batch and column filters, as in Twig
func TestBatchAndColumn(t *testing.T) {
	type user struct {
		ID   int
		Name string
	}
	data := map[string]interface{}{"users": []user{{7, "x"}, {3, "y"}}}
	cases := []struct{ src, want string }{
		{`{% for row in [1,2,3,4,5]|batch(2, 'x') %}{{ row|join }};{% endfor %}`, "12;34;5x;"},
		{`{% for row in [1,2,3,4,5]|batch(2.5) %}{{ row|join }};{% endfor %}`, "123;45;"},
		{`{{ []|batch(2)|length }}`, "0"},
		{`{% for row in {a:1,b:2,c:3}|batch(2) %}{% for k, v in row %}{{ k }}{{ v }}{% endfor %};{% endfor %}`, "a1b2;c3;"},
		{`{% for row in {a:1,b:2,c:3}|batch(2, preserve_keys=false) %}{{ row|join }};{% endfor %}`, "12;3;"},
		{`{{ [{a:1},{b:2},{a:3}]|column('a')|join(',') }}`, "1,3"},
		{`{{ users|column('Name')|join(',') }}`, "x,y"},
		{`{% for k, v in users|column('Name', 'ID') %}{{ k }}={{ v }};{% endfor %}`, "7=x;3=y;"},
	}
	for _, c := range cases {
		engine := New()
		if err := engine.RegisterString("t", c.src); err != nil {
			t.Fatal(err)
		}
		got, err := engine.Render("t", data)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
		} else if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}

	engine := New()
	engine.RegisterString("t", `{{ [1]|batch(0) }}`)
	if _, err := engine.Render("t", nil); err == nil {
		t.Error("want an error for batch(0)")
	}
}

// date_modify and relative dates, with PHP's common relative formats
func TestDateModify(t *testing.T) {
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	cases := []struct{ src, want string }{
		{`{{ '2020-01-31'|date_modify('+1 day')|date('Y-m-d') }}`, "2020-02-01"},
		{`{{ '2020-01-31 10:00'|date_modify('-2 weeks 3 hours')|date('Y-m-d H:i') }}`, "2020-01-17 13:00"},
		{`{{ '2020-03-15'|date_modify('1 month ago')|date('Y-m-d') }}`, "2020-02-15"},
		{`{{ '2020-03-15 10:30'|date_modify('+1year -1sec')|date('Y-m-d H:i:s') }}`, "2021-03-15 10:29:59"},
		{`{{ '2020-03-15 10:30'|date_modify('tomorrow')|date('Y-m-d H:i') }}`, "2020-03-16 00:00"},
		{`{{ 'é'|convert_encoding('ISO-8859-1', 'UTF-8')|length }}|{{ 'é'|convert_encoding('latin1', 'utf8')|convert_encoding(from='ISO-8859-1', to='UTF-8') }}|{{ 'é'|convert_encoding('ASCII', 'UTF-8') }}|{{ 5|convert_encoding('ASCII', 'UTF-8') }}`, "1|é||5"},
		{`{{ '2020-03-15 10:30'|date_modify(modifier='noon')|date('H:i') }}`, "12:00"},
		{`{{ date('+1 day')|date('Y-m-d') }}`, tomorrow},
		{`{{ 'tomorrow'|date('Y-m-d') }}`, tomorrow},
		{`{{ '2020-01-31 +1 day'|date('Y-m-d') }}`, "2020-02-01"},
		{`{{ '2020-01-31 10:00 noon'|date('Y-m-d H:i') }}`, "2020-01-31 12:00"},
		// 2020-01-15 is a Wednesday
		{`{{ '2020-01-15 10:30'|date_modify('next monday')|date('Y-m-d H:i') }}`, "2020-01-20 00:00"},
		{`{{ '2020-01-15'|date_modify('monday')|date('Y-m-d') }} {{ '2020-01-15 10:30'|date_modify('Wednesday')|date('Y-m-d H:i') }}`, "2020-01-20 2020-01-15 00:00"},
		{`{{ '2020-01-15'|date_modify('next wed')|date('Y-m-d') }} {{ '2020-01-15'|date_modify('last wednesday')|date('Y-m-d') }} {{ '2020-01-15'|date_modify('previous fri')|date('Y-m-d') }}`, "2020-01-22 2020-01-08 2020-01-10"},
		{`{{ '2020-01-15 10:30'|date_modify('next month')|date('Y-m-d H:i') }} {{ '2020-01-15'|date_modify('last year')|date('Y-m-d') }} {{ '2020-01-15'|date_modify('last day')|date('Y-m-d') }}`, "2020-02-15 10:30 2019-01-15 2020-01-14"},
		{`{{ '2020-01-31 10:30'|date_modify('last day of next month')|date('Y-m-d H:i') }} {{ '2020-01-31'|date_modify('first day of next month')|date('Y-m-d') }} {{ '2020-01-15'|date_modify('last day of this month')|date('Y-m-d') }}`, "2020-02-29 10:30 2020-02-01 2020-01-31"},
		{`{{ '2020-01-15 next monday'|date('Y-m-d') }}`, "2020-01-20"},
	}
	for _, c := range cases {
		engine := New()
		if err := engine.RegisterString("t", c.src); err != nil {
			t.Fatal(err)
		}
		got, err := engine.Render("t", nil)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
		} else if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}

	for _, src := range []string{`{{ 'now'|date_modify('+1 parsec') }}`, `{{ 'now'|date_modify('+1') }}`, `{{ 'soon'|date('Y') }}`, `{{ '2020-01-31 soon'|date('Y') }}`, `{{ 'now'|date_modify('next parsec') }}`, `{{ 'now'|date_modify('next') }}`} {
		engine := New()
		engine.RegisterString("t", src)
		if _, err := engine.Render("t", nil); err == nil {
			t.Errorf("%s: want an error", src)
		}
	}
}

type lengthTestText struct{ s string }

func (t *lengthTestText) String() string { return t.s }

// length and empty on a Go object are Twig's: a Stringable's are those of
// its string, any other object's length is 1 and it is not empty
func TestLengthOfObject(t *testing.T) {
	var none *lengthTestText
	src := `{{ o|length }}{{ o is empty ? 'y':'n' }}|{{ s|length }}{{ s is empty ? 'y':'n' }}|` +
		`{{ e|length }}{{ e is empty ? 'y':'n' }}|{{ n|length }}{{ n is empty ? 'y':'n' }}|{{ length(o) }}|` +
		`{{ d|length }}{{ d is empty ? 'y':'n' }}{{ pd|length }}`
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	got := renderString(t, src, map[string]interface{}{
		"o": &attrTestObject{Name: "x"}, "s": &lengthTestText{"héllo"}, "e": &lengthTestText{}, "n": none,
		"d": day, "pd": &day,
	})
	// A date is PHP's DateTime, not Stringable: its length is 1
	if want := "1n|5n|0y|0y|1|1n1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// abs is PHP's abs (a TypeError for a non-numeric string); round casts with
// (float) and takes only the common, ceil and floor methods, as Twig
func TestAbsAndRoundAsPHP(t *testing.T) {
	src := `{{ ' 12'|abs }}|{{ '-3.5'|abs }}|{{ null|abs }}|{{ true|abs }}|` +
		`{{ '12abc'|round }}|{{ 'abc'|round }}|{{ '2.5x'|round }}|{{ null|round }}|{{ 1.25|round(1, 'ceil') }}`
	if got := renderString(t, src, nil); got != "12|3.5|0|1|12|0|3|0|1.3" {
		t.Errorf("got %q", got)
	}
	for _, src := range []string{`{{ '12abc'|abs }}`, `{{ ''|abs }}`, `{{ [1]|abs }}`, `{{ 1|round(0, 'ceiling') }}`, `{{ 1|round(0, 'Floor') }}`} {
		engine := New()
		engine.RegisterString("t", src)
		if _, err := engine.Render("t", nil); err == nil {
			t.Errorf("%s: want an error", src)
		}
	}
}
