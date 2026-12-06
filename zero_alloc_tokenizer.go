package twig

import (
	"fmt"
	"strings"
	"sync"
)

const (
	// Common HTML/Twig strings to pre-cache
	maxCacheableLength = 64 // Only cache strings shorter than this to avoid memory bloat

	// Common HTML tags
	stringDiv   = "div"
	stringSpan  = "span"
	stringP     = "p"
	stringA     = "a"
	stringImg   = "img"
	stringHref  = "href"
	stringClass = "class"
	stringId    = "id"
	stringStyle = "style"

	// Common Twig syntax
	stringIf      = "if"
	stringFor     = "for"
	stringEnd     = "end"
	stringEndif   = "endif"
	stringEndfor  = "endfor"
	stringElse    = "else"
	stringBlock   = "block"
	stringSet     = "set"
	stringInclude = "include"
	stringExtends = "extends"
	stringMacro   = "macro"

	// Common operators
	stringEquals    = "=="
	stringNotEquals = "!="
	stringAnd       = "and"
	stringOr        = "or"
	stringNot       = "not"
	stringIn        = "in"
	stringIs        = "is"
)

// GlobalStringCache provides a centralized cache for string interning
type GlobalStringCache struct {
	sync.RWMutex
	strings map[string]string
}

var (
	// Singleton instance of the global string cache
	globalCache = newGlobalStringCache()
)

// TagType represents the type of tag found
type TagType int

const (
	TAG_NONE TagType = iota
	TAG_VAR
	TAG_VAR_TRIM
	TAG_BLOCK
	TAG_BLOCK_TRIM
	TAG_COMMENT
)

// TagLocation represents the location of a tag in a template
type TagLocation struct {
	Type     TagType // Type of tag
	Position int     // Position in source
	Length   int     // Length of opening tag
}

// ZeroAllocTokenizer is a pooled tokenizer. Token values are substrings of
// the source, so tokenizing does not allocate beyond growing the token buffer.
type ZeroAllocTokenizer struct {
	tokenBuffer []Token // Pre-allocated buffer of tokens
	source      string  // Source string being tokenized
	position    int     // Current position in source
	line        int     // Current line
	result      []Token // Slice of actually used tokens
	err         error   // First error found while tokenizing an expression
}

// tokenizerPool is a pool of tokenizers
var tokenizerPool = sync.Pool{
	New: func() interface{} {
		return &ZeroAllocTokenizer{tokenBuffer: make([]Token, 0, 256)}
	},
}

var crlfReplacer = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// GetTokenizer gets a tokenizer from the pool
func GetTokenizer(source string, capacityHint int) *ZeroAllocTokenizer {
	tokenizer := tokenizerPool.Get().(*ZeroAllocTokenizer)
	if strings.IndexByte(source, '\r') >= 0 {
		// Twig's text and strings read \r\n and \r as \n
		source = crlfReplacer.Replace(source)
	}
	tokenizer.source = source
	tokenizer.position = 0
	tokenizer.line = 1
	tokenizer.err = nil

	// Ensure token buffer has enough capacity
	neededCapacity := capacityHint
	if neededCapacity <= 0 {
		// Estimate capacity based on source length
		neededCapacity = len(source) / 10
		if neededCapacity < 32 {
			neededCapacity = 32
		}
	}

	if cap(tokenizer.tokenBuffer) < neededCapacity {
		tokenizer.tokenBuffer = make([]Token, 0, neededCapacity)
	} else {
		tokenizer.tokenBuffer = tokenizer.tokenBuffer[:0]
	}
	tokenizer.result = nil

	return tokenizer
}

// ReleaseTokenizer returns a tokenizer to the pool. The tokens it returned
// must not be used afterwards.
func ReleaseTokenizer(tokenizer *ZeroAllocTokenizer) {
	// Clear references that might prevent GC
	clear(tokenizer.tokenBuffer)
	tokenizer.tokenBuffer = tokenizer.tokenBuffer[:0]
	tokenizer.source = ""
	tokenizer.result = nil
	tokenizer.err = nil
	tokenizerPool.Put(tokenizer)
}

// AddToken adds a token to the buffer
func (t *ZeroAllocTokenizer) AddToken(tokenType int, value string, line int) {
	t.tokenBuffer = append(t.tokenBuffer, Token{Type: tokenType, Value: value, Line: line})
}

// GetStringConstant returns s. Token values are substrings of the source,
// so there is nothing to save by canonicalizing them.
func (t *ZeroAllocTokenizer) GetStringConstant(s string) string {
	return s
}

// isExprOperator reports whether c starts an operator in an expression
func isExprOperator(c byte) bool {
	switch c {
	case '+', '-', '*', '/', '=', '<', '>', '!', '~', '^', '%':
		return true
	}
	return false
}

// isExprPunctuation reports whether c is punctuation in an expression
func isExprPunctuation(c byte) bool {
	switch c {
	case '(', ')', '[', ']', '{', '}', ',', '.', ':', '|', '?':
		return true
	}
	return false
}

// scanDigits returns the end of the digits starting at s[pos]; an underscore
// between two digits separates them, as in 1_000
func scanDigits(s string, pos int) int {
	for pos < len(s) && (isDigit(s[pos]) || s[pos] == '_' && pos+1 < len(s) && isDigit(s[pos+1])) {
		pos++
	}
	return pos
}

// twoCharOperator returns the operator made of a and b, or "" if there is none
func twoCharOperator(a, b byte) string {
	switch {
	case a == '=' && b == '=':
		return "=="
	case a == '!' && b == '=':
		return "!="
	case a == '>' && b == '=':
		return ">="
	case a == '<' && b == '=':
		return "<="
	case a == '*' && b == '*':
		return "**"
	case a == '/' && b == '/':
		return "//"
	case a == '?' && b == '?':
		return "??"
	case a == '=' && b == '>':
		return "=>"
	case a == '?' && b == ':':
		return "?:"
	case a == '?' && b == '.':
		return "?."
	case a == '.' && b == '.':
		return ".."
	}
	return ""
}

// scanString returns the index of the quote that closes the string starting
// at s[pos], or -1, and whether a double quoted string has #{...} in it.
// Quotes inside an interpolation do not close the string.
func scanString(s string, pos int) (int, bool) {
	quote := s[pos]
	interpolated := false
	for i := pos + 1; i < len(s); i++ {
		switch {
		case s[i] == '\\':
			i++
		case s[i] == quote:
			return i, interpolated
		case quote == '"' && s[i] == '#' && i+1 < len(s) && s[i+1] == '{':
			end := scanInterpolation(s, i+2)
			if end < 0 {
				return -1, false
			}
			interpolated = true
			i = end
		}
	}
	return -1, false
}

// scanInterpolation returns the index of the brace that closes the
// interpolation whose expression starts at s[pos], or -1
func scanInterpolation(s string, pos int) int {
	depth := 0
	for i := pos; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			end, _ := scanString(s, i)
			if end < 0 {
				return -1
			}
			i = end
		case '{':
			depth++
		case '}':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

// tokenizeInterpolation adds the tokens of "a#{x}b" as ('a' ~ (x) ~ 'b').
// value is the string without its quotes and has at least one #{...}.
func (t *ZeroAllocTokenizer) tokenizeInterpolation(value string, line int) {
	t.AddToken(TOKEN_PUNCTUATION, "(", line)
	litStart := 0
	for i := 0; i < len(value); i++ {
		switch {
		case value[i] == '\\':
			i++
		case value[i] == '#' && i+1 < len(value) && value[i+1] == '{':
			end := scanInterpolation(value, i+2)
			t.AddToken(TOKEN_STRING, value[litStart:i], line)
			t.AddToken(TOKEN_OPERATOR, "~", line)
			t.AddToken(TOKEN_PUNCTUATION, "(", line)
			saved := t.line
			t.line = line + countNewlines(value[:i])
			t.TokenizeExpression(value[i+2 : end])
			t.line = saved
			t.AddToken(TOKEN_PUNCTUATION, ")", line)
			t.AddToken(TOKEN_OPERATOR, "~", line)
			litStart = end + 1
			i = end
		}
	}
	t.AddToken(TOKEN_STRING, value[litStart:], line)
	t.AddToken(TOKEN_PUNCTUATION, ")", line)
}

// TokenizeExpression tokenizes the expression inside a tag. Tokens are
// added to the buffer and the newly added ones are returned. A malformed
// expression (unterminated string, unknown character) sets t.err.
func (t *ZeroAllocTokenizer) TokenizeExpression(expr string) []Token {
	startTokenCount := len(t.tokenBuffer)
	line := t.line

	for pos := 0; pos < len(expr); {
		c := expr[pos]

		switch {
		case c == '\n':
			line++
			pos++

		case isWhitespace(c):
			pos++

		case c == '#':
			// Inline comment, to the end of the line
			if j := strings.IndexByte(expr[pos:], '\n'); j >= 0 {
				pos += j
			} else {
				pos = len(expr)
			}

		case c == '"' || c == '\'':
			// String literal; the value keeps escape sequences for the parser
			end, interpolated := scanString(expr, pos)
			if end < 0 {
				if t.err == nil {
					t.err = fmt.Errorf("unterminated string at line %d", line)
				}
				return t.tokenBuffer[startTokenCount:]
			}
			value := expr[pos+1 : end]
			if interpolated {
				t.tokenizeInterpolation(value, line)
			} else {
				t.AddToken(TOKEN_STRING, value, line)
			}
			line += countNewlines(value)
			pos = end + 1

		case isAlpha(c):
			start := pos
			for pos < len(expr) && isNameChar(expr[pos]) {
				pos++
			}
			t.AddToken(TOKEN_NAME, expr[start:pos], line)

		case isDigit(c):
			start := pos
			pos = scanDigits(expr, pos)
			// A fraction needs a digit after the dot, so 1..5 stays a range
			if pos+1 < len(expr) && expr[pos] == '.' && isDigit(expr[pos+1]) {
				pos = scanDigits(expr, pos+1)
			}
			// An exponent: 1e3, 2.5E-4
			if pos+1 < len(expr) && (expr[pos] == 'e' || expr[pos] == 'E') {
				exp := pos + 1
				if exp+1 < len(expr) && (expr[exp] == '+' || expr[exp] == '-') {
					exp++
				}
				if exp < len(expr) && isDigit(expr[exp]) {
					pos = scanDigits(expr, exp)
				}
			}
			t.AddToken(TOKEN_NUMBER, expr[start:pos], line)

		default:
			if pos+2 < len(expr) {
				if op := expr[pos : pos+3]; op == "<=>" || op == "..." || op == "===" || op == "!==" {
					t.AddToken(TOKEN_OPERATOR, op, line)
					pos += 3
					continue
				}
			}
			if pos+1 < len(expr) {
				if op := twoCharOperator(c, expr[pos+1]); op != "" {
					t.AddToken(TOKEN_OPERATOR, op, line)
					pos += 2
					continue
				}
			}
			switch {
			case isExprOperator(c):
				t.AddToken(TOKEN_OPERATOR, expr[pos:pos+1], line)
			case isExprPunctuation(c):
				t.AddToken(TOKEN_PUNCTUATION, expr[pos:pos+1], line)
			default:
				if t.err == nil {
					t.err = fmt.Errorf("unexpected character %q at line %d", c, line)
				}
				return t.tokenBuffer[startTokenCount:]
			}
			pos++
		}
	}

	return t.tokenBuffer[startTokenCount:]
}

// TokenizeHtmlPreserving tokenizes the whole template. Text outside of tags
// is kept as TEXT tokens.
func (t *ZeroAllocTokenizer) TokenizeHtmlPreserving() ([]Token, error) {
	return t.tokenize()
}

// TokenizeOptimized tokenizes the whole template. It is the same as
// TokenizeHtmlPreserving and kept for compatibility.
func (t *ZeroAllocTokenizer) TokenizeOptimized() ([]Token, error) {
	return t.tokenize()
}

// tokenize is the single tokenizer pass over the template
func (t *ZeroAllocTokenizer) tokenize() ([]Token, error) {
	t.position = 0
	t.line = 1
	t.err = nil
	t.tokenBuffer = t.tokenBuffer[:0]

	src := t.source
	pos := 0
	// The ~ modifier ({{~ x ~}}, {%~ tag ~%}, {#~ c ~#}) trims spaces and
	// tabs, not newlines, before or after the tag; lineTrim is set by a
	// ~ at the end of the previous tag
	const lineSpace = " \t\x00\x0B"
	lineTrim := false
	// A '-' closing a comment (-#}) trims all whitespace after it, and the
	// first newline after %} or #} is removed, as in Twig
	commentTrim, skipNewline, endVerbatim := false, false, false
	skip := func() {
		start := pos
		switch {
		case commentTrim:
			for pos < len(src) && strings.IndexByte(" \t\n\r\x0B\f", src[pos]) >= 0 {
				pos++
			}
		case lineTrim:
			for pos < len(src) && strings.IndexByte(lineSpace, src[pos]) >= 0 {
				pos++
			}
		}
		// Twig reads \r\n and \r as \n
		if skipNewline && pos < len(src) {
			switch {
			case strings.HasPrefix(src[pos:], "\r\n"):
				pos += 2
			case src[pos] == '\n' || src[pos] == '\r':
				pos++
			}
		}
		t.line += countNewlines(src[start:pos])
		lineTrim, commentTrim, skipNewline = false, false, false
	}

	for pos < len(src) {
		skip()
		tag := FindNextTag(src, pos)
		if tag.Type == TAG_NONE {
			t.addText(src[pos:])
			break
		}

		// A backslash before the tag makes it literal text
		if tag.Position > pos && src[tag.Position-1] == '\\' {
			t.addText(src[pos : tag.Position-1])
			t.addText(src[tag.Position : tag.Position+tag.Length])
			pos = tag.Position + tag.Length
			continue
		}

		contentStart := tag.Position + tag.Length
		text := src[pos:tag.Position]
		if contentStart < len(src) && src[contentStart] == '~' && tag.Type != TAG_VAR_TRIM && tag.Type != TAG_BLOCK_TRIM {
			text = strings.TrimRight(text, lineSpace)
			contentStart++
		} else if contentStart < len(src) && src[contentStart] == '-' && tag.Type == TAG_COMMENT {
			text = strings.TrimRight(text, " \t\n\r\x0B\f")
			contentStart++
		}
		t.addText(text)

		startLine := t.line
		endPos := findTagEnd(src, contentStart, tag.Type)
		if endPos == -1 {
			return nil, fmt.Errorf("unclosed %s tag at line %d", tagKind(tag.Type), startLine)
		}

		// endPos is at the closing delimiter; a '-' before it trims after the tag
		content := src[contentStart:endPos]
		trimEnd := false
		if len(content) > 0 && content[len(content)-1] == '-' {
			trimEnd = true
			commentTrim = tag.Type == TAG_COMMENT
			content = content[:len(content)-1]
		} else if len(content) > 0 && content[len(content)-1] == '~' {
			lineTrim = true
			content = content[:len(content)-1]
		}

		switch tag.Type {
		case TAG_COMMENT:
			t.AddToken(TOKEN_COMMENT_START, "", startLine)
			if len(content) > 0 {
				t.AddToken(TOKEN_TEXT, content, startLine)
			}
			t.AddToken(TOKEN_COMMENT_END, "", startLine)

		case TAG_VAR, TAG_VAR_TRIM:
			startType, endType := TOKEN_VAR_START, TOKEN_VAR_END
			if tag.Type == TAG_VAR_TRIM {
				startType = TOKEN_VAR_START_TRIM
			}
			if trimEnd {
				endType = TOKEN_VAR_END_TRIM
			}
			t.AddToken(startType, "", startLine)
			t.TokenizeExpression(content)
			t.AddToken(endType, "", startLine+countNewlines(content))

		case TAG_BLOCK, TAG_BLOCK_TRIM:
			startType, endType := TOKEN_BLOCK_START, TOKEN_BLOCK_END
			if tag.Type == TAG_BLOCK_TRIM {
				startType = TOKEN_BLOCK_START_TRIM
			}
			if trimEnd {
				endType = TOKEN_BLOCK_END_TRIM
			}
			t.AddToken(startType, "", startLine)
			t.TokenizeExpression(content)
			t.AddToken(endType, "", startLine+countNewlines(content))
		}

		if t.err != nil {
			return nil, t.err
		}

		t.line += countNewlines(src[tag.Position:endPos])
		pos = endPos + 2
		// Only a plain %} or #} takes the newline; after ~%} the spaces go
		// but the newline stays, as in Twig
		skipNewline = !lineTrim && !trimEnd && tag.Type != TAG_VAR && tag.Type != TAG_VAR_TRIM && !endVerbatim
		endVerbatim = false

		// The body of a verbatim block is raw text up to its endverbatim tag;
		// neither tag takes the newline after it, as in Twig's lexer
		if (tag.Type == TAG_BLOCK || tag.Type == TAG_BLOCK_TRIM) && strings.TrimSpace(content) == "verbatim" {
			skipNewline = false
			skip()
			end := findEndVerbatim(src, pos)
			if end == -1 {
				return nil, fmt.Errorf("unclosed verbatim tag at line %d", startLine)
			}
			body := src[pos:end]
			if end+2 < len(src) && src[end+2] == '~' {
				body = strings.TrimRight(body, lineSpace)
			}
			t.addText(body)
			pos = end
			endVerbatim = true
		}
	}

	t.AddToken(TOKEN_EOF, "", t.line)

	t.result = t.tokenBuffer
	return t.result, nil
}

// addText adds a TEXT token for a non-empty s and advances the line count
func (t *ZeroAllocTokenizer) addText(s string) {
	if len(s) == 0 {
		return
	}
	t.AddToken(TOKEN_TEXT, s, t.line)
	t.line += countNewlines(s)
}

func tagKind(tagType TagType) string {
	switch tagType {
	case TAG_VAR, TAG_VAR_TRIM:
		return "variable"
	case TAG_BLOCK, TAG_BLOCK_TRIM:
		return "block"
	}
	return "comment"
}

// findTagEnd finds the closing delimiter of a tag starting at startPos,
// skipping over string literals in variable and block tags so that a
// delimiter inside a string does not end the tag.
func findTagEnd(source string, startPos int, tagType TagType) int {
	if tagType == TAG_COMMENT {
		if i := strings.Index(source[startPos:], "#}"); i != -1 {
			return startPos + i
		}
		return -1
	}

	closing := byte('}')
	if tagType == TAG_BLOCK || tagType == TAG_BLOCK_TRIM {
		closing = '%'
	}

	// Braces of a hash in a variable tag, as in {{ {a: {b: 1}}|length }},
	// are not the tag's end
	depth := 0
	for i := startPos; i < len(source)-1; i++ {
		switch c := source[i]; c {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			} else if closing == '}' && source[i+1] == '}' {
				return i
			}
		case '"', '\'':
			j := i + 1
			for j < len(source) && source[j] != c {
				if source[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(source) {
				// Unterminated string: let the expression tokenizer report it
				return FindTagEnd(source, startPos, tagType)
			}
			i = j
		case '#':
			// An inline comment runs to the end of the line, as in Twig
			j := strings.IndexByte(source[i:], '\n')
			if j < 0 {
				return FindTagEnd(source, startPos, tagType)
			}
			i += j
		case '%':
			if closing == '%' && source[i+1] == '}' {
				return i
			}
		}
	}
	// Unbalanced braces: let the expression parser report them
	return FindTagEnd(source, startPos, tagType)
}

// findEndVerbatim returns the position of the {% endverbatim %} tag that
// closes a verbatim block whose body starts at pos, or -1.
func findEndVerbatim(source string, pos int) int {
	for {
		tag := FindNextTag(source, pos)
		if tag.Type == TAG_NONE {
			return -1
		}
		if tag.Type == TAG_BLOCK || tag.Type == TAG_BLOCK_TRIM {
			end := FindTagEnd(source, tag.Position+tag.Length, tag.Type)
			if end == -1 {
				return -1
			}
			name := strings.Trim(source[tag.Position+tag.Length:end], "-~ \t\r\n")
			if name == "endverbatim" {
				return tag.Position
			}
		}
		pos = tag.Position + tag.Length
	}
}

// ApplyWhitespaceControl applies whitespace control to the tokenized result
func (t *ZeroAllocTokenizer) ApplyWhitespaceControl() {
	tokens := t.result

	for i := 0; i < len(tokens); i++ {
		switch tokens[i].Type {
		case TOKEN_VAR_START_TRIM, TOKEN_BLOCK_START_TRIM:
			// Trim the trailing whitespace of the text before this tag
			if i > 0 && tokens[i-1].Type == TOKEN_TEXT {
				tokens[i-1].Value = trimTrailingWhitespace(tokens[i-1].Value)
			}
		case TOKEN_VAR_END_TRIM, TOKEN_BLOCK_END_TRIM:
			// Trim the leading whitespace of the text after this tag
			if i+1 < len(tokens) && tokens[i+1].Type == TOKEN_TEXT {
				tokens[i+1].Value = trimLeadingWhitespace(tokens[i+1].Value)
			}
		}
	}
}

// newGlobalStringCache creates a new global string cache with pre-populated common strings
func newGlobalStringCache() *GlobalStringCache {
	cache := &GlobalStringCache{
		strings: make(map[string]string, 64), // Pre-allocate capacity
	}

	// Pre-populate with common strings
	commonStrings := []string{
		stringDiv, stringSpan, stringP, stringA, stringImg,
		stringHref, stringClass, stringId, stringStyle,
		stringIf, stringFor, stringEnd, stringEndif, stringEndfor,
		stringElse, stringBlock, stringSet, stringInclude, stringExtends,
		stringMacro, stringEquals, stringNotEquals, stringAnd,
		stringOr, stringNot, stringIn, stringIs,
		// Add empty string as well
		"",
	}

	for _, s := range commonStrings {
		cache.strings[s] = s
	}

	return cache
}

// Intern returns an interned version of the input string
// For strings that are already in the cache, the cached version is returned
// Otherwise, the input string is added to the cache and returned
func Intern(s string) string {
	// Fast path for very common strings to avoid lock contention
	switch s {
	case stringDiv, stringSpan, stringP, stringA, stringImg,
		stringIf, stringFor, stringEnd, stringEndif, stringEndfor,
		stringElse, "":
		return s
	}

	// Don't intern strings that are too long
	if len(s) > maxCacheableLength {
		return s
	}

	// Use read lock for lookup first (less contention)
	globalCache.RLock()
	cached, exists := globalCache.strings[s]
	globalCache.RUnlock()

	if exists {
		return cached
	}

	// Not found with read lock, acquire write lock to add
	globalCache.Lock()
	defer globalCache.Unlock()

	// Check again after acquiring write lock (double-checked locking)
	if cached, exists := globalCache.strings[s]; exists {
		return cached
	}

	// Add to cache and return
	globalCache.strings[s] = s
	return s
}

// FindNextTag finds the next twig tag ({{, {%, {# and their trim variants)
// in source at or after startPos.
func FindNextTag(source string, startPos int) TagLocation {
	if startPos < 0 {
		return TagLocation{TAG_NONE, -1, 0}
	}

	for pos := startPos; pos < len(source)-1; {
		i := strings.IndexByte(source[pos:len(source)-1], '{')
		if i == -1 {
			break
		}
		pos += i

		trim := pos+2 < len(source) && source[pos+2] == '-'
		switch source[pos+1] {
		case '{':
			if trim {
				return TagLocation{TAG_VAR_TRIM, pos, 3}
			}
			return TagLocation{TAG_VAR, pos, 2}
		case '%':
			if trim {
				return TagLocation{TAG_BLOCK_TRIM, pos, 3}
			}
			return TagLocation{TAG_BLOCK, pos, 2}
		case '#':
			return TagLocation{TAG_COMMENT, pos, 2}
		}
		pos++
	}

	return TagLocation{TAG_NONE, -1, 0}
}

// FindTagEnd finds the end of a tag based on the type
func FindTagEnd(source string, startPos int, tagType TagType) int {
	if startPos >= len(source) {
		return -1
	}

	var end string
	switch tagType {
	case TAG_VAR, TAG_VAR_TRIM:
		end = "}}"
	case TAG_BLOCK, TAG_BLOCK_TRIM:
		end = "%}"
	case TAG_COMMENT:
		end = "#}"
	default:
		return -1
	}

	if i := strings.Index(source[startPos:], end); i != -1 {
		return startPos + i
	}
	return -1
}
