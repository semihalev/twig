# Twig v1.1.0 Release Notes

This release makes the engine render templates as Twig 3 for PHP does: the same output, the same errors and the same syntax. Run with strict variables as Twig's own test suite runs, 447 of the 475 template fixtures of Twig 3.31 pass; the others need Twig's PHP test extension, or test behavior Twig 4 removes. Many templates render differently than before, so read [Upgrading](#upgrading) first.

Highlights:

- Twig 3 syntax: the null-safe operator `?.`, assignment and destructuring (`{% do [a, b] = items %}`), `===`, `??`, `**`, `..`, `?:`, arrow functions (`map`, `filter`, `reduce`, `find`, `sort`, `has some`), the spread operator, named arguments, string interpolation and inline comments.
- Tags: `use`, `embed`, `with`, `guard`, `apply` with filter chains, the block form of `set`, `sandbox`, and template lists in `extends` and `include`.
- Autoescaping on by default, with Twig's rules for safe values; `SetStrictVars(true)` now works, as Twig's `strict_variables`.
- Filters and functions that give PHP's results: `date`, `format`, `number_format`, `round`, `json_encode`, `escape`, `sort`, `merge`, `slice`, `split`, `url_encode`, `random`, `cycle` and more, with new ones such as `batch`, `column`, `shuffle`, `convert_encoding`, `date_modify`, `include()`, `block()`, `source()` and `constant()`.
- Fixes for concurrent renders, cached templates rendering empty output, names that escape `FileSystemLoader`'s paths, and filters a sandboxed template could use without the policy allowing them.
- Fewer allocations: a child template renders with 4 allocations instead of 12, `import` is about 5 times faster, and integer arithmetic, filter chains and `Buffer.WriteFloat` allocate less or nothing.

## Upgrading

These changes are the most likely to change what an existing template renders. Each is described under [Breaking Changes](#breaking-changes-twig-compatibility).

- Output is HTML escaped by default. Mark trusted HTML with `|raw` or a `twig.SafeString`, or call `engine.SetAutoescape(false)` for the old behavior. `|raw` keeps a value safe only where it is printed: `{% set s = x|raw %}{{ s }}` is escaped.
- The newline after a `{% ... %}` tag or a comment is removed, so a tag alone on its line leaves no blank line.
- `{{ true }}` prints `1` and `{{ false }}` prints nothing; a sequence or hash printed as a string is `Array`; floats print with PHP's 14 significant digits.
- A hash keeps the order its keys are written in, and `sort` keeps the keys of the items it sorts, as PHP's `asort`.
- A macro sees only its arguments, the globals and its template's imports, not the caller's variables. A variable set in a block or first set in a loop ends with it.
- In a sandbox, tags are checked against `AllowedTags`; add the tags your sandboxed templates use.
- `null` given to `sort`, `map`, `filter`, `reduce`, `batch` or `column` is an error: write `(items ?? [])|sort`.
- `date` without a format prints `F j, Y H:i`, and a date it cannot parse is an error.
- `capitalize` lowers the rest of the string, `nl2br` keeps the newline, `join` joins with an empty string, `url_encode` writes a space as `%20`, and `default` and `empty` no longer treat `0` as empty.
- For Go code: the tests `same_as` and `divisible_by` are named `same as` and `divisible by`; `NewIncludeNode` and `GetIncludeNode` take the variables as one `Node`; calling a method a value does not have is null instead of calling a function of the same name.

## Breaking Changes (Twig compatibility)

Templates written for Twig now render the same output here:

- **Output is HTML escaped by default** (autoescape), as in Twig: `{{ var }}` prints `&lt;b&gt;` for `<b>`. Literals printed directly (`{{ '<br>' }}`) are not escaped, nor is the literal branch of `?:`, `?:` without then, or `??` that gives the value (`{{ flag ? '<br>' : var }}`). `trim` keeps a safe string safe unless given other characters. Use `|raw`, a `twig.SafeString` value, `{% autoescape false %}...{% endautoescape %}` (or `{% autoescape 'js' %}` for another strategy), or `engine.SetAutoescape(false)` for the old behavior. `{% set x %}...{% endset %}` captures and `raw` output are not escaped again. As Twig's `is_safe`, `escape` output is safe only for its own strategy (`{% autoescape 'js' %}{{ x|e }}` is js-escaped again; `html_attr` output is also safe for `html_attr_relaxed` and `html`, and `html_attr_relaxed` output for `html`), and `nl2br` and `spaceless` output only for html. `nl2br` and `spaceless` escape their input first unless it is safe or a literal, with any strategy, even with autoescape off. The `{% apply %}` result is escaped like a print unless its last filter is safe (`{% apply upper %}<b>{% endapply %}` gives `&lt;B&gt;`; use `|raw`).
- The first newline after a tag (`%}`) or a comment (`#}`) is removed, as in Twig and PHP, so a tag alone on its line leaves no blank line; `}}` keeps it. `{#- c -#}` trims whitespace as `{%- -%}` does.
- An included template (`{% include %}`, `include()`) no longer sees the blocks of the template including it, as in Twig: an included template extending the same base renders the base's blocks, not the includer's overrides, and `block('x')` in it is its own block.
- A block defined twice, a second `extends` and an `extends` that is not a top-level tag (inside a block, a macro, `if` or `for`) are parse errors, as in Twig. `extends` inside a block overflowed the stack; inside `if` it applied only when the condition held, where Twig always applies it: use `{% extends cond ? 'a.twig' : 'b.twig' %}`.
- A template that extends another (and the body of an `embed`) may have only blank text, comments and tags that output nothing (`set`, `do`, `import`, `macro`, ...) outside its blocks, as in Twig: text, `{{ ... }}`, `include`, `embed` or `apply` there is a parse error (it was ignored, or rendered without a word). A block under an `if`, `for`, `with` or `autoescape` tag there is a parse error too, as in Twig: the block is defined whatever the tag. Move such content into a block, and an HTML comment into a `{# ... #}` one.
- `{{ true }}` prints `1` and `{{ false }}` prints nothing (was `true` / `false`), also in `~` concatenation and in filters (`join`, `upper`, ...).
- A sequence or hash converted to a string is `Array`, as in PHP: `{{ [1, 2] }}`, `'a' ~ [1]` and a nested list in `join` (was Go's `[1 2]`).
- Sequences and hashes compare as in PHP 8 (`==`, `<`, `<=>`, `in`, `sort`): equal with the same keys and equal items, the one with fewer items is smaller, else item by item, and an array is greater than a scalar.
- `0.0`, `"0"` and zero values of every integer type are false in conditions.
- `for` loops restore the loop variable, the key variable and `loop` afterwards (they leaked into the template); maps are iterated in key order. A variable first set inside a loop is undefined after it, as in Twig; one set before the loop keeps the value the loop gave it.
- The template of `from` is an expression, as in Twig: `{% from tpl import m %}` loads the template the variable `tpl` names (it loaded a template named `tpl`), and `{% from 'a' ~ b import m %}` works.
- `include ... with {...}` no longer leaks its variables into the including template.
- `capitalize` upper cases only the first character of the string and lower cases the rest (`'hello WORLD'|capitalize` is `Hello world`, was `Hello World`); use `title` for every word. `title` keeps the original whitespace and, as PHP's `mb_convert_case`, starts a word after any character that is not a letter, except an apostrophe, period or colon (`mc-donald o'neil a1b` is `Mc-Donald O'neil A1B`), with its full case mapping (`ßig ﬁne ΟΔΟΣ` is `Ssig Fine Οδος`).
- `nl2br` inserts `<br />` before each newline and keeps the newline (was: replaced it with `<br>`).
- `url_encode` encodes a space as `%20` (was `+`), as PHP's `rawurlencode`; a map is encoded as a query string.
- `split` with a multi-character delimiter splits on the whole delimiter (`'a, b'|split(', ')`), not on each of its characters.
- `default` and the `empty` test no longer treat `0` as empty.
- `join` without an argument joins with an empty string (was a space).
- `**` binds tighter than a unary minus or plus, as in Twig: `-1 ** 0` is `-1` and `-a ** 2` is `-(a ** 2)` (both were `(-1) ** 0` and `(-a) ** 2`); write `(-a) ** 2` for those. `? :` written with spaces is the `?:` operator.
- `?:` binds tighter than `? :` and `=`, as in Twig: `1 ?: 0 ? 'a' : 'b'` is `(1 ?: 0) ? 'a' : 'b'`, which is `a` (it was `1 ?: (0 ? 'a' : 'b')`, which is `1`).
- Arithmetic takes strings as PHP 8: one that starts with a number is that number (`'5a' + 2` is `7`; `+` concatenated, `'5a2'`, and `-`, `*` were errors), and any other string is an error (`'ab' + 1` was `ab1`; use `~`). `+` of two arrays is their union, as PHP (`{a: 1} + {a: 2, b: 3}` is `{a: 1, b: 3}`; it was an error).
- A string is not iterable, as in Twig: `'ab' is iterable` is false, and `for` over a string renders its `else` (it went over the characters; use `'ab'|split('')` for them). `in` still finds a substring.
- A hash literal keeps the order its keys are written in, as in Twig: `{b: 2, a: 1}|keys` is `b, a` (was `a, b`), and so are `dump` (`twig.Hash{"b":2, "a":1}`), `for`, `join`, `json_encode`, `url_encode`, `first`, `last` and `slice`. Go maps given to a template still go in key order. `in` looks for a value of a hash or of a Go map, as Twig (`'b' in {b: 2}` is false; look for a key with `m.b is defined` or `'b' in m|keys`). Custom filters, functions, tests and Go methods still receive a hash as a `map[string]interface{}`. A hash literal renders faster, with fewer allocations.
- The filters that build arrays keep keys and order as PHP's array functions do. `sort` is `asort` (`uasort` with an arrow function): items keep their keys, so `{b: 2, a: 1}|sort` is `{a: 1, b: 2}` (was an error) and `[3, 1, 2]|sort` has the keys `1, 2, 0` (`for k, v in`, `json_encode` gives `{"1":1,"2":2,"0":3}`). `reverse` is `array_reverse` with its `preserve_keys` argument (a hash was an error). `merge` is `array_merge`: a string key keeps its first place and takes the last value, integer keys are numbered again, and a list merges with a hash (`[1]|merge({a: 2})` lost `a`). `filter` keeps the keys of a list too (`[1, 5]|filter(v => v > 1)` is `{1: 5}`), and `map` and `filter` keep a hash's order; `column` with an index and `batch` keep their order and keys (the second row of `[1, 2, 3]|batch(2)` is `{2: 3}`). `slice` is `array_slice` with its `preserve_keys` argument (it was ignored): integer keys of a hash are numbered again unless it is true (`[3, 1, 2]|sort|slice(0, 2)` is the list `[1, 2]`, was `{1: 1, 2: 2}`). A result whose keys are `0, 1, 2...` in order is a list. Custom filters, functions, tests and Go methods get a hash whose keys are all integers, such as a sorted or filtered list, as a `[]interface{}` of its values in order, as before; any other hash, an empty one included, as a `map[string]interface{}`.
- `json_encode` encodes as PHP's `json_encode`: `/` is `\/` and characters other than ASCII are `\uXXXX`, `<`, `>` and `&` are no longer escaped; the flags (`64` unescaped slashes, `128` pretty print with 4 spaces, `256` unescaped unicode, `1`/`2`/`4`/`8` hex tag/amp/apos/quot) work as in PHP (any flag used to pretty print), and an empty hash is `[]`, a hash keyed `0, 1, 2...` in order a list (`{0: 'a', 1: 'b'}` is `["a","b"]`). Floats are written as PHP writes them, with an exponent below 1e-4 or from 1e17 (`1.0e+20`, `1.5e-5`).
- `sort`, `max` and `min` compare items as PHP 8 (as `<` does): numeric strings as numbers, so `[3, '1', 2, '10']|sort` is `1, 2, 3, 10` (was `1, 10, 2, 3`); `max('a', 'b')` and `max({a: 3, b: 5})` work (they were errors) and give the item itself.
- `merge` of a value or with an argument that is not a sequence or mapping (a string, a number, `null`) is an error, as in Twig (it returned the value or appended the argument).
- `date` without a format uses Twig's default `F j, Y H:i` (was `Y-m-d H:i:s`). A date string it cannot parse is an error (it printed the current time); `0` is the Unix epoch, not the current time. Date strings and timestamps are in the local timezone (strings were parsed as UTC).
- Floats print as PHP does, with 14 significant digits: `0.1 + 0.2` is `0.3` (was `0.30000000000000004`), `1 / 3` is `0.33333333333333`, `1e20` is `1.0E+20` and `0.00001` is `1.0E-5`.
- A macro sees only its arguments, the globals and the `import`/`from` imports of the template that defines it, as in Twig; it no longer sees the variables of the template that calls it (pass them as arguments).
- Variables set in a block (and in a block `parent()` renders) end with it, as in Twig: `{% block x %}{% set q = 1 %}{% endblock %}{{ q ?? 'n' }}` prints `n` (was `1`), and a variable the block changes gets its earlier value back.
- In a sandbox, tags are checked against the policy's `AllowedTags`, as in Twig (they were never checked): every tag of a template rendered in the sandbox, and of the templates it includes, extends, imports or uses, even one that does not run. Allow the tags your sandboxed templates use (`include`, `import`, `macro`, `block`, ...): `NewDefaultSecurityPolicy` allows only `if`, `else`, `elseif`, `for`, `set` and `verbatim`, so `apply`, `with`, `do`, `autoescape`, `spaceless` and the rest, which worked before, must now be added. A macro call and `parent()` are no longer checked as functions; the `import`, `from` and `macro` tags allow macros, as in Twig.
- The `escape` (`e`) filter's `html` strategy escapes as PHP's `htmlspecialchars`, the same as autoescaping: `"` is `&quot;` and `'` is `&#039;` (were `&#34;` and `&#39;`). The `js` strategy writes `\/`, `\\`, `\n`, `\r`, `\t`, `\b` and `\f` (were `/` and the like); `html_attr` writes characters other than ASCII with at least four hex digits (`&#x00E9;`) and control characters as `&#xFFFD;`; the `js`, `css` and `html_attr` strategies refuse invalid UTF-8. The new `html_attr_relaxed` strategy also leaves `:`, `@`, `[` and `]` as they are.
- `matches` takes a PHP preg pattern: any delimiter (`#a#`, `{a}`), the `i`, `m`, `s`, `U`, `u` and `D` modifiers (`m` and `s` were ignored, `/ai/` was read as `/a/i`), and `\\` stays a backslash; `$` also matches before a final newline unless `D` (`"12\n" matches '/^\d+$/'` is true, as in PHP); a pattern without delimiters or with an unknown modifier is an error, as in Twig.
- `true`, `false`, `none` and `null`, in any case, cannot be assigned, as in Twig: as a `set` or `for` variable, an `import` or `from` name, a macro parameter or an arrow function parameter they are the error `you cannot assign a value to "true"` (`{% set true = 1 %}` shadowed the literal).
- `include ... with` takes an expression, as in Twig, so the forms Twig does not have, `with a = 1, b = 2` and `{a = 1}`, are syntax errors. `NewIncludeNode` and `GetIncludeNode` take the variables as one expression `Node`, not a `map[string]Node`.
- `{% verbatim %}` and `{% endverbatim %}` keep the newline that follows them, as Twig's lexer does; they removed it like other block tags.
- `starts with` and `ends with` are false unless both sides are strings, as in Twig: `12 starts with '1'` and `1 ends with true` were true. A `twig.SafeString` (as Twig's `Markup`) or a `{% set %}...{% endset %}` capture is not a string here.
- `random()` works as Twig's: `random(n)` is from 0 through `n` (was through `n - 1`, and `random(0)` was an error), `random(3, 3)` is 3 (was an error), `random(null, max)` is from 0 through `max`; a sequence, mapping or string gives one of its items or characters (they were errors), and an empty sequence is an error.
- `{% guard %}` is decided when the template is parsed, as in Twig: a function, filter or test added to the engine after the template is loaded does not count. The branch not taken is dropped with its blocks and macros, so `block('b') is defined` is false for a block in it, and a block of the same name in the other branch is not defined twice. The sandbox does not check the tags of the branch not taken, and it may use an unknown two-word test (`is no such('b')`).
- Tests may have two-word names, as in Twig: a name after the test name is its second word when that two-word test exists (`'a' is multi word`), and the name is the two words with a space, so `same_as` and `divisible_by` are now registered as `same as` and `divisible by`, and `AddTest("multi word", ...)` adds a test used as `is multi word`.
- A method call on a value that does not have the method (`user.missing()`, `null.m()`, `hash.m()`) is null, as in Twig; it called a function of that name (`x.range(1, 3)` was `range(1, 3)`) or failed with `function 'm' not found`.
- A template's `\r\n` and `\r` are read as `\n` in its text, `verbatim` and string literals, as in Twig, so a template saved with Windows line endings prints `\n` (it printed `\r\n`). `source()` still returns the file as it is.
- `cycle(values, position)` is Twig's: the values must be a non-empty array (`cycle('a', 1)` and `cycle([], 1)` are errors; they gave `a` and empty), and the item is the one whose key is `position % count`, so `cycle(['a', 'b'], -1)` and `cycle({a: 1, b: 2}, 1)` are null (a negative position wrapped, and a hash was printed whole).
- A Go method that takes arguments, read as an attribute without them (`user.greet` for `Greet(s string)`), is the error `method expects 1 arguments, got 0`, as Twig's `ArgumentCountError`; it was null. `user.greet is defined` is true, and `is defined` no longer calls the method, as in Twig.
- A hash literal's key is a name, a quoted string, a number or an expression in parentheses, as in Twig: `{1 + 1: 2}`, `{'a' ~ 'b': 1}` and `{-1: 2}` are syntax errors (they were accepted); write `{(1 + 1): 2}`.
- `null` (or an undefined variable) given to `sort`, `batch`, `column`, `filter`, `map`, `reduce`, `find`, `has some` or `has every` is an error, as Twig's `expects a sequence or a mapping`; they gave an empty result (`reduce` its initial value). Write `(items ?? [])|sort` for a value that may be null.
- `raw`, `escape`, `nl2br` and `spaceless` make a value safe only where it is printed, as in Twig: `{% set s = name|raw %}{{ s }}` is escaped (it was printed raw), and so is a raw value passed in a hash, a list, a macro or an include argument; `{% set s = name|e %}{{ s }}` is escaped twice. `{{ name|raw }}`, `{{ c ? name|raw }}` and a `{% set %}...{% endset %}` capture stay safe.

## Bug Fixes

- `SetStrictVars(true)` works, as Twig's `strict_variables` (it was ignored): an undefined variable, a missing attribute, key or method, and an attribute or method of null or of a scalar are errors (`variable "nope" does not exist`, `impossible to access an attribute ("a") on a null variable`, `key "x" for sequence/mapping with keys "a, b" does not exist`, ...). `is defined`, `??` and `default` on a variable or an attribute chain do not fail, nor does `?.`.
- A variadic Go method can be called, as PHP's `...$s`: `obj.count` and `obj.count('a', 'b')` for `Count(s ...string)` pass the extra arguments (any variadic method was the error `method expects N arguments`).
- `attribute(obj, name)` is `obj.name`, as in Twig: with strict variables a missing attribute is an error, and `attribute(nope, 'a') ?? 'd'` is `d` (it failed with `variable "nope" does not exist`).
- A Go map whose key is not a string finds a key as PHP: `m.a` and `m.2` on a `map[interface{}]interface{}`, `m.1` and `m['1']` on a `map[int]string` (all were empty), and `is defined` sees them.
- With strict variables, the key of an item or attribute is not lenient under `??`, `default` and `is defined`, as in Twig: `v[nope] ?? 'd'` and `v[nope] is defined` are errors (they were `d` and false).
- An `import` in a `for` loop's body is the template's, as in Twig: its variable stays after the loop.
- A block defined in a child's `{% set x %}...{% endset %}` capture is a block of the template, as in Twig (it was ignored). `block('x', 'template')` renders the block with the template's inheritance chain: `parent()` and `block()` in it work (`parent()` was an error). It and `block('x', 'template') is defined` also find a block the template inherits from the templates it extends (it was not defined). `block('x', 'missing') is defined` with a missing template is an error, as in Twig (it was false). `block('missing') ?? 'd'` is `d`, as in Twig (it was an error).
- A hash's key from a bool or a float is PHP's: `h[true]` is `h[1]`, `h[false]` is `h[0]` and `h[1.9]` is `h[1]` (they were empty), and `h[1.9] is defined` tests `h[1]`; so is a hash literal's constant key: `{(false): 'b', (2.5): 'c'}` has the keys `0` and `2` (they were `''` and `2.5`), while a computed key is cast to a string, as in Twig.
- `range` and `..` with a fraction give floats, as PHP: `range(1, 2, 0.5)` is `1, 1.5, 2` (the step was truncated to 0, an error).
- `format`: `%e` writes the exponent as PHP (`1.2e+3`, was `1.2e+03`), and `%x`, `%o`, `%b` and `%u` print negative numbers as unsigned 64-bit, as PHP's `sprintf`. `%g` has PHP's precision of 6 and exponent (`1.23457e+6`, `1.0e+25`; was `1.234567e+06`, `1e+25`). Numeric directives take a string's leading number (`'%d'|format(' 7')` is `7`, `'12.7abc'` is `12`; both were `0`). Without arguments `format` still formats, as Twig: `'100%%'|format` is `100%` and `'%s'|format` is an error (both were returned unchanged). Padding is PHP's: with `0` the sign comes first (`"%'05d"|format(-5)` is `-0005`, was `000-5`), `%d` and `%u` aligned left pad with spaces, `%c` has no width, a space is a padding character (`'% d'|format(5)` is `5`, was ` 5`) and `+` signs only `%d`, `%e`, `%f` and `%g`.
- `spaceless` also trims the whole string, as Twig (`' x '|spaceless` is `x`).
- `trim` without arguments trims PHP's characters (space, `\t`, `\n`, `\r`, `\0`, `\v`): `\0` is trimmed, and `\f` and Unicode spaces such as a no-break space are kept (it trimmed Go's `unicode.IsSpace`).
- `upper`, `lower` and `capitalize` case as PHP's `mb_strtoupper` and `mb_strtolower`: `'straße'|upper` is `STRASSE` and `'ﬁ'|upper` is `FI` (they were kept), `'İ'|lower` is `i̇`, and a `Σ` ending a word lowers to `ς` (`'ΟΔΟΣ'|lower` is `οδος`, was `οδοσ`).
- A missing item of a sequence is null, as in Twig: `items[10]` and `items[-1]` were an error, even in `items[10] ?? 'x'` and `items[10] is defined`, and `items['a']` was `items[0]`.
- `items[0] is defined` is true when the item exists with a null value, as in Twig; it was false.
- `is true` tests whether a value is true in a condition, as Twig's: `1 is true` and `'a' is true` are true (it was `same as(true)`). Twig has no `false` test, and it is gone: `x is false` is an error; use `not x`. A `'0'` returned by an arrow function of `filter`, `has some` or `has every`, or given as a `preserve_keys` argument, is false, as in PHP (it was true).
- `x.attr is defined` is false when `x` has no such attribute, as in Twig: a struct without the field or method, a typed Go map (`map[string]int`) without the key, a number or a string (`n.x`, `'abc'.length`). It was always true for these.
- `is defined` tests a name, an attribute, an item, a function call, a literal or an array, as in Twig: on a filter, an operator, a ternary, `??` or an interpolated string it is a syntax error, `The "defined" test only works with simple variables` (it was true). `null is defined` is true, as in Twig (it was false).
- The left side of `??` is tested with `is defined`, as in Twig: `x|upper ?? 'd'`, `(a ~ b) ?? 'd'` and `(a ?? b) ?? c` are the same syntax error (they rendered). `a ?? b ?? c` and `'a' ~ nope ?? 'x'` (`??` binds tighter) work.
- An end tag without its opening one, such as `a{% endif %}b` or a second `{% endblock %}`, is a syntax error, as in Twig: `unexpected "endif" tag`. The template ended silently there, so the rest of it was dropped.
- `{% flush %}`, `{% deprecated %}` and `{% types %}` parse their arguments as in Twig: `{% flush 1 %}`, `{% deprecated 'x' package 'y' %}` (the option is `package='y'`) and `{% types {x: 1} %}` are syntax errors, which skipped what followed the tag name. The message of `deprecated` is evaluated, as in Twig.
- A core filter or function called without a required argument is a syntax error, as in Twig: `Value for argument "delimiter" is required for filter "split"`. This covers `split`, `replace`, `slice`, `batch`, `column`, `date_modify`, `map`, `filter`, `find`, `reduce`, `range`, `cycle`, `constant`, `attribute`, `include`, `block`, `source`, `template_from_string`, `max` and `min`. These calls used to render; `range(3)` was `0, 1, 2, 3`, and Twig needs `range(0, 3)`. A lone argument of `max` or `min` must be an array or hash, as PHP's: `max(1)` is an error, it gave `1`.
- `same as` panicked on sequences and mappings; it now compares them as PHP's `===`.
- Cached templates rendered empty output from their second render on.
- Concurrent renders raced on the engine's current template and on `FileSystemLoader`'s path cache.
- `FileSystemLoader` rejects names that resolve outside its paths (`../secret`).
- In a sandboxed include, every filter of a chain is checked against the policy, not only the last one, and so is the body of a macro it calls (it could use any filter or function) and a template it includes with `only`.
- Templates registered with `RegisterString` are kept when the cache is disabled (development mode).
- String literals take Twig's escapes `\xHH`, octal `\NNN`, `\f` and `\v` (`"\x41"` printed `x41`).
- `CompiledLoader.LoadAll` found no files (it compared the `.twig.compiled` extension with `filepath.Ext`).
- `Buffer.WriteFloat` (and `WriteValue` of a float) writes what `strconv.FormatFloat` gives, without allocating: it cleared what the buffer held when rounding carried (`0.999` to 2 places), dropped digits of whole numbers past 6 digits (`1234567` was `234567`), padded `0.1` to `0.10` and rounded `0.125` up.
- `date` formats with PHP `date()` codes correctly (`D, d M Y` printed garbage); supports `S`, `N`, `t`, `L`, `U`, `B` (Swatch time), `p`, `x`, `X`, escaped characters and more; `e` is the timezone's IANA name (or `+02:00` for a fixed offset), not Go's `Local`. The `date` filter honors its timezone argument (a name, or `false` to keep the date's own), as the `date()` function does, and both parse `2020-03-04 10:00` and `2020-03-04T10:00:00`. A date past its range overflows as in PHP: `'2020-02-30'|date('Y-m-d')` is `2020-03-01` (it was an error), as are a month or day of `0`, an hour of `24` and a second of `60`; a month of `13` or a day of `32` is still an error. Unpadded fields (`2020-1-5 9:05`, `1/5/2020`) and fractional seconds (`10:00:00.5`) parse, and the `u` and `v` formats print the microseconds and milliseconds (they were always zeros). A timezone abbreviation after a date is read in any case as PHP's fixed offset (`'2020-07-01 10:00 pst'` is `-08:00`, `CET` is always `+01:00`); `utc`, `gmt`, `Z`, `CEST`, `PST` and others were errors.
- `trim` side argument, `join` last delimiter, `split('', n)`, `slice` without a length, numeric `sort`, `replace({...})`, `range(3, 1)` and `range('a', 'e')`, `max([...])`/`min([...])`, `merge` of different element types (panicked), and `escape` strategies `url`, `js`, `css`, `html_attr`.
- `replace` ignores an empty search, as PHP's `strtr`: `'abc'|replace({'': 'x'})` is `abc` (was `xaxbxcx`).
- `striptags` keeps the tags its argument allows (`striptags('<br><p>')`), as PHP's `strip_tags`; it stripped every tag.
- `url_encode` of a sequence or of nested values builds the query string as PHP's `http_build_query` (`{b: [1, 2]}` is `b%5B0%5D=1&b%5B1%5D=2`, `true`/`false` are `1`/`0`, `null` is left out); `reverse` of a number reverses its digits (it was an error).
- `split` with a negative limit leaves out the last parts, and a limit of `0` is `1`, as PHP's `explode`; `length` of a number is that of its string (`123|length` is `3`; it was an error), and so are `first`, `last` and `slice` (`12345|slice(1, 2)` is `23`). `''|split('')` is `['']`, as Twig (was `[]`).
- `<`, `>`, `<=`, `>=` and `<=>` compare as PHP 8: strings that are not numeric compare as strings (`'b' > 'a'` and `1 < 'a'` were errors), a boolean or `null` compares as a boolean (`null < -1`); `==` compares a boolean with anything as a boolean (`[] == false` is true).
- Numeric strings are PHP 8's in comparisons and arithmetic: whitespace around the number is allowed (`' 1' == 1`), and `'inf'`, `'nan'`, hex (`'0x1A'`) and `'1_0'` are not numbers.
- `abs` is PHP's `abs`: a non-numeric string (`'12abc'`, `''`), a list or a hash is an error (was: returned as is); `null` is `0`. `round` casts its value as PHP's `(float)` (`'12abc'|round` is `12`, `'abc'|round` is `0`; was: returned as is), and a method other than `common`, `ceil` or `floor` is an error (was: `ceiling` was ceil, any other was common, and case was ignored).
- `number_format` and `round` round halves away from zero, as PHP: `1234.5|number_format` is `1,235` (was `1,234`), `2.675|round(2)` and `0.285|round(2)` are `2.68` and `0.29`; `number_format` never prints `-0`.
- A float's negative zero prints `-0`, as PHP: `{{ -0.0 }}` and `{{ -0.4|round }}` (that is `-(0.4|round)`) were `0`; `{{ -0 }}` is still `0`. `round` returns a float, as Twig: `(2.5|round) is same as(3)` is false, and a custom filter or function gets its result as a `float64` (was an `int` without a precision).
- `number_format` casts its value to float as Twig: `'1,234'` is `1`, `' 12.5abc'` is `12.5`, `'abc'` and `null` are `0`; they were printed unchanged.
- `length`, `first`, `last`, `slice` and `reverse` count characters, not bytes.
- `first`, `last` and `slice` of a hash take its entries in key order, as a `for` loop iterates them (`first` returned a random value; `last` and `slice` were errors).
- Attributes of Go values work the Twig way: `user.name` reads the field `Name` or the methods `Name()`, `GetName()`, `IsName()`, `HasName()`; embedded fields, typed maps (`map[string]string`), `items.0`, `obj['attr']` and method calls with arguments (`obj.method(1, 'a')`) are supported.
- No panic on a null key into a typed map (`intMap[missing]`) nor on `in` over a list of more than 50 maps.
- `matches` accepts Go regexp classes such as `[\d]` and caches compiled patterns.
- `parent()` works at any depth of inheritance (a middle template's `parent()` failed), in loops and filters (`parent()|upper`), and sees the block's variables; an empty block override renders empty instead of the parent's content. Rendering a child template is about twice as fast, with 12 → 4 allocations.
- New operators: `??`, `**`, `//`, `..` and `?:`.
- A macro call used as a value (`[_self.m(1)]|join`, `_self.m(1) == '...'`, in a filter argument) is its output, marked safe; it printed a function pointer.
- `null` is 0 in arithmetic and comparisons (`null + 1` was an error), so `reduce` works without an initial value. `null == 0`, `null == ''` and `null == []` are true, as in PHP 8.
- A filter that returns null gives null, not an empty string: `x|default(null) is null` and `[]|first is null` is true.
- `{% import _self as f %}` and `{% from _self import m %}` work, also before the macros' definitions (`template not found: ''`).
- `import` and `from` take the macros of a template without rendering it, as Twig: an error in its body or a missing parent no longer fails the import, and importing is about 5 times faster.
- Arithmetic on integers gives an integer, as in PHP: `9007199254740993 + 0` no longer loses precision and `(10 / 2) is same as(5)`; a result that overflows, or a division that is not exact, is a float. `%` truncates its operands to integers (`7.5 % 2` is `1`, was `1.5`). Integer expressions no longer allocate (`i % 2` in a loop).
- `{% apply %}` takes a filter chain with arguments (`{% apply lower|replace({'a': 'b'}) %}`); it took a single filter without arguments.
- `include ... with` takes any expression, as in Twig: `with vars`, `with {a: 1}|merge(vars)` and `with {(key): 1}` were syntax errors. `include`, `with` and `embed` take a sequence as well as a mapping, as in Twig (`{% with [] %}` was an error); a value that is neither, `null` included, is the error `variables passed to ... must be a mapping`.
- `}}` closing a hash inside `{{ }}` no longer ends the tag: `{{ {a: {b: 1}}|length }}` and `{{ include('x', {v: {w: 1}}) }}` parse.
- In a child template, top-level `import`, `from`, `set` and `macro` tags run before the parent renders, so its blocks see them; `_self` and relative paths in its blocks are the child's, not the parent's.
- `_self` and relative paths in a macro are those of the template that defines it: an imported macro calling `_self.other()` failed with `function 'other' not found`.
- Calling a macro a template does not define (`macros.unknown()`, `_self.unknown()`, `{% from 'a.twig' import unknown %}`) is the error `macro "unknown" is not defined in template "a.twig"`, as in Twig; it was `function 'unknown' not found`, and `_self` was named `_self`.
- `_self.name is defined` tells whether the template defines the macro, as in Twig; it was true for any name.
- The macros of a template include those of the templates it extends, as in Twig: `import`, `from` and `_self` find them. A `from` naming a macro the template does not define fails only when it is called (`m is defined` is false); it failed at the `from`. `m is defined` is true for a macro imported with `from`. A template's imports are its own: a block a parent renders sees the imports of the template that defines it, and a `from` inside a block ends with the block.
- A name may hold non-ASCII characters, as in Twig (any byte from 0x7f): `{% set café = 1 %}`, `{% block § %}`, a macro, filter or function named `§`; they were a syntax error.
- A macro defined inside another tag (`if`, `for`, `guard`, a block) is a macro of the template, as in Twig, even where that tag does not render: `_self`, `import` and `from` did not find it. A name defined twice is the last definition.
- A variable or macro argument named like a macro (`{% macro input(label) %}{{ label }}` next to a macro `label`) is the variable; it printed the macro.
- A filter chain evaluates in Twig's order: the value first, then each filter's arguments from the innermost filter out (`f()|a(g())|b(h())` calls `f`, `g`, `h`); it evaluated the outermost filter's arguments first and the value last. A filter expression allocates no chain slice any more (`BenchmarkFilterChainDepth10`: 752 B, 27 allocations to 336 B, 26).
- `format` follows PHP's `sprintf`: `'%s-%s'|format(1, 2)` is `1-2` (printed `%!s(int=1)`), `%d` converts strings, booleans print as `1`/empty, positional (`%2$s`) and custom padding (`%'*5d`) directives work, too few arguments is an error.
- `attribute(obj, name, arguments)` reads a key or property when `obj` has no such method, as in Twig: `attribute(hash, 'a', [])` is `hash.a` (it was empty). Its named arguments are `variable`, `attribute` and `arguments`, as in Twig (`object=` was accepted, now a syntax error).

## New Features

- `attribute(object, name[, arguments])` function reads an attribute or calls a method by a dynamic name.
- `include(template, variables, with_context, ignore_missing, sandboxed)` and `block(name[, template])` functions, as in Twig (`include()` used to report an error); `block('name') is defined` tells whether a block exists.
- `include_only(template, variables, ignore_missing)` function, as in Twig: `include()` without the current context. `{% guard function %}` finds it, `source` and `template_from_string` (it took their else branch).
- `extends`, `include`, `embed` and `include()` take a list of templates (`{% include ['custom.twig', 'default.twig'] %}`): the first that exists is used.
- `constant(name)` function and `is constant(name)` test, as in Twig, for the PHP constants a template needs: the `json_encode` flags (`JSON_PRETTY_PRINT`, `JSON_UNESCAPED_SLASHES`, `JSON_UNESCAPED_UNICODE`, `JSON_HEX_TAG`, `JSON_HEX_AMP`, `JSON_HEX_APOS`, `JSON_HEX_QUOT`, combined with `b-or`), the `DATE_*` formats (`date(constant('DATE_ATOM'))`), `PHP_EOL`, `PHP_INT_MAX`, `PHP_INT_MIN`, `PHP_INT_SIZE`, `PHP_FLOAT_EPSILON`, `PHP_FLOAT_MAX`, `PHP_FLOAT_MIN`, `PHP_FLOAT_DIG`, `M_PI` and `M_E`. Another name is an undefined constant, an error, and `constant(name) is defined` is false for it, as Twig's `defined()`, and `constant(name) ?? 'd'` is `d`; and class constants (`constant('NAME', object)`) are not supported (both were always an error).
- `join` of a hash joins its values, in key order.
- `batch(size, fill, preserve_keys)` and `column(name, index)` filters, as in Twig.
- `convert_encoding(to, from)` filter, as in Twig, for UTF-8 (`utf8`), ISO-8859-1 (`latin1`) and ASCII (`US-ASCII`) only. Another charset (`Windows-1252`, `UTF-16`, a `//TRANSLIT` or `//IGNORE` suffix) is a runtime error: `convert_encoding: unsupported charset "Windows-1252"`. An invalid string or a character the target charset lacks gives an empty string, as Twig's iconv does.
- `date_modify` filter, and relative dates in `date` and `date()` (`'+1 day'`, `'-2 weeks 3 hours'`, `'1 month ago'`, `'tomorrow'`, `'noon'`, `'2020-01-31 +1 day'`, `'next monday'`, `'last friday'`, `'next month'`, `'last day of next month'`): PHP's common relative formats. `date` also parses `'@1600000000'`, a date followed by a UTC offset or a timezone name (`'2020-01-01 10:00 +0200'`, `'... Europe/Paris'`), `'2020/01/02'`, month names (`'1 Feb 2020'`, `'Feb 1, 2020'`, `'10 September 2000'`) and `'2020-01-02 3pm'`, as PHP (they were an error).
- Tags: `{% use 'blocks.twig' [with a as b] %}` (horizontal reuse: the template takes the other's blocks; its own ones override them and reach them with `parent()`; as in Twig, `with a` without an alias leaves `a` out), `{% embed %}`, `{% with %}`, the short block form `{% block title page_title|title %}`, `{% guard function|filter|test name %}...{% else %}...{% endguard %}`, `{% set %}` with several names (`set a, b = 1, 2`) and the block form (`{% set x %}...{% endset %}`), `{% sandbox %}...{% endsandbox %}` (deprecated in Twig: the `include` tags in it, the only tags it may hold, render sandboxed; `embed` is not allowed in it here); `{% flush %}`, `{% deprecated %}` and `{% types %}` are accepted and render nothing.
- The `~` whitespace modifier (`{{~ x ~}}`, `{%~ if a ~%}`, `{#~ c ~#}`) trims spaces and tabs around a tag but not newlines.
- String interpolation: `"Hello #{name}!"`.
- Arrow functions with the `map`, `filter`, `reduce` and `find` filters, `sort` with a comparator (`sort((a, b) => b <=> a)`), and `has some` / `has every` (`users has some u => u.admin`).
- Operators `xor`, `<=>`, `b-and`, `b-or`, `b-xor`, and the spread operator in arrays and hashes (`[1, ...items]`, `{...defaults, a: 1}`) and in call arguments (`max(...items)`, `_self.m(...varargs)`; a hash gives a macro named arguments).
- Named arguments, `name=value` or `name: value`, for macros and the core filters and functions (`range(low=1, high=3)`, `join(and=' and ')`, `forms.input(name='x')`); a skipped parameter gets its default value. As in Twig, the name of a core filter's or function's argument ignores case and underscores (`reverse(preserveKeys=true)` is `reverse(preserve_keys=true)`). A macro's extra positional arguments are in `varargs`, and so are its unknown named ones, under their names (`_self.m(1, 2, b=3)` on `m(a)` has `varargs` `{0: 2, b: 3}`; it was an error).
- An explicit variadic macro argument, `{% macro tag(name, ...attrs) %}`, takes the extra positional and named arguments instead of `varargs`; a macro's parameter list may end with a comma. A parameter defined twice or named `varargs` is an error, as in Twig.
- Tests `sequence`, `mapping` (a hash, a map or a struct) and `true`. As Twig's `array_is_list`, a hash keyed `0, 1, 2...` in order or an empty one (`{}`, an empty Go map) is a sequence, not a mapping.
- `divisible by` and `same as` take their argument without parentheses: `{{ 6 is divisible by 3 }}`, `{{ x is same as -12 }}`, as in Twig.
- Operators `===` and `!==`, as `same as` and `not same as`.
- The null-safe operator `?.`, as in Twig 3.23: `user?.address.city` is null when `user` is, and the rest of the attribute chain (`.x`, `[i]`, `.m()`) is not evaluated; a filter after the chain gets the null (`user?.name|default('guest')`).
- Dynamic attributes: `user.(key)`, `macros.(name)(args)`, `macros.(name) is defined`, as in Twig.
- `_context` (the current variables and globals as a hash: `{{ include('x', _context) }}`, `_context[name]`) and `_charset` (`UTF-8`), as in Twig.
- Inline comments in expressions: `#` to the end of the line (`{{ 1 # one⏎ + 2 }}`), as in Twig 3.15.
- `source(name, ignore_missing = false)` returns a template's source unescaped, as in Twig.
- `template_from_string(template, name = null)` parses a template from a string, for `include`, `extends`, `embed`, `import`, `from` and `block()`, as Twig's StringLoaderExtension.
- `{{ _self }}` is the name of the current template, as in Twig.
- Filters `shuffle` and `invoke` (`f|invoke(1, 2)` calls an arrow function), as in Twig; `keys` of a sequence gives its indexes, and of a number, string or object that is not a map an empty list (was an error), as Twig.
- `loop.parent` in a for loop is the context the loop started in: `{{ loop.parent.loop.index }}` in a nested loop, as in Twig.
- Hash shorthand `{a, b}` for `{a: a, b: b}`, as in Twig 3.
- Assignment as an expression and destructuring, as in Twig 3.23: `{{ (y = 3) + 1 }}` assigns `y` and prints `4`; `{% do [a, , b] = items %}` assigns the items at positions 0 and 2 (a missing one is null); `{% do {p, q: r} = user %}` assigns `user.p` to `p` and `user.q` to `r`. `{% do x = 1 %}` is such an expression.
- `arr.1` and slices `x[1:2]`, `x[:2]`; number literals `1e3`, `1_000`.
- Dynamic filters, functions and tests, as in Twig: a `*` in the name given to `AddFilter`, `AddFunction`, `AddTest` or an extension matches any part of a name used in a template, and the callable gets the parts it matches before the template's arguments. A filter or test still gets the value first: `AddFilter("*_path", ...)` called as `'bar'|foo_path(1)` gets `'bar', "foo", 1`. `guard` finds them too. When two dynamic names match, the one added first wins; an extension adds its names in sorted order.

# Twig v1.0.3 Release Notes

## New Features

### Security Enhancement
- **Sandbox Mode**: Added comprehensive sandbox security system for templates
  - Implemented a `SecurityPolicy` interface to restrict allowed functions, filters, and tags
  - Added `DefaultSecurityPolicy` with safe defaults for common operations
  - Added `sandboxed` option to include tag for secure template inclusion
  - Added engine-level sandbox control methods: `EnableSandbox()` and `DisableSandbox()`

### Template Inheritance Enhancement
- **Parent Function**: Implemented `parent()` function for accessing parent block content
  - Allows child templates to extend rather than completely replace block content
  - Preserves proper inheritance chain for multi-level inheritance
  - Enhanced block context tracking for proper parent reference resolution

### Whitespace Control
- **Dash Modifiers**: Added support for whitespace control with dash modifiers (`-`)
  - Added support for `{{- ... }}` and `{{ ... -}}` to trim whitespace before/after output
  - Added support for `{%- ... %}` and `{% ... -%}` to trim whitespace before/after block tags
  - Preserves template readability while controlling output formatting

## Improvements
- **Code Organization**: Enhanced internal APIs for better maintainability
- **Documentation**: Updated README and wiki with new features
- **Code Quality**: Improved error handling and memory management
- **Performance**: Optimized context handling for sandboxed includes

## Comprehensive Testing
- Added tests for all new functionality:
  - Sandbox security policy tests
  - Sandbox context tests
  - Parent function in template inheritance
  - Whitespace control with dash modifiers

## Wiki Documentation
- Added wiki pages for new features:
  - Sandbox mode and security policy
  - Parent function and advanced template inheritance
  - Whitespace control with examples

---

# Twig v1.0.2 Release Notes

## New Features

### Added New Tags
- **Apply Tag**: Implement `{% apply filter %}...{% endapply %}` tag that applies filters to blocks of content
- **Verbatim Tag**: Added `{% verbatim %}...{% endverbatim %}` tag to output Twig syntax without processing it
- **Do Tag**: Implement `{% do %}` tag for performing expressions without outputting results

### Added New Filter
- **Spaceless Filter**: Added `spaceless` filter that removes whitespace between HTML tags

## Improvements
- **Path Resolution**: Fixed template path resolution for relative paths in templates
  - Properly resolves paths starting with "./" or "../" relative to the current template's directory
  - Enables templates in subdirectories to properly include/extend templates using relative paths
- **Code Organization**: Split parser functions into separate files for better maintainability
- **Documentation**: Updated README with new tags and filter documentation
- **Code Quality**: Cleaned up formatting and removed debug code

## Comprehensive Testing
- Added tests for all new functionality:
  - Verbatim tag tests
  - Apply tag tests
  - Spaceless filter tests
  - From tag tests
  - Relative path resolution tests

## Wiki Documentation
- Added comprehensive wiki pages for better documentation organization
