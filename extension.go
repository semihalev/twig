package twig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// FilterFunc is a function that can be used as a filter
type FilterFunc func(value interface{}, args ...interface{}) (interface{}, error)

// FunctionFunc is a function that can be used in templates
type FunctionFunc func(args ...interface{}) (interface{}, error)

// TestFunc is a function that can be used for testing conditions
type TestFunc func(value interface{}, args ...interface{}) (bool, error)

// OperatorFunc is a function that implements a custom operator
type OperatorFunc func(left, right interface{}) (interface{}, error)

// Extension represents a Twig extension
type Extension interface {
	// GetName returns the name of the extension
	GetName() string

	// GetFilters returns the filters defined by this extension
	GetFilters() map[string]FilterFunc

	// GetFunctions returns the functions defined by this extension
	GetFunctions() map[string]FunctionFunc

	// GetTests returns the tests defined by this extension
	GetTests() map[string]TestFunc

	// GetOperators returns the operators defined by this extension
	GetOperators() map[string]OperatorFunc

	// GetTokenParsers returns any custom token parsers
	GetTokenParsers() []TokenParser

	// Initialize initializes the extension
	Initialize(*Engine)
}

// TokenParser provides a way to parse custom tags
type TokenParser interface {
	// GetTag returns the tag this parser handles
	GetTag() string

	// Parse parses the tag and returns a node
	Parse(*Parser, *Token) (Node, error)
}

// CoreExtension provides the core Twig functionality
type CoreExtension struct{}

// GetName returns the name of the core extension
func (e *CoreExtension) GetName() string {
	return "core"
}

// GetFilters returns the core filters
func (e *CoreExtension) GetFilters() map[string]FilterFunc {
	return map[string]FilterFunc{
		"default":          e.filterDefault,
		"escape":           e.filterEscape,
		"e":                e.filterEscape, // alias for escape
		"upper":            e.filterUpper,
		"lower":            e.filterLower,
		"trim":             e.filterTrim,
		"raw":              e.filterRaw,
		"length":           e.filterLength,
		"count":            e.filterLength, // alias for length
		"join":             e.filterJoin,
		"split":            e.filterSplit,
		"date":             e.filterDate,
		"date_modify":      e.filterDateModify,
		"url_encode":       e.filterUrlEncode,
		"capitalize":       e.filterCapitalize,
		"title":            e.filterTitle, // Title case filter
		"first":            e.filterFirst,
		"last":             e.filterLast,
		"slice":            e.filterSlice,
		"reverse":          e.filterReverse,
		"sort":             e.filterSort,
		"keys":             e.filterKeys,
		"shuffle":          e.filterShuffle,
		"invoke":           e.filterInvoke,
		"batch":            e.filterBatch,
		"column":           e.filterColumn,
		"map":              e.filterMap,
		"filter":           e.filterFilter,
		"reduce":           e.filterReduce,
		"find":             e.filterFind,
		"merge":            e.filterMerge,
		"replace":          e.filterReplace,
		"striptags":        e.filterStripTags,
		"number_format":    e.filterNumberFormat,
		"abs":              e.filterAbs,
		"round":            e.filterRound,
		"nl2br":            e.filterNl2Br,
		"format":           e.filterFormat,
		"json_encode":      e.filterJsonEncode,
		"spaceless":        e.filterSpaceless,
		"convert_encoding": e.filterConvertEncoding,
	}
}

// encodingName gives the name filterConvertEncoding knows a charset by
func encodingName(name string) string {
	switch strings.ToUpper(name) {
	case "UTF-8", "UTF8":
		return "UTF-8"
	case "ISO-8859-1", "ISO8859-1", "LATIN1":
		return "ISO-8859-1"
	case "ASCII", "US-ASCII":
		return "ASCII"
	}
	return ""
}

// filterConvertEncoding converts a string from one charset to another, as
// Twig's iconv: UTF-8, ISO-8859-1 and ASCII only, another charset is an
// error. An invalid string or a character the target charset lacks gives an
// empty string, as iconv's false does
func (e *CoreExtension) filterConvertEncoding(value interface{}, args ...interface{}) (interface{}, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("convert_encoding filter requires the to and from charsets")
	}
	s := toString(value)
	to, from := encodingName(toString(args[0])), encodingName(toString(args[1]))
	for i, name := range []string{to, from} {
		if name == "" {
			return nil, fmt.Errorf("convert_encoding: unsupported charset %q", toString(args[i]))
		}
	}
	if from == "UTF-8" && !utf8.ValidString(s) {
		return "", nil
	}

	// Decode to runes
	var runes []rune
	if from == "UTF-8" {
		runes = []rune(s)
	} else {
		runes = make([]rune, len(s))
		for i := 0; i < len(s); i++ {
			if from == "ASCII" && s[i] >= 0x80 {
				return "", nil
			}
			runes[i] = rune(s[i])
		}
	}

	// Encode in the target charset
	if to == "UTF-8" {
		return string(runes), nil
	}
	limit := rune(0xFF)
	if to == "ASCII" {
		limit = 0x7F
	}
	b := make([]byte, len(runes))
	for i, r := range runes {
		if r > limit {
			return "", nil
		}
		b[i] = byte(r)
	}
	return string(b), nil
}

// GetFunctions returns the core functions
func (e *CoreExtension) GetFunctions() map[string]FunctionFunc {
	return map[string]FunctionFunc{
		"range":       e.functionRange,
		"date":        e.functionDate,
		"random":      e.functionRandom,
		"max":         e.functionMax,
		"min":         e.functionMin,
		"dump":        e.functionDump,
		"constant":    e.functionConstant,
		"cycle":       e.functionCycle,
		"json_encode": e.functionJsonEncode,
		"length":      e.functionLength,
		"count":       e.functionLength, // alias for length
		"merge":       e.functionMerge,
		"attribute":   e.functionAttribute,
	}
}

// GetTests returns the core tests
func (e *CoreExtension) GetTests() map[string]TestFunc {
	return map[string]TestFunc{
		"defined":      e.testDefined,
		"empty":        e.testEmpty,
		"null":         e.testNull,
		"none":         e.testNull, // Alias for null
		"even":         e.testEven,
		"odd":          e.testOdd,
		"iterable":     e.testIterable,
		"same as":      e.testSameAs,
		"divisible by": e.testDivisibleBy,
		"constant":     e.testConstant,
		"equalto":      e.testEqualTo,
		"sameas":       e.testSameAs, // Alias
		"starts_with":  e.testStartsWith,
		"ends_with":    e.testEndsWith,
		"matches":      e.testMatches,
		"sequence":     e.testSequence,
		"mapping":      e.testMapping,
		"true":         e.testTrue,
	}
}

// GetOperators returns the core operators
func (e *CoreExtension) GetOperators() map[string]OperatorFunc {
	return map[string]OperatorFunc{
		"in":          e.operatorIn,
		"not in":      e.operatorNotIn,
		"is":          e.operatorIs,
		"is not":      e.operatorIsNot,
		"not":         e.operatorNot, // Add explicit support for 'not' operator
		"matches":     e.operatorMatches,
		"starts with": e.operatorStartsWith,
		"ends with":   e.operatorEndsWith,
	}
}

// GetTokenParsers returns the core token parsers
func (e *CoreExtension) GetTokenParsers() []TokenParser {
	return nil
}

// Initialize initializes the core extension
func (e *CoreExtension) Initialize(engine *Engine) {
	// Nothing to initialize for core extension
}

// CustomExtension provides a simple way to create custom extensions
type CustomExtension struct {
	Name      string
	Filters   map[string]FilterFunc
	Functions map[string]FunctionFunc
	Tests     map[string]TestFunc
	Operators map[string]OperatorFunc
	InitFunc  func(*Engine)
}

// GetName returns the name of the custom extension
func (e *CustomExtension) GetName() string {
	return e.Name
}

// GetFilters returns the filters defined by this extension
func (e *CustomExtension) GetFilters() map[string]FilterFunc {
	if e.Filters == nil {
		return make(map[string]FilterFunc)
	}
	return e.Filters
}

// GetFunctions returns the functions defined by this extension
func (e *CustomExtension) GetFunctions() map[string]FunctionFunc {
	if e.Functions == nil {
		return make(map[string]FunctionFunc)
	}
	return e.Functions
}

// GetTests returns the tests defined by this extension
func (e *CustomExtension) GetTests() map[string]TestFunc {
	if e.Tests == nil {
		return make(map[string]TestFunc)
	}
	return e.Tests
}

// GetOperators returns the operators defined by this extension
func (e *CustomExtension) GetOperators() map[string]OperatorFunc {
	if e.Operators == nil {
		return make(map[string]OperatorFunc)
	}
	return e.Operators
}

// GetTokenParsers returns any custom token parsers
func (e *CustomExtension) GetTokenParsers() []TokenParser {
	return nil // Custom token parsers not supported in this simple extension
}

// Initialize initializes the extension
func (e *CustomExtension) Initialize(engine *Engine) {
	if e.InitFunc != nil {
		e.InitFunc(engine)
	}
}

// Filter implementations

func (e *CoreExtension) filterDefault(value interface{}, args ...interface{}) (interface{}, error) {
	// If no default value is provided, just return the original value
	if len(args) == 0 {
		return value, nil
	}

	// Get the default value (first argument)
	defaultVal := args[0]

	// Check if the value is null/nil or empty
	if value == nil || isEmptyValue(value) {
		// For array literals, make sure we return something that's
		// properly recognized as an iterable in a for loop
		if arrayNode, ok := defaultVal.([]interface{}); ok {
			// If we're passing an array literal as default value,
			// ensure it works correctly in for loops
			return arrayNode, nil
		}

		// For array literals created by the parser using ArrayNode.Evaluate
		if _, ok := defaultVal.([]Node); ok {
			// Convert to []interface{} for consistency
			return defaultVal, nil
		}

		// For other types of defaults, return as is
		return defaultVal, nil
	}

	// If we get here, value is defined and not empty, so return it
	return value, nil
}

func (e *CoreExtension) filterEscape(value interface{}, args ...interface{}) (interface{}, error) {
	s := toString(value)

	strategy := "html"
	if len(args) > 0 && args[0] != nil {
		strategy = toString(args[0])
	}

	switch strategy {
	case "html":
		return escapeHTML(s), nil
	case "html_attr", "html_attr_relaxed", "js", "css":
		if !utf8.ValidString(s) {
			return nil, errors.New("the string to escape is not a valid UTF-8 string")
		}
		return escapeASCIIOnly(s, strategy), nil
	case "url":
		return rawURLEncode(s), nil
	}
	return nil, fmt.Errorf("invalid escaping strategy %q (valid: html, js, url, css, html_attr, html_attr_relaxed)", strategy)
}

// jsShortEscapes are the characters the js strategy writes with a short
// escape, as JSON and JavaScript both read them
var jsShortEscapes = map[rune]string{
	'\\': `\\`, '/': `\/`, '\b': `\b`, '\f': `\f`, '\n': `\n`, '\r': `\r`, '\t': `\t`,
}

// escapeASCIIOnly escapes every character except ASCII letters and digits
// (and, per strategy, a few safe punctuation characters) the way Twig's
// html_attr, html_attr_relaxed, js and css strategies do.
func escapeASCIIOnly(s, strategy string) string {
	var b strings.Builder
	b.Grow(len(s) * 2)
	for _, r := range s {
		if r < utf8.RuneSelf && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
			continue
		}
		switch strategy {
		case "html_attr", "html_attr_relaxed":
			switch {
			case r == ',' || r == '.' || r == '-' || r == '_',
				strategy == "html_attr_relaxed" && (r == ':' || r == '@' || r == '[' || r == ']'):
				b.WriteRune(r)
			case r <= 0x1F && r != '\t' && r != '\n' && r != '\r', r == 0x7F:
				// Characters undefined in HTML
				b.WriteString("&#xFFFD;")
			case r == '"':
				b.WriteString("&quot;")
			case r == '&':
				b.WriteString("&amp;")
			case r == '<':
				b.WriteString("&lt;")
			case r == '>':
				b.WriteString("&gt;")
			case r < utf8.RuneSelf:
				fmt.Fprintf(&b, "&#x%02X;", r)
			default:
				fmt.Fprintf(&b, "&#x%04X;", r)
			}
		case "js":
			switch {
			case r == ',' || r == '.' || r == '_':
				b.WriteRune(r)
			case jsShortEscapes[r] != "":
				b.WriteString(jsShortEscapes[r])
			case r < 0x10000:
				fmt.Fprintf(&b, "\\u%04X", r)
			default:
				// Outside the BMP: write a UTF-16 surrogate pair
				r -= 0x10000
				fmt.Fprintf(&b, "\\u%04X\\u%04X", 0xD800+(r>>10), 0xDC00+(r&0x3FF))
			}
		case "css":
			fmt.Fprintf(&b, "\\%X ", r)
		}
	}
	return b.String()
}

func (e *CoreExtension) filterUpper(value interface{}, args ...interface{}) (interface{}, error) {
	return mbUpper(toString(value)), nil
}

func (e *CoreExtension) filterLower(value interface{}, args ...interface{}) (interface{}, error) {
	return mbLower(toString(value)), nil
}

// upperSpecial is Unicode's SpecialCasing upper case mappings to more than
// one character, which PHP's mb_strtoupper uses and Go's ToUpper does not
var upperSpecial = map[rune]string{
	0xDF: "SS", 0x149: "ʼN", 0x1F0: "J̌", 0x390: "Ϊ́",
	0x3B0: "Ϋ́", 0x587: "ԵՒ", 0x1E96: "H̱", 0x1E97: "T̈",
	0x1E98: "W̊", 0x1E99: "Y̊", 0x1E9A: "Aʾ", 0x1F50: "Υ̓",
	0x1F52: "Υ̓̀", 0x1F54: "Υ̓́", 0x1F56: "Υ̓͂", 0x1F80: "ἈΙ",
	0x1F81: "ἉΙ", 0x1F82: "ἊΙ", 0x1F83: "ἋΙ", 0x1F84: "ἌΙ",
	0x1F85: "ἍΙ", 0x1F86: "ἎΙ", 0x1F87: "ἏΙ", 0x1F88: "ἈΙ",
	0x1F89: "ἉΙ", 0x1F8A: "ἊΙ", 0x1F8B: "ἋΙ", 0x1F8C: "ἌΙ",
	0x1F8D: "ἍΙ", 0x1F8E: "ἎΙ", 0x1F8F: "ἏΙ", 0x1F90: "ἨΙ",
	0x1F91: "ἩΙ", 0x1F92: "ἪΙ", 0x1F93: "ἫΙ", 0x1F94: "ἬΙ",
	0x1F95: "ἭΙ", 0x1F96: "ἮΙ", 0x1F97: "ἯΙ", 0x1F98: "ἨΙ",
	0x1F99: "ἩΙ", 0x1F9A: "ἪΙ", 0x1F9B: "ἫΙ", 0x1F9C: "ἬΙ",
	0x1F9D: "ἭΙ", 0x1F9E: "ἮΙ", 0x1F9F: "ἯΙ", 0x1FA0: "ὨΙ",
	0x1FA1: "ὩΙ", 0x1FA2: "ὪΙ", 0x1FA3: "ὫΙ", 0x1FA4: "ὬΙ",
	0x1FA5: "ὭΙ", 0x1FA6: "ὮΙ", 0x1FA7: "ὯΙ", 0x1FA8: "ὨΙ",
	0x1FA9: "ὩΙ", 0x1FAA: "ὪΙ", 0x1FAB: "ὫΙ", 0x1FAC: "ὬΙ",
	0x1FAD: "ὭΙ", 0x1FAE: "ὮΙ", 0x1FAF: "ὯΙ", 0x1FB2: "ᾺΙ",
	0x1FB3: "ΑΙ", 0x1FB4: "ΆΙ", 0x1FB6: "Α͂", 0x1FB7: "Α͂Ι",
	0x1FBC: "ΑΙ", 0x1FC2: "ῊΙ", 0x1FC3: "ΗΙ", 0x1FC4: "ΉΙ",
	0x1FC6: "Η͂", 0x1FC7: "Η͂Ι", 0x1FCC: "ΗΙ", 0x1FD2: "Ϊ̀",
	0x1FD3: "Ϊ́", 0x1FD6: "Ι͂", 0x1FD7: "Ϊ͂", 0x1FE2: "Ϋ̀",
	0x1FE3: "Ϋ́", 0x1FE4: "Ρ̓", 0x1FE6: "Υ͂", 0x1FE7: "Ϋ͂",
	0x1FF2: "ῺΙ", 0x1FF3: "ΩΙ", 0x1FF4: "ΏΙ", 0x1FF6: "Ω͂",
	0x1FF7: "Ω͂Ι", 0x1FFC: "ΩΙ", 0xFB00: "FF", 0xFB01: "FI",
	0xFB02: "FL", 0xFB03: "FFI", 0xFB04: "FFL", 0xFB05: "ST",
	0xFB06: "ST", 0xFB13: "ՄՆ", 0xFB14: "ՄԵ", 0xFB15: "ՄԻ",
	0xFB16: "ՎՆ", 0xFB17: "ՄԽ",
}

// mbUpper upper cases as PHP's mb_strtoupper: ß is SS, ﬁ is FI
func mbUpper(s string) string {
	special := func(r rune) bool {
		if r < 0xDF {
			return false
		}
		_, ok := upperSpecial[r]
		return ok
	}
	if strings.IndexFunc(s, special) < 0 {
		return strings.ToUpper(s)
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		if u, ok := upperSpecial[r]; ok {
			b.WriteString(u)
		} else {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// mbLower lower cases as PHP's mb_strtolower: İ is i̇, and Σ at the end of
// a word is ς
func mbLower(s string) string {
	if !strings.ContainsAny(s, "İΣ") {
		return strings.ToLower(s)
	}
	var b strings.Builder
	b.Grow(len(s) + 2)
	for i, r := range s {
		switch {
		case r == 'İ':
			b.WriteString("i̇")
		case r == 'Σ' && finalSigma(s, i):
			b.WriteRune('ς')
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// finalSigma reports Unicode's Final_Sigma condition for the Σ at s[i]: a
// cased letter before it and none after it, skipping case ignorables
func finalSigma(s string, i int) bool {
	cased := func(r rune) bool { return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) }
	before := false
	for j := i; j > 0; {
		r, size := utf8.DecodeLastRuneInString(s[:j])
		j -= size
		if !caseIgnorable(r) {
			before = cased(r)
			break
		}
	}
	if !before {
		return false
	}
	for _, r := range s[i+len("Σ"):] {
		if !caseIgnorable(r) {
			return !cased(r)
		}
	}
	return true
}

func (e *CoreExtension) filterTrim(value interface{}, args ...interface{}) (interface{}, error) {
	s := toString(value)

	// Characters to trim (default: whitespace, as PHP's trim) and side
	chars := " \t\n\r\x00\x0B"
	if len(args) == 0 {
		return strings.Trim(s, chars), nil
	}
	if args[0] != nil {
		chars = toString(args[0])
	}
	side := "both"
	if len(args) > 1 {
		side = toString(args[1])
	}

	switch side {
	case "left":
		return strings.TrimLeft(s, chars), nil
	case "right":
		return strings.TrimRight(s, chars), nil
	case "both":
		return strings.Trim(s, chars), nil
	}
	return nil, fmt.Errorf("trim side must be \"left\", \"right\" or \"both\", got %q", side)
}

func (e *CoreExtension) filterRaw(value interface{}, args ...interface{}) (interface{}, error) {
	// Raw just returns the value without any processing
	return value, nil
}

func (e *CoreExtension) filterLength(value interface{}, args ...interface{}) (interface{}, error) {
	return length(value)
}

func (e *CoreExtension) filterJoin(value interface{}, args ...interface{}) (interface{}, error) {
	// Twig joins with an empty string by default
	delimiter := ""
	for _, arg := range args {
		if isArrowFunc(arg) {
			return nil, errArrowString
		}
	}
	if len(args) > 0 && args[0] != nil {
		delimiter = toString(args[0])
	}

	if value == nil {
		return "", nil
	}

	// join(", ", " and ") uses a different delimiter before the last item
	if len(args) > 1 && args[1] != nil {
		var items []interface{}
		eachItem(value, func(_, item interface{}) (bool, error) {
			items = append(items, item)
			return true, nil
		})
		for _, item := range items {
			if isArrowFunc(item) {
				return nil, errArrowString
			}
		}
		if len(items) > 1 {
			var b strings.Builder
			for i, item := range items {
				if i == len(items)-1 {
					b.WriteString(toString(args[1]))
				} else if i > 0 {
					b.WriteString(delimiter)
				}
				b.WriteString(toString(item))
			}
			return b.String(), nil
		}
	}

	return join(value, delimiter)
}

func (e *CoreExtension) filterSplit(value interface{}, args ...interface{}) (interface{}, error) {
	// Default delimiter is whitespace
	delimiter := " "
	limit := -1 // No limit by default

	// Get delimiter from args
	if len(args) > 0 {
		if d, ok := args[0].(string); ok {
			delimiter = d
		}
	}

	// Get limit from args if provided
	if len(args) > 1 {
		switch l := args[1].(type) {
		case int:
			limit = l
		case float64:
			limit = int(l)
		case string:
			if lnum, err := strconv.Atoi(l); err == nil {
				limit = lnum
			}
		}
	}

	s := toString(value)

	// An empty delimiter splits into chunks of limit characters (default 1);
	// an empty string is one empty part, as Twig
	if delimiter == "" {
		if s == "" {
			return []string{""}, nil
		}
		size := limit
		if size < 1 {
			size = 1
		}
		runes := []rune(s)
		parts := make([]string, 0, (len(runes)+size-1)/size)
		for i := 0; i < len(runes); i += size {
			end := i + size
			if end > len(runes) {
				end = len(runes)
			}
			parts = append(parts, string(runes[i:end]))
		}
		return parts, nil
	}

	if limit > 0 {
		return strings.SplitN(s, delimiter, limit), nil
	}

	// As PHP's explode: a limit of 0 is 1, and a negative limit leaves out
	// the last -limit parts
	if len(args) > 1 && args[1] != nil && limit == 0 {
		return []string{s}, nil
	}
	parts := strings.Split(s, delimiter)
	if len(args) > 1 && args[1] != nil && limit < 0 {
		if -limit >= len(parts) {
			return []string{}, nil
		}
		parts = parts[:len(parts)+limit]
	}
	return parts, nil
}

func (e *CoreExtension) filterDate(value interface{}, args ...interface{}) (interface{}, error) {
	var timezone interface{}
	if len(args) > 1 {
		timezone = args[1]
	}
	dt, err := toDateTime(value, timezone)
	if err != nil {
		return nil, err
	}

	// Format string in PHP date() syntax; Twig's default format
	format := "F j, Y H:i"
	if len(args) > 0 {
		if f, ok := args[0].(string); ok {
			format = f
		}
	}

	return formatPHPDate(dt, format), nil
}

// dateLayouts are the date strings the date filter and function parse
var dateLayouts = []string{
	time.RFC3339,
	time.RFC1123,
	time.RFC1123Z,
	time.RFC822,
	time.RFC822Z,
	time.ANSIC,
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
	"2006-01-02",
	"2006-01-02 3pm",
	"2006-01-02 3:04pm",
	"01/02/2006 15:04:05",
	"01/02/2006",
	"2006/01/02 15:04:05",
	"2006/01/02 15:04",
	"2006/01/02",
	"2 January 2006",
	"2 Jan 2006",
	"January 2, 2006",
	"Jan 2, 2006",
}

// unixDate is PHP's "@timestamp" date
var unixDate = regexp.MustCompile(`^@(-?\d+)(?:\.\d*)?$`)

// zoneOffset is a UTC offset written after a date: +0200, +02:00, -05
var zoneOffset = regexp.MustCompile(`^([+-])(\d{2}):?(\d{2})?$`)

// zoneAbbreviations are the offsets, in hours, of the common timezone
// abbreviations PHP takes after a date, in any case: a fixed offset, as PHP
var zoneAbbreviations = map[string]int{
	"UTC": 0, "GMT": 0, "Z": 0, "WET": 0, "WEST": 1, "BST": 1, "CET": 1, "CEST": 2,
	"EET": 2, "EEST": 3, "IST": 2, "MSK": 3, "JST": 9, "AEST": 10,
	"EST": -5, "EDT": -4, "CST": -6, "CDT": -5, "MST": -7, "MDT": -6,
	"PST": -8, "PDT": -7, "AKST": -9, "AKDT": -8, "HST": -10,
}

// parseDateZone parses a date followed by a space and a UTC offset, a
// timezone abbreviation or name ("2020-01-01 10:00 +0200", "... pst",
// "... Europe/Paris"), in that zone
func parseDateZone(s string) (time.Time, bool) {
	i := strings.LastIndexByte(s, ' ')
	if i < 0 {
		return time.Time{}, false
	}
	zone := s[i+1:]
	var loc *time.Location
	if m := zoneOffset.FindStringSubmatch(zone); m != nil {
		hours, _ := strconv.Atoi(m[2])
		minutes, _ := strconv.Atoi(m[3])
		offset := hours*3600 + minutes*60
		if m[1] == "-" {
			offset = -offset
		}
		// Nameless, so that "e" prints it as +02:00
		loc = time.FixedZone("", offset)
	} else if hours, ok := zoneAbbreviations[strings.ToUpper(zone)]; ok {
		loc = time.FixedZone(strings.ToUpper(zone), hours*3600)
	} else if strings.Contains(zone, "/") || zone == strings.ToUpper(zone) {
		l, err := time.LoadLocation(zone)
		if err != nil {
			return time.Time{}, false
		}
		loc = l
	} else {
		return time.Time{}, false
	}
	return parseDateLayouts(s[:i], loc)
}

// toDateTime converts a value to a time as Twig's date converter does:
// null, "" and "now" are the current time, an integer or an integer string a
// Unix timestamp, another string is parsed. The result is in timezone, a
// name, or in the local timezone when it is null; false keeps the date's
// own. A Go time keeps its location unless a timezone is given.
func toDateTime(value, timezone interface{}) (time.Time, error) {
	loc := time.Local
	convert := true
	switch tz := timezone.(type) {
	case nil:
	case bool:
		convert = tz
	case string:
		l, err := time.LoadLocation(tz)
		if err != nil {
			return time.Time{}, fmt.Errorf("unknown timezone %q", tz)
		}
		loc = l
	case *time.Location:
		loc = tz
	default:
		return time.Time{}, fmt.Errorf("invalid timezone %v", tz)
	}

	var dt time.Time
	switch v := value.(type) {
	case nil:
		dt = time.Now()
	case time.Time:
		dt = v
		if dt.IsZero() {
			dt = time.Now()
		}
		if timezone == nil {
			return dt, nil
		}
	case string:
		if v == "" || v == "now" {
			dt = time.Now()
		} else if timestamp, err := strconv.ParseInt(v, 10, 64); err == nil {
			dt = time.Unix(timestamp, 0)
		} else if m := unixDate.FindStringSubmatch(v); m != nil {
			timestamp, _ := strconv.ParseInt(m[1], 10, 64)
			dt = time.Unix(timestamp, 0)
		} else {
			var parsed bool
			dt, parsed = parseDateLayouts(v, loc)
			if !parsed {
				dt, parsed = parseDateZone(v)
			}
			if !parsed {
				// A relative date, as PHP's: "+1 day", "tomorrow", or one
				// after a date: "2020-01-31 +1 day"
				fields := strings.Fields(v)
				for k := len(fields) - 1; k >= 1 && !parsed; k-- {
					if dt, parsed = parseDateLayouts(strings.Join(fields[:k], " "), loc); parsed {
						dt, parsed = modifyDate(dt, strings.Join(fields[k:], " "))
					}
				}
				if !parsed {
					dt, parsed = modifyDate(time.Now().In(loc), v)
				}
				if !parsed {
					return time.Time{}, fmt.Errorf("failed to parse date %q", v)
				}
			}
		}
	case float64:
		dt = time.Unix(int64(v), 0)
	default:
		timestamp, ok := integerOperand(value)
		if !ok {
			return time.Time{}, fmt.Errorf("cannot convert %T to a date", value)
		}
		dt = time.Unix(int64(timestamp), 0)
	}

	if convert {
		dt = dt.In(loc)
	}
	return dt, nil
}

// parseDateLayouts parses s with the first of dateLayouts that fits
func parseDateLayouts(s string, loc *time.Location) (time.Time, bool) {
	for _, layout := range dateLayouts {
		if dt, err := time.ParseInLocation(layout, s, loc); err == nil {
			return dt, true
		}
	}
	return parseOverflowDate(s, loc)
}

// overflowDate matches the dates of dateLayouts PHP takes but they do not: a
// field past its range (a day past its month's end, a month or day of 0, an
// hour of 24, a second of 60), unpadded fields, fractional seconds
var overflowDate = regexp.MustCompile(`^(?:(\d{4})-(\d{1,2})-(\d{1,2})|(\d{1,2})/(\d{1,2})/(\d{4}))(?:[ T](\d{1,2}):(\d{1,2})(?::(\d{1,2})(?:\.(\d+))?)?)?$`)

// parseOverflowDate parses such a date as PHP does: 2020-02-30 is 2020-03-01
func parseOverflowDate(s string, loc *time.Location) (time.Time, bool) {
	m := overflowDate.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	field := func(i int) int {
		n, _ := strconv.Atoi(m[i])
		return n
	}
	year, month, day := field(1), field(2), field(3)
	if m[1] == "" {
		year, month, day = field(6), field(4), field(5)
	}
	hour, minute, second := field(7), field(8), field(9)
	if month > 12 || day > 31 || hour > 24 || minute > 59 || second > 60 {
		return time.Time{}, false
	}
	// The fraction's first 9 digits, in nanoseconds
	nsec, _ := strconv.Atoi((m[10] + "000000000")[:9])
	return time.Date(year, time.Month(month), day, hour, minute, second, nsec, loc), true
}

// filterDateModify moves a date by a relative format, as Twig's date_modify:
// date|date_modify('+1 day')
func (e *CoreExtension) filterDateModify(value interface{}, args ...interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("date_modify filter requires a modifier")
	}
	dt, err := toDateTime(value, nil)
	if err != nil {
		return nil, err
	}
	modified, ok := modifyDate(dt, toString(args[0]))
	if !ok {
		return nil, fmt.Errorf("failed to modify date with %q", toString(args[0]))
	}
	return modified, nil
}

// modifyDate applies PHP's common relative formats to t: "+1 day",
// "-2 weeks 3 hours", "1 month ago", "now", "today", "midnight", "noon",
// "tomorrow" and "yesterday". It reports false for anything else.
func modifyDate(t time.Time, s string) (time.Time, bool) {
	fields := strings.Fields(strings.ToLower(s))
	if len(fields) == 0 {
		return t, false
	}
	midnight := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	}
	add := func(n int, unit string) bool {
		switch strings.TrimSuffix(unit, "s") {
		case "sec", "second":
			t = t.Add(time.Duration(n) * time.Second)
		case "min", "minute":
			t = t.Add(time.Duration(n) * time.Minute)
		case "hour":
			t = t.Add(time.Duration(n) * time.Hour)
		case "day":
			t = t.AddDate(0, 0, n)
		case "week":
			t = t.AddDate(0, 0, 7*n)
		case "fortnight":
			t = t.AddDate(0, 0, 14*n)
		case "month":
			t = t.AddDate(0, n, 0)
		case "year":
			t = t.AddDate(n, 0, 0)
		default:
			return false
		}
		return true
	}
	// A weekday moves to its next day, today included, at midnight; with
	// next, after today; with last or previous, before today
	weekday := func(rel, name string) bool {
		w, ok := weekdays[name]
		if !ok {
			return false
		}
		t = midnight(t)
		if rel == "last" || rel == "previous" {
			d := (int(t.Weekday()) - int(w) + 7) % 7
			if d == 0 {
				d = 7
			}
			t = t.AddDate(0, 0, -d)
			return true
		}
		d := (int(w) - int(t.Weekday()) + 7) % 7
		if d == 0 && rel == "next" {
			d = 7
		}
		t = t.AddDate(0, 0, d)
		return true
	}

	// "first day of" and "last day of" the month that the rest gives: the
	// months are added from its first day, so that they do not overflow
	dayOf := ""
	for i := 0; i+2 < len(fields); i++ {
		if (fields[i] == "first" || fields[i] == "last") && fields[i+1] == "day" && fields[i+2] == "of" {
			dayOf = fields[i]
			fields = append(fields[:i:i], fields[i+3:]...)
			t = time.Date(t.Year(), t.Month(), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
			break
		}
	}

	for i := 0; i < len(fields); i++ {
		switch f := fields[i]; f {
		case "next", "last", "previous", "this":
			if i++; i == len(fields) {
				return t, false
			}
			n := 0
			switch f {
			case "next":
				n = 1
			case "last", "previous":
				n = -1
			}
			if !weekday(f, fields[i]) && !add(n, fields[i]) {
				return t, false
			}
		case "now":
		case "today", "midnight":
			t = midnight(t)
		case "noon":
			t = midnight(t).Add(12 * time.Hour)
		case "tomorrow":
			t = midnight(t).AddDate(0, 0, 1)
		case "yesterday":
			t = midnight(t).AddDate(0, 0, -1)
		default:
			if weekday("", f) {
				continue
			}
			// A number, maybe signed, and its unit: "+1 day" or "+1day"
			end := 0
			if end < len(f) && (f[end] == '+' || f[end] == '-') {
				end++
			}
			for end < len(f) && f[end] >= '0' && f[end] <= '9' {
				end++
			}
			n, err := strconv.Atoi(strings.TrimPrefix(f[:end], "+"))
			if err != nil {
				return t, false
			}
			unit := f[end:]
			if unit == "" {
				if i++; i == len(fields) {
					return t, false
				}
				unit = fields[i]
			}
			if i+1 < len(fields) && fields[i+1] == "ago" {
				n = -n
				i++
			}
			if !add(n, unit) {
				return t, false
			}
		}
	}
	if dayOf == "last" {
		t = t.AddDate(0, 1, -1)
	}
	return t, true
}

// weekdays are the names of the days of the week in relative dates
var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday,
	"mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

func (e *CoreExtension) filterUrlEncode(value interface{}, args ...interface{}) (interface{}, error) {
	// A sequence or mapping becomes a query string, as Twig's url_encode
	// does with PHP's http_build_query
	if isArray(value) {
		var pairs []string
		if err := buildQuery(&pairs, "", value); err != nil {
			return nil, err
		}
		return strings.Join(pairs, "&"), nil
	}

	return rawURLEncode(toString(value)), nil
}

// buildQuery appends the key=value pairs of value as http_build_query:
// nested items are key[sub]=value, null is left out, booleans are 1 and 0
func buildQuery(pairs *[]string, prefix string, value interface{}) error {
	_, err := eachItem(value, func(k, v interface{}) (bool, error) {
		key := toString(k)
		if prefix != "" {
			key = prefix + "[" + key + "]"
		}
		if isArray(v) {
			return true, buildQuery(pairs, key, v)
		}
		switch rv := reflect.ValueOf(v); rv.Kind() {
		case reflect.Invalid:
		case reflect.Bool:
			s := "0"
			if rv.Bool() {
				s = "1"
			}
			*pairs = append(*pairs, rawURLEncode(key)+"="+s)
		default:
			*pairs = append(*pairs, rawURLEncode(key)+"="+rawURLEncode(toString(v)))
		}
		return true, nil
	})
	return err
}

// rawURLEncode encodes s as PHP's rawurlencode (RFC 3986): a space is %20
func rawURLEncode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// Function implementations

func (e *CoreExtension) functionRange(args ...interface{}) (interface{}, error) {
	// range("a", "e"): a range of characters
	if len(args) >= 2 {
		from, ok1 := args[0].(string)
		to, ok2 := args[1].(string)
		if ok1 && ok2 && utf8.RuneCountInString(from) == 1 && utf8.RuneCountInString(to) == 1 {
			_, errFrom := strconv.Atoi(from)
			_, errTo := strconv.Atoi(to)
			if errFrom != nil || errTo != nil {
				step := 1
				if len(args) > 2 {
					s, err := toInt(args[2])
					if err != nil {
						return nil, err
					}
					step = s
				}
				a, _ := utf8.DecodeRuneInString(from)
				b, _ := utf8.DecodeRuneInString(to)
				ints, err := intRange(int(a), int(b), step)
				if err != nil {
					return nil, err
				}
				for i, c := range ints {
					ints[i] = string(rune(c.(int)))
				}
				return ints, nil
			}
		}
	}

	// A fraction in any argument gives a range of floats, as PHP:
	// range(1, 2, 0.5) is 1, 1.5, 2
	for _, arg := range args {
		f, ok := arg.(float64)
		if s, isString := arg.(string); isString {
			f, ok = numericString(s)
		}
		if ok && f != math.Trunc(f) && len(args) <= 3 {
			vals := []float64{0, 0, 1}
			off := 0
			if len(args) == 1 {
				off = 1 // range(end) starts at 0
			}
			for i, a := range args {
				vals[i+off], _ = toFloat64(a)
			}
			return floatRange(vals[0], vals[1], vals[2])
		}
	}

	// Handle different argument counts (1, 2, or 3 args)
	var start, end, step int
	var err error

	switch len(args) {
	case 1:
		// Single argument: range(end) -> range from 0 to end
		start = 0
		end, err = toInt(args[0])
		if err != nil {
			return nil, err
		}
		step = 1
	case 2:
		// Two arguments: range(start, end) -> range from start to end
		start, err = toInt(args[0])
		if err != nil {
			return nil, err
		}
		end, err = toInt(args[1])
		if err != nil {
			return nil, err
		}
		step = 1
	case 3:
		// Three arguments: range(start, end, step)
		start, err = toInt(args[0])
		if err != nil {
			return nil, err
		}
		end, err = toInt(args[1])
		if err != nil {
			return nil, err
		}
		step, err = toInt(args[2])
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("range function requires 1-3 arguments")
	}

	return intRange(start, end, step)
}

// intRange returns the integers from start to end inclusive, as PHP's
// range: the sign of step is ignored and the range counts down when start
// is greater than end.
func intRange(start, end, step int) ([]interface{}, error) {
	if step == 0 {
		return nil, errors.New("step cannot be zero")
	}
	if step < 0 {
		step = -step
	}

	result := make([]interface{}, 0, abs(end-start)/step+1)
	if start <= end {
		for i := start; i <= end; i += step {
			result = append(result, i)
		}
	} else {
		for i := start; i >= end; i -= step {
			result = append(result, i)
		}
	}
	return result, nil
}

// floatRange is intRange for floats: start, start+step, ... up to end
func floatRange(start, end, step float64) ([]interface{}, error) {
	step = math.Abs(step)
	if step == 0 {
		return nil, errors.New("step cannot be zero")
	}
	if end < start {
		step = -step
	}
	// The epsilon keeps end when (end-start)/step is just under a whole number
	n := int(math.Floor((end-start)/step+1e-9)) + 1
	result := make([]interface{}, n)
	for i := range result {
		result[i] = start + float64(i)*step
	}
	return result, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (e *CoreExtension) functionDate(args ...interface{}) (interface{}, error) {
	var value, timezone interface{}
	if len(args) > 0 {
		value = args[0]
	}
	if len(args) > 1 {
		timezone = args[1]
	}
	dt, err := toDateTime(value, timezone)
	if err != nil {
		return nil, err
	}
	return dt, nil
}

// functionRandom works as Twig's random(values, max): with no values a
// number from 0 through max, or 2147483647; with a number n one from 0
// through n (n through 0 when n < 0), or from n through max; else a random
// character of a string or item of a sequence or mapping
func (e *CoreExtension) functionRandom(args ...interface{}) (interface{}, error) {
	var values, maxArg interface{}
	if len(args) > 0 {
		values = args[0]
	}
	if len(args) > 1 {
		maxArg = args[1]
	}

	between := func(min int) (interface{}, error) {
		max := 0
		if maxArg != nil {
			var err error
			if max, err = toInt(maxArg); err != nil {
				return nil, err
			}
		} else if min > 0 {
			min, max = 0, min
		}
		if max < min {
			return nil, errors.New("random: max must be greater than or equal to min")
		}
		return min + rand.Intn(max-min+1), nil
	}

	if values == nil {
		if maxArg == nil {
			return int(rand.Int31()), nil
		}
		return between(0)
	}

	if n, ok := phpNumber(values); ok {
		min, _ := toInt(n)
		return between(min)
	}

	if s, ok := values.(string); ok {
		if s == "" {
			return "", nil
		}
		chars := []rune(s)
		return string(chars[rand.Intn(len(chars))]), nil
	}

	var items []interface{}
	if _, err := eachItem(values, func(_, v interface{}) (bool, error) {
		items = append(items, v)
		return true, nil
	}); err != nil {
		return values, nil
	}
	if len(items) == 0 {
		return nil, errors.New("the random function cannot pick from an empty sequence/mapping")
	}
	return items[rand.Intn(len(items))], nil
}

func (e *CoreExtension) functionMax(args ...interface{}) (interface{}, error) {
	return extreme("max", 1, args)
}

func (e *CoreExtension) functionMin(args ...interface{}) (interface{}, error) {
	return extreme("min", -1, args)
}

// extreme returns the item of args, or of its one sequence or mapping, that
// compares as sign (1 for max, -1 for min) to the others, as PHP's max and
// min: max('a', 'b') is 'b', max({a: 3, b: 5}) is 5, max(1, '2') is '2'
func extreme(name string, sign int, args []interface{}) (interface{}, error) {
	if len(args) == 1 {
		var items []interface{}
		if _, err := eachItem(args[0], func(_, v interface{}) (bool, error) {
			items = append(items, v)
			return true, nil
		}); err != nil {
			return nil, fmt.Errorf("%s(): argument #1 ($value) must be of type array, %T given", name, args[0])
		}
		args = items
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("%s function requires at least one argument", name)
	}
	best := args[0]
	for _, arg := range args[1:] {
		if phpCompare(arg, best) == sign {
			best = arg
		}
	}
	return best, nil
}

func (e *CoreExtension) functionDump(args ...interface{}) (interface{}, error) {
	if len(args) == 0 {
		return "", nil
	}

	var result strings.Builder
	for i, arg := range args {
		if i > 0 {
			result.WriteString(", ")
		}
		result.WriteString(fmt.Sprintf("%#v", arg))
	}

	return result.String(), nil
}

// phpConstants are the PHP constants constant() knows: the json_encode flags
// it honours, the date formats and PHP's numeric limits
var phpConstants = map[string]interface{}{
	"PHP_EOL":                "\n",
	"PHP_INT_MAX":            math.MaxInt64,
	"PHP_INT_MIN":            math.MinInt64,
	"PHP_INT_SIZE":           8,
	"PHP_FLOAT_EPSILON":      math.Nextafter(1, 2) - 1,
	"PHP_FLOAT_MAX":          math.MaxFloat64,
	"PHP_FLOAT_MIN":          2.2250738585072014e-308,
	"PHP_FLOAT_DIG":          15,
	"M_PI":                   math.Pi,
	"M_E":                    math.E,
	"JSON_HEX_TAG":           jsonHexTag,
	"JSON_HEX_AMP":           jsonHexAmp,
	"JSON_HEX_APOS":          jsonHexApos,
	"JSON_HEX_QUOT":          jsonHexQuot,
	"JSON_UNESCAPED_SLASHES": jsonUnescapedSlashes,
	"JSON_PRETTY_PRINT":      jsonPrettyPrint,
	"JSON_UNESCAPED_UNICODE": jsonUnescapedUnicode,
	"DATE_ATOM":              `Y-m-d\TH:i:sP`,
	"DATE_COOKIE":            "l, d-M-Y H:i:s T",
	"DATE_ISO8601":           `Y-m-d\TH:i:sO`,
	"DATE_RFC822":            "D, d M y H:i:s O",
	"DATE_RFC850":            "l, d-M-y H:i:s T",
	"DATE_RFC1036":           "D, d M y H:i:s O",
	"DATE_RFC1123":           "D, d M Y H:i:s O",
	"DATE_RFC2822":           "D, d M Y H:i:s O",
	"DATE_RFC3339":           `Y-m-d\TH:i:sP`,
	"DATE_RFC3339_EXTENDED":  `Y-m-d\TH:i:s.vP`,
	"DATE_RSS":               "D, d M Y H:i:s O",
	"DATE_W3C":               `Y-m-d\TH:i:sP`,
}

// functionConstant is Twig's constant(name): the value of a PHP constant
// in phpConstants; a class constant (an object argument) has no Go form
func (e *CoreExtension) functionConstant(args ...interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("constant function requires a name")
	}
	if len(args) > 1 && args[1] != nil {
		return nil, errors.New("constant function: class constants are not supported")
	}
	name := toString(args[0])
	if v, ok := phpConstants[name]; ok {
		return v, nil
	}
	return nil, fmt.Errorf("constant %q is undefined", name)
}

// constantDefined is constant(name) is defined: whether constant() knows
// the name, as Twig's defined(name)
func (ctx *RenderContext) constantDefined(call *FunctionNode) (bool, error) {
	args, err := ctx.evaluateArgs(call.args, false)
	if err != nil {
		return false, err
	}
	if len(args) == 0 || len(args) > 1 && args[1] != nil {
		_, err := (*CoreExtension)(nil).functionConstant(args...)
		return false, err
	}
	_, ok := phpConstants[toString(args[0])]
	return ok, nil
}

// Test implementations

func (e *CoreExtension) testDefined(value interface{}, args ...interface{}) (bool, error) {
	// If the value is nil, it's not defined
	if value == nil {
		return false, nil
	}

	// Default case: the value exists
	return true, nil
}

func (e *CoreExtension) testEmpty(value interface{}, args ...interface{}) (bool, error) {
	return isEmptyValue(value), nil
}

func (e *CoreExtension) testNull(value interface{}, args ...interface{}) (bool, error) {
	return value == nil, nil
}

func (e *CoreExtension) testEven(value interface{}, args ...interface{}) (bool, error) {
	i, err := toInt(value)
	if err != nil {
		return false, err
	}
	return i%2 == 0, nil
}

func (e *CoreExtension) testOdd(value interface{}, args ...interface{}) (bool, error) {
	i, err := toInt(value)
	if err != nil {
		return false, err
	}
	return i%2 != 0, nil
}

func (e *CoreExtension) testIterable(value interface{}, args ...interface{}) (bool, error) {
	// A string is not iterable, as in Twig
	if reflect.ValueOf(value).Kind() == reflect.String {
		return false, nil
	}
	return isIterable(value), nil
}

// testSequence reports whether the value is a list: a slice or an array
func (e *CoreExtension) testSequence(value interface{}, args ...interface{}) (bool, error) {
	array, list := phpArrayKind(value)
	return array && list, nil
}

// testMapping reports whether the value is a hash whose keys are not
// 0, 1, 2... in order, or an object (a struct), as Twig
func (e *CoreExtension) testMapping(value interface{}, args ...interface{}) (bool, error) {
	if array, list := phpArrayKind(value); array {
		return !list, nil
	}
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	return v.Kind() == reflect.Struct, nil
}

// phpArrayKind reports whether a value is a PHP array (a slice, an array, a
// Hash or a map) and whether it is a list (array_is_list): its keys are
// 0, 1, 2... in order, so an empty hash is a list
func phpArrayKind(value interface{}) (array, list bool) {
	if h, ok := value.(*Hash); ok {
		i := 0
		h.Each(func(k string, _ interface{}) bool {
			if k != strconv.Itoa(i) {
				return false
			}
			i++
			return true
		})
		return true, i == h.Len()
	}
	if value == nil {
		return false, false
	}
	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.Slice, reflect.Array:
		return true, true
	case reflect.Map:
		return true, v.Len() == 0
	}
	return false, false
}

// testTrue is Twig's true test: whether the value is true in a condition
func (e *CoreExtension) testTrue(value interface{}, args ...interface{}) (bool, error) {
	return toBool(value), nil
}

func (e *CoreExtension) testSameAs(value interface{}, args ...interface{}) (bool, error) {
	if len(args) == 0 {
		return false, errors.New("same as test requires an argument")
	}
	return identical(value, args[0]), nil
}

// identical is PHP's ===: the same type and value; sequences and mappings
// are compared item by item, as == panics on them
func identical(a, b interface{}) bool {
	if a == nil || b == nil {
		return a == b
	}
	if x, ok := phpNumber(a); ok {
		y, ok := phpNumber(b)
		return ok && x == y
	}
	t := reflect.TypeOf(a)
	if t != reflect.TypeOf(b) {
		return false
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Map, reflect.Array, reflect.Struct:
		return reflect.DeepEqual(a, b)
	}
	if _, ok := a.(*Hash); ok {
		// The same entries in the same order, as PHP's === on arrays
		return reflect.DeepEqual(a, b)
	}
	return t.Comparable() && a == b
}

// phpNumber gives a Go integer of any kind as int64 and a float as float64,
// as PHP has one int and one float type
func phpNumber(v interface{}) (interface{}, bool) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return int64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}
	return nil, false
}

func (e *CoreExtension) testDivisibleBy(value interface{}, args ...interface{}) (bool, error) {
	if len(args) == 0 {
		return false, errors.New("divisible by test requires a divisor argument")
	}

	dividend, err := toInt(value)
	if err != nil {
		return false, err
	}

	divisor, err := toInt(args[0])
	if err != nil {
		return false, err
	}

	if divisor == 0 {
		return false, errors.New("division by zero")
	}

	return dividend%divisor == 0, nil
}

// testConstant is Twig's "is constant(name)": the value is identical (===)
// to the constant
func (e *CoreExtension) testConstant(value interface{}, args ...interface{}) (bool, error) {
	c, err := e.functionConstant(args...)
	if err != nil {
		return false, err
	}
	return identical(value, c), nil
}

func (e *CoreExtension) testEqualTo(value interface{}, args ...interface{}) (bool, error) {
	if len(args) == 0 {
		return false, errors.New("equalto test requires an argument")
	}

	// Get the comparison value
	compareWith := args[0]

	// Convert to strings and compare
	str1 := toString(value)
	str2 := toString(compareWith)

	return str1 == str2, nil
}

func (e *CoreExtension) testStartsWith(value interface{}, args ...interface{}) (bool, error) {
	if len(args) == 0 {
		return false, errors.New("starts_with test requires a prefix argument")
	}

	// Convert to strings
	str := toString(value)
	prefix := toString(args[0])

	return strings.HasPrefix(str, prefix), nil
}

func (e *CoreExtension) testEndsWith(value interface{}, args ...interface{}) (bool, error) {
	if len(args) == 0 {
		return false, errors.New("ends_with test requires a suffix argument")
	}

	// Convert to strings
	str := toString(value)
	suffix := toString(args[0])

	return strings.HasSuffix(str, suffix), nil
}

func (e *CoreExtension) testMatches(value interface{}, args ...interface{}) (bool, error) {
	if len(args) == 0 {
		return false, errors.New("matches test requires a pattern argument")
	}

	// Convert to strings
	str := toString(value)
	pattern := toString(args[0])

	// Remove any surrounding slashes (Twig style pattern) if present
	if len(pattern) >= 2 && pattern[0] == '/' && pattern[len(pattern)-1] == '/' {
		pattern = pattern[1 : len(pattern)-1]
	}

	// Compile the regex
	regex, err := regexp.Compile(pattern)
	if err != nil {
		return false, fmt.Errorf("invalid regular expression: %s", err)
	}

	return regex.MatchString(str), nil
}

// Operator implementations

func (e *CoreExtension) operatorIn(left, right interface{}) (interface{}, error) {
	if !isIterable(right) {
		return false, errors.New("right operand must be iterable")
	}

	return contains(right, left)
}

func (e *CoreExtension) operatorNotIn(left, right interface{}) (interface{}, error) {
	if !isIterable(right) {
		return false, errors.New("right operand must be iterable")
	}

	result, err := contains(right, left)
	if err != nil {
		return false, err
	}

	return !result, nil
}

func (e *CoreExtension) operatorIs(left, right interface{}) (interface{}, error) {
	// Special case for "is defined" test
	if testName, ok := right.(string); ok && testName == "defined" {
		// The actual check happens in the evaluateExpression method
		// This just returns true to indicate we're handling it
		return true, nil
	}

	// For all other cases, do simple equality check
	return left == right, nil
}

func (e *CoreExtension) operatorIsNot(left, right interface{}) (interface{}, error) {
	// The 'is not' operator is the negation of 'is'
	equal, err := e.operatorIs(left, right)
	if err != nil {
		return false, err
	}

	return !(equal.(bool)), nil
}

// toBool converts a value to a boolean as PHP does: "0" is false too
func toBool(value interface{}) bool {
	if value == nil {
		return false
	}

	switch v := value.(type) {
	case bool:
		return v
	case int:
		return v != 0
	case float64:
		return v != 0
	case string:
		return v != "" && v != "0"
	case []interface{}:
		return len(v) > 0
	case map[string]interface{}:
		return len(v) > 0
	case *Hash:
		return v.Len() > 0
	}

	// Try reflection for other types
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() != 0
	case reflect.String:
		return rv.String() != "" && rv.String() != "0"
	case reflect.Array, reflect.Slice, reflect.Map:
		return rv.Len() > 0
	case reflect.Pointer, reflect.Interface:
		return !rv.IsNil()
	}

	// Default to true for other non-nil values
	return true
}

// operatorNot implements the 'not' operator
func (e *CoreExtension) operatorNot(left, right interface{}) (interface{}, error) {
	// Special case for "not defined" test
	if testName, ok := right.(string); ok && testName == "defined" {
		// The actual check happens during evaluation in RenderContext
		// This just returns true to indicate we're handling it
		return true, nil
	}

	// For all other cases, just negate the boolean value of the right operand
	return !toBool(right), nil
}

func (e *CoreExtension) operatorMatches(left, right interface{}) (interface{}, error) {
	// Convert to strings
	str := toString(left)
	pattern := toString(right)

	// Compile the regex
	regex, err := regexp.Compile(pattern)
	if err != nil {
		return false, fmt.Errorf("invalid regular expression: %s", err)
	}

	return regex.MatchString(str), nil
}

func (e *CoreExtension) operatorStartsWith(left, right interface{}) (interface{}, error) {
	// Convert to strings
	str := toString(left)
	prefix := toString(right)

	return strings.HasPrefix(str, prefix), nil
}

func (e *CoreExtension) operatorEndsWith(left, right interface{}) (interface{}, error) {
	// Convert to strings
	str := toString(left)
	suffix := toString(right)

	return strings.HasSuffix(str, suffix), nil
}

// Helper functions

// isEmptyValue implements Twig's empty test: null, false, an empty string
// and an empty array or map are empty; numbers, including 0, are not.
func isEmptyValue(v interface{}) bool {
	if v == nil {
		return true
	}

	switch value := v.(type) {
	case string:
		return value == ""
	case bool:
		return !value
	case []interface{}:
		return len(value) == 0
	case map[string]interface{}:
		return len(value) == 0
	case *Hash:
		return value.Len() == 0
	}

	// Use reflection for other types
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Slice, reflect.Map:
		return rv.Len() == 0
	case reflect.Bool:
		return !rv.Bool()
	case reflect.String:
		return rv.String() == ""
	case reflect.Ptr, reflect.Interface:
		if rv.IsNil() {
			return true
		}
	}

	// As Twig's for an object: a Stringable is empty when its string is
	if s, ok := v.(fmt.Stringer); ok {
		return s.String() == ""
	}
	return false
}

func isIterable(v interface{}) bool {
	if v == nil {
		return false
	}

	switch v.(type) {
	case string, []interface{}, map[string]interface{}, *Hash:
		return true
	}

	// Use reflection for other types
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Slice, reflect.Map, reflect.String:
		return true
	}

	return false
}

func length(v interface{}) (int, error) {
	if v == nil {
		return 0, nil
	}

	switch value := v.(type) {
	case string:
		return utf8.RuneCountInString(value), nil
	case []interface{}:
		return len(value), nil
	case map[string]interface{}:
		return len(value), nil
	case *Hash:
		return value.Len(), nil
	}

	// Use reflection for other types
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String:
		return utf8.RuneCountInString(rv.String()), nil
	case reflect.Array, reflect.Slice, reflect.Map:
		return rv.Len(), nil
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		// A scalar's length is that of its string, as Twig: 123|length is 3
		var ctx *RenderContext // its conversions use no render state
		return utf8.RuneCountInString(ctx.ToString(v)), nil
	case reflect.Ptr, reflect.Interface:
		if rv.IsNil() {
			return 0, nil
		}
	}

	// As Twig's for an object: a Stringable's string length, else 1. A date
	// is PHP's DateTime, which is not Stringable
	switch v.(type) {
	case time.Time, *time.Time:
		return 1, nil
	}
	if s, ok := v.(fmt.Stringer); ok {
		return utf8.RuneCountInString(s.String()), nil
	}
	return 1, nil
}

// scalarString returns a number's or a bool's string, as PHP's (string): the
// string filters take a scalar as its string, as Twig (12345|first is 1)
func scalarString(v interface{}) (string, bool) {
	switch reflect.ValueOf(v).Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		var ctx *RenderContext // its conversions use no render state
		return ctx.ToString(v), true
	}
	return "", false
}

// toSlice returns the items of a slice or array, or nil for other values
func toSlice(v interface{}) []interface{} {
	switch s := v.(type) {
	case []interface{}:
		return s
	case nil:
		return nil
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil
	}
	items := make([]interface{}, rv.Len())
	for i := range items {
		items[i] = rv.Index(i).Interface()
	}
	return items
}

// join joins the items of a sequence, or the values of a mapping in key
// order
func join(v interface{}, delimiter string) (string, error) {
	switch value := v.(type) {
	case nil:
		return "", nil
	case string:
		return value, nil
	case []string:
		return strings.Join(value, delimiter), nil
	}

	var b strings.Builder
	first, arrow := true, false
	_, err := eachItem(v, func(_, item interface{}) (bool, error) {
		if isArrowFunc(item) {
			arrow = true
			return false, nil
		}
		if !first {
			b.WriteString(delimiter)
		}
		first = false
		b.WriteString(toString(item))
		return true, nil
	})
	if arrow {
		return "", errArrowString
	}
	if err != nil {
		// Not iterable: a scalar joins to itself
		return toString(v), nil
	}
	return b.String(), nil
}

func contains(container, item interface{}) (bool, error) {
	if container == nil {
		return false, nil
	}

	itemStr := toString(item)

	// Handle different container types
	switch c := container.(type) {
	case string:
		return strings.Contains(c, itemStr), nil
	case []interface{}:
		for _, v := range c {
			if toString(v) == itemStr {
				return true, nil
			}
		}
	case map[string]interface{}:
		for _, v := range c {
			if toString(v) == itemStr {
				return true, nil
			}
		}
	case *Hash:
		// Its values, as the in operator
		found := false
		c.Each(func(_ string, v interface{}) bool {
			found = toString(v) == itemStr
			return !found
		})
		return found, nil
	default:
		// Try reflection for other types
		rv := reflect.ValueOf(container)
		switch rv.Kind() {
		case reflect.String:
			return strings.Contains(rv.String(), itemStr), nil
		case reflect.Array, reflect.Slice:
			for i := 0; i < rv.Len(); i++ {
				if toString(rv.Index(i).Interface()) == itemStr {
					return true, nil
				}
			}
		case reflect.Map:
			iter := rv.MapRange()
			for iter.Next() {
				if toString(iter.Value().Interface()) == itemStr {
					return true, nil
				}
			}
		}
	}

	return false, nil
}

func toString(v interface{}) string {
	if v == nil {
		return ""
	}

	switch val := v.(type) {
	case string:
		return val
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return formatFloat(val)
	case bool:
		// As PHP: true is "1", false is ""
		if val {
			return "1"
		}
		return ""
	case []byte:
		return string(val)
	case fmt.Stringer:
		return val.String()
	}

	if isArray(v) {
		return "Array"
	}
	return fmt.Sprintf("%v", v)
}

// isArray reports whether v is a sequence or a hash, which PHP converts to
// the string "Array"
func isArray(v interface{}) bool {
	if _, ok := v.(*Hash); ok {
		return true
	}
	switch reflect.ValueOf(v).Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return true
	}
	return false
}

func toInt(v interface{}) (int, error) {
	if v == nil {
		return 0, errors.New("cannot convert nil to int")
	}

	switch val := v.(type) {
	case int:
		return val, nil
	case int64:
		return int(val), nil
	case float64:
		return int(val), nil
	case string:
		i, err := strconv.Atoi(val)
		if err != nil {
			return 0, err
		}
		return i, nil
	case bool:
		if val {
			return 1, nil
		}
		return 0, nil
	}

	return 0, fmt.Errorf("cannot convert %T to int", v)
}

func toFloat64(v interface{}) (float64, error) {
	if v == nil {
		return 0, errors.New("cannot convert nil to float64")
	}

	switch val := v.(type) {
	case float64:
		return val, nil
	case float32:
		return float64(val), nil
	case int:
		return float64(val), nil
	case int8:
		return float64(val), nil
	case int16:
		return float64(val), nil
	case int32:
		return float64(val), nil
	case int64:
		return float64(val), nil
	case uint:
		return float64(val), nil
	case uint8:
		return float64(val), nil
	case uint16:
		return float64(val), nil
	case uint32:
		return float64(val), nil
	case uint64:
		return float64(val), nil
	case string:
		f, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return 0, err
		}
		return f, nil
	case bool:
		if val {
			return 1, nil
		}
		return 0, nil
	}

	return 0, fmt.Errorf("cannot convert %T to float64", v)
}

// localZoneName is the IANA name of Go's Local timezone: from TZ, or from
// the /etc/localtime link; "" when it is not known.
var localZoneName = func() string {
	name, ok := os.LookupEnv("TZ")
	if ok && name == "" {
		return "UTC"
	}
	if !ok {
		name, _ = os.Readlink("/etc/localtime")
	}
	name = strings.TrimPrefix(name, ":")
	if i := strings.LastIndex(name, "zoneinfo/"); i >= 0 {
		name = name[i+len("zoneinfo/"):]
	}
	if strings.HasPrefix(name, "/") {
		return ""
	}
	return name
}()

// zoneIdentifier is t's timezone as PHP's "e" prints it: its IANA name, or
// its offset as +hh:mm for a fixed offset or an unknown local zone.
func zoneIdentifier(t time.Time) string {
	name := t.Location().String()
	if name == "Local" {
		name = localZoneName
	}
	if name == "" {
		return t.Format("-07:00")
	}
	return name
}

// formatPHPDate formats t with a PHP date() format string, as Twig's date
// filter does. A backslash makes the next character literal; characters
// that are not format codes are copied as they are.
func formatPHPDate(t time.Time, format string) string {
	var b strings.Builder
	b.Grow(len(format) * 2)

	pad2 := func(n int) {
		if n < 10 {
			b.WriteByte('0')
		}
		b.WriteString(strconv.Itoa(n))
	}

	for i := 0; i < len(format); i++ {
		c := format[i]
		switch c {
		case '\\':
			if i+1 < len(format) {
				i++
				b.WriteByte(format[i])
			}
		// Day
		case 'd':
			pad2(t.Day())
		case 'D':
			b.WriteString(t.Weekday().String()[:3])
		case 'j':
			b.WriteString(strconv.Itoa(t.Day()))
		case 'l':
			b.WriteString(t.Weekday().String())
		case 'N':
			wd := int(t.Weekday())
			if wd == 0 {
				wd = 7
			}
			b.WriteString(strconv.Itoa(wd))
		case 'S':
			b.WriteString(ordinalSuffix(t.Day()))
		case 'w':
			b.WriteString(strconv.Itoa(int(t.Weekday())))
		case 'z':
			b.WriteString(strconv.Itoa(t.YearDay() - 1))
		// Week
		case 'W':
			_, week := t.ISOWeek()
			pad2(week)
		// Month
		case 'F':
			b.WriteString(t.Month().String())
		case 'm':
			pad2(int(t.Month()))
		case 'M':
			b.WriteString(t.Month().String()[:3])
		case 'n':
			b.WriteString(strconv.Itoa(int(t.Month())))
		case 't':
			b.WriteString(strconv.Itoa(time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()))
		// Year
		case 'L':
			y := t.Year()
			if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		case 'o':
			year, _ := t.ISOWeek()
			b.WriteString(strconv.Itoa(year))
		case 'Y':
			b.WriteString(t.Format("2006"))
		case 'y':
			b.WriteString(t.Format("06"))
		case 'x', 'X':
			y := t.Year()
			if y < 0 {
				b.WriteByte('-')
				y = -y
			} else if c == 'X' || y >= 10000 {
				b.WriteByte('+')
			}
			s := strconv.Itoa(y)
			b.WriteString(strings.Repeat("0", 4-min(len(s), 4)) + s)
		// Time
		case 'a':
			b.WriteString(t.Format("pm"))
		case 'A':
			b.WriteString(t.Format("PM"))
		case 'B':
			// Swatch Internet time, as PHP: beats of the day in UTC+1
			beat := (t.Unix()%86400 + 3600) * 10
			if beat < 0 {
				beat += 864000
			}
			beat /= 864
			s := strconv.FormatInt(beat%1000, 10)
			b.WriteString(strings.Repeat("0", 3-len(s)) + s)
		case 'g':
			b.WriteString(t.Format("3"))
		case 'G':
			b.WriteString(strconv.Itoa(t.Hour()))
		case 'h':
			b.WriteString(t.Format("03"))
		case 'H':
			pad2(t.Hour())
		case 'i':
			pad2(t.Minute())
		case 's':
			pad2(t.Second())
		case 'u':
			// Go formats a fraction only after a dot
			b.WriteString(t.Format(".000000")[1:])
		case 'v':
			b.WriteString(t.Format(".000")[1:])
		// Timezone
		case 'e':
			b.WriteString(zoneIdentifier(t))
		case 'I':
			if t.IsDST() {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		case 'O':
			b.WriteString(t.Format("-0700"))
		case 'P':
			b.WriteString(t.Format("-07:00"))
		case 'p':
			b.WriteString(t.Format("Z07:00"))
		case 'T':
			b.WriteString(t.Format("MST"))
		case 'Z':
			_, offset := t.Zone()
			b.WriteString(strconv.Itoa(offset))
		// Full date/time
		case 'c':
			b.WriteString(t.Format("2006-01-02T15:04:05-07:00"))
		case 'r':
			b.WriteString(t.Format("Mon, 02 Jan 2006 15:04:05 -0700"))
		case 'U':
			b.WriteString(strconv.FormatInt(t.Unix(), 10))
		default:
			b.WriteByte(c)
		}
	}

	return b.String()
}

// ordinalSuffix returns the English ordinal suffix for a day of the month
func ordinalSuffix(day int) string {
	if day >= 11 && day <= 13 {
		return "th"
	}
	switch day % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}

// Additional filter implementations

func (e *CoreExtension) filterCapitalize(value interface{}, args ...interface{}) (interface{}, error) {
	s := toString(value)
	if s == "" {
		return "", nil
	}

	// As Twig: the first character upper case, all the others lower case
	_, size := utf8.DecodeRuneInString(s)
	return mbUpper(s[:size]) + mbLower(s[size:]), nil
}

// filterTitle implements a title case filter (similar to capitalize but for all words)
func (e *CoreExtension) filterTitle(value interface{}, args ...interface{}) (interface{}, error) {
	s := toString(value)
	if s == "" {
		return "", nil
	}

	// As PHP's mb_convert_case TITLE: a letter is title cased unless the
	// last character before it that is not case ignorable is cased
	var b strings.Builder
	b.Grow(len(s))
	afterCased := false
	for i, r := range s {
		switch {
		case !afterCased:
			if t, ok := titleSpecial[r]; ok {
				b.WriteString(t)
			} else {
				b.WriteRune(unicode.ToTitle(r))
			}
		case r == 'İ':
			b.WriteString("i̇")
		case r == 'Σ' && finalSigma(s, i):
			b.WriteRune('ς')
		default:
			b.WriteRune(unicode.ToLower(r))
		}
		if !caseIgnorable(r) {
			afterCased = unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
		}
	}
	return b.String(), nil
}

// titleSpecial is Unicode's SpecialCasing title case mappings to more than
// one character, which PHP's mb_convert_case uses and Go's ToTitle does not
var titleSpecial = map[rune]string{
	0xDF: "Ss", 0x149: "ʼN", 0x1F0: "J̌", 0x390: "Ϊ́",
	0x3B0: "Ϋ́", 0x587: "Եւ", 0x1E96: "H̱", 0x1E97: "T̈",
	0x1E98: "W̊", 0x1E99: "Y̊", 0x1E9A: "Aʾ", 0x1F50: "Υ̓",
	0x1F52: "Υ̓̀", 0x1F54: "Υ̓́", 0x1F56: "Υ̓͂", 0x1FB2: "Ὰͅ",
	0x1FB4: "Άͅ", 0x1FB6: "Α͂", 0x1FB7: "ᾼ͂", 0x1FC2: "Ὴͅ",
	0x1FC4: "Ήͅ", 0x1FC6: "Η͂", 0x1FC7: "ῌ͂", 0x1FD2: "Ϊ̀",
	0x1FD3: "Ϊ́", 0x1FD6: "Ι͂", 0x1FD7: "Ϊ͂", 0x1FE2: "Ϋ̀",
	0x1FE3: "Ϋ́", 0x1FE4: "Ρ̓", 0x1FE6: "Υ͂", 0x1FE7: "Ϋ͂",
	0x1FF2: "Ὼͅ", 0x1FF4: "Ώͅ", 0x1FF6: "Ω͂", 0x1FF7: "ῼ͂",
	0xFB00: "Ff", 0xFB01: "Fi", 0xFB02: "Fl", 0xFB03: "Ffi",
	0xFB04: "Ffl", 0xFB05: "St", 0xFB06: "St", 0xFB13: "Մն",
	0xFB14: "Մե", 0xFB15: "Մի", 0xFB16: "Վն", 0xFB17: "Մխ",
}

// caseIgnorable reports Unicode's Case_Ignorable: marks, format
// characters, modifiers, and the apostrophes, period and colon inside words
func caseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', '^', '`', 0xB7, 0x2018, 0x2019, 0x2024, 0x2027:
		return true
	}
	return r > 0x7f && unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// filterFirst is Twig's first: an empty array's is false (PHP's current()),
// null's is the empty string
func (e *CoreExtension) filterFirst(value interface{}, args ...interface{}) (interface{}, error) {
	if value == nil {
		return "", nil
	}

	switch v := value.(type) {
	case string:
		if _, size := utf8.DecodeRuneInString(v); size > 0 {
			return v[:size], nil
		}
		return "", nil
	case []interface{}:
		if len(v) > 0 {
			return v[0], nil
		}
		return false, nil
	case *Hash:
		if v.Len() > 0 {
			return v.entries[0].value, nil
		}
		return false, nil
	}

	// Try reflection for other types
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		s := rv.String()
		if _, size := utf8.DecodeRuneInString(s); size > 0 {
			return s[:size], nil
		}
		return "", nil
	case reflect.Array, reflect.Slice:
		if rv.Len() > 0 {
			return rv.Index(0).Interface(), nil
		}
		return false, nil
	case reflect.Map:
		// In key order, as a for loop iterates it
		if keys := sortedMapKeys(rv); len(keys) > 0 {
			return rv.MapIndex(keys[0]).Interface(), nil
		}
		return false, nil
	}

	if s, ok := scalarString(value); ok {
		return e.filterFirst(s)
	}
	return nil, fmt.Errorf("cannot get first element of %T", value)
}

// filterLast is Twig's last, with first's empty results
func (e *CoreExtension) filterLast(value interface{}, args ...interface{}) (interface{}, error) {
	if value == nil {
		return "", nil
	}

	switch v := value.(type) {
	case string:
		if _, size := utf8.DecodeLastRuneInString(v); size > 0 {
			return v[len(v)-size:], nil
		}
		return "", nil
	case []interface{}:
		if len(v) > 0 {
			return v[len(v)-1], nil
		}
		return false, nil
	case *Hash:
		if v.Len() > 0 {
			return v.entries[v.Len()-1].value, nil
		}
		return false, nil
	}

	// Try reflection for other types
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		s := rv.String()
		if _, size := utf8.DecodeLastRuneInString(s); size > 0 {
			return s[len(s)-size:], nil
		}
		return "", nil
	case reflect.Array, reflect.Slice:
		if rv.Len() > 0 {
			return rv.Index(rv.Len() - 1).Interface(), nil
		}
		return false, nil
	case reflect.Map:
		if keys := sortedMapKeys(rv); len(keys) > 0 {
			return rv.MapIndex(keys[len(keys)-1]).Interface(), nil
		}
		return false, nil
	}

	if s, ok := scalarString(value); ok {
		return e.filterLast(s)
	}
	return nil, fmt.Errorf("cannot get last element of %T", value)
}

func (e *CoreExtension) filterReverse(value interface{}, args ...interface{}) (interface{}, error) {
	if value == nil {
		return nil, nil
	}

	switch v := value.(type) {
	case string:
		// Reverse string
		runes := []rune(v)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes), nil
	}

	// A sequence or mapping, as PHP's array_reverse: string keys stay, and
	// integer keys are numbered again unless preserve_keys
	if keys, values, err := entries(value); err == nil {
		preserveKeys := len(args) > 0 && toBool(args[0])
		reversedValues := make([]interface{}, len(values))
		for i := range values {
			reversedValues[i] = values[len(values)-1-i]
		}
		if keys == nil && !preserveKeys {
			return reversedValues, nil
		}
		reversedKeys := make([]string, len(values))
		next := 0
		for i := range values {
			k := entryKey(keys, len(values)-1-i)
			if _, isInt := seqIndex(k); isInt && !preserveKeys {
				k = strconv.Itoa(next)
				next++
			}
			reversedKeys[i] = k
		}
		return phpArray(reversedKeys, reversedValues), nil
	}

	// Anything else is reversed as its string, as Twig: 123|reverse is 321
	return e.filterReverse(toString(value))
}

func (e *CoreExtension) filterSlice(value interface{}, args ...interface{}) (interface{}, error) {
	if value == nil {
		// Twig slices null as the string ''
		return "", nil
	}

	// Need at least the start index
	if len(args) < 1 {
		return nil, errors.New("slice filter requires at least one argument (start index)")
	}

	start, err := toInt(args[0])
	if err != nil {
		return nil, err
	}

	// No length (or null) slices to the end
	hasLength := len(args) > 1 && args[1] != nil
	preserveKeys := len(args) > 2 && toBool(args[2])
	length := 0
	if hasLength {
		length, err = toInt(args[1])
		if err != nil {
			return nil, err
		}
	}

	// bounds converts start and length into [from, to) for count items:
	// a negative start counts from the end, a negative length stops that
	// many items before the end
	bounds := func(count int) (int, int) {
		from := start
		if from < 0 {
			from = max(count+from, 0)
		}
		if from >= count {
			return count, count
		}
		to := count
		if hasLength {
			if length >= 0 {
				to = min(from+length, count)
			} else {
				to = max(count+length, from)
			}
		}
		return from, to
	}

	switch v := value.(type) {
	case string:
		count := utf8.RuneCountInString(v)
		from, to := bounds(count)
		if count == len(v) {
			return v[from:to], nil
		}
		// Turn the character offsets into byte offsets
		start, end := len(v), len(v)
		n := 0
		for i := range v {
			if n == from {
				start = i
			}
			if n == to {
				end = i
				break
			}
			n++
		}
		return v[start:end], nil
	case []interface{}:
		if !preserveKeys {
			from, to := bounds(len(v))
			// Copy, so the result never shares the caller's backing array
			return append([]interface{}(nil), v[from:to]...), nil
		}
	}

	// A hash, or a sequence with preserve_keys, as PHP's array_slice:
	// string keys stay, and integer keys are numbered again unless
	// preserve_keys
	if _, isHash := value.(*Hash); isHash || preserveKeys {
		if keys, values, err := entries(value); err == nil {
			from, to := bounds(len(values))
			sliced := make([]string, 0, to-from)
			next := 0
			for i := from; i < to; i++ {
				k := entryKey(keys, i)
				if _, isInt := seqIndex(k); isInt && !preserveKeys {
					k = strconv.Itoa(next)
					next++
				}
				sliced = append(sliced, k)
			}
			return phpArray(sliced, values[from:to]), nil
		}
	}

	// Try reflection for other types
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		runes := []rune(rv.String())
		from, to := bounds(len(runes))
		return string(runes[from:to]), nil
	case reflect.Slice:
		from, to := bounds(rv.Len())
		return rv.Slice(from, to).Interface(), nil
	case reflect.Array:
		from, to := bounds(rv.Len())
		// An array value is not addressable, so it cannot be resliced
		result := reflect.MakeSlice(reflect.SliceOf(rv.Type().Elem()), to-from, to-from)
		for i := from; i < to; i++ {
			result.Index(i - from).Set(rv.Index(i))
		}
		return result.Interface(), nil
	case reflect.Map:
		// The entries in key order, as a for loop iterates them
		keys := sortedMapKeys(rv)
		from, to := bounds(len(keys))
		result := reflect.MakeMapWithSize(rv.Type(), to-from)
		for _, key := range keys[from:to] {
			result.SetMapIndex(key, rv.MapIndex(key))
		}
		return result.Interface(), nil
	}

	if s, ok := scalarString(value); ok {
		return e.filterSlice(s, args...)
	}
	return nil, fmt.Errorf("cannot slice %T", value)
}

func (e *CoreExtension) filterKeys(value interface{}, args ...interface{}) (interface{}, error) {
	if value == nil {
		return nil, nil
	}

	switch v := value.(type) {
	case *Hash:
		return v.Keys(), nil
	case map[string]interface{}:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		// Sort keys for consistent output
		sort.Strings(keys)

		return keys, nil
	}

	// Try reflection for other types
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Map {
		// For maps, return the keys as a slice of the same type as the keys
		keys := make([]interface{}, 0, rv.Len())
		for _, key := range rv.MapKeys() {
			if key.CanInterface() {
				keys = append(keys, key.Interface())
			}
		}
		return keys, nil
	}

	// If it's a pointer, dereference it and try again
	if rv.Kind() == reflect.Ptr && !rv.IsNil() {
		return e.filterKeys(rv.Elem().Interface(), args...)
	}

	// A sequence's keys are its indexes
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		keys := make([]interface{}, rv.Len())
		for i := range keys {
			keys[i] = i
		}
		return keys, nil
	}

	// Twig gives no keys for anything else
	return []interface{}{}, nil
}

// filterShuffle returns the items, or the characters of a string, in a
// random order, as Twig's shuffle
func (e *CoreExtension) filterShuffle(value interface{}, args ...interface{}) (interface{}, error) {
	if s, ok := value.(string); ok {
		runes := []rune(s)
		rand.Shuffle(len(runes), func(i, j int) { runes[i], runes[j] = runes[j], runes[i] })
		return string(runes), nil
	}
	items := []interface{}{}
	if _, err := eachItem(value, func(_, val interface{}) (bool, error) {
		items = append(items, val)
		return true, nil
	}); err != nil {
		return nil, err
	}
	rand.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	return items, nil
}

// filterInvoke calls an arrow function with the arguments: f|invoke(1, 2),
// as Twig's invoke
func (e *CoreExtension) filterInvoke(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("invoke", []interface{}{value})
	if err != nil {
		return nil, err
	}
	return fn(args...)
}

// filterBatch splits items into rows of size items: items|batch(size, fill,
// preserve_keys). fill pads the last row; the rows of a mapping keep its keys.
func (e *CoreExtension) filterBatch(value interface{}, args ...interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("batch filter requires a size")
	}
	size, err := toFloat64(args[0])
	if err != nil || size < 1 {
		return nil, fmt.Errorf("batch size must be at least 1, got %v", args[0])
	}
	n := int(math.Ceil(size))
	var fill interface{}
	if len(args) > 1 {
		fill = args[1]
	}
	preserveKeys := len(args) < 3 || toBool(args[2])

	// As PHP's array_chunk: the rows keep the items' keys unless
	// preserve_keys is false, so the second row of [1, 2, 3]|batch(2) is
	// {2: 3}; the fill goes under the next integer keys
	keys, values, err := entries(value)
	if err != nil {
		return nil, err
	}
	rows := []interface{}{}
	for start := 0; start < len(values); start += n {
		end := min(start+n, len(values))
		rowKeys := make([]string, 0, n)
		rowValues := make([]interface{}, 0, n)
		for i := start; i < end; i++ {
			k := entryKey(keys, i)
			if !preserveKeys {
				k = strconv.Itoa(i - start)
			}
			rowKeys = append(rowKeys, k)
			rowValues = append(rowValues, values[i])
		}
		if end == len(values) && fill != nil {
			for next := nextIndex(rowKeys); len(rowValues) < n; next++ {
				rowKeys = append(rowKeys, strconv.Itoa(next))
				rowValues = append(rowValues, fill)
			}
		}
		rows = append(rows, phpArray(rowKeys, rowValues))
	}
	return rows, nil
}

// filterColumn takes the name attribute of every item: items|column(name,
// index). Items without it are skipped; with index, the result is keyed by
// each item's index attribute.
func (e *CoreExtension) filterColumn(value interface{}, args ...interface{}) (interface{}, error) {
	if len(args) == 0 {
		return nil, errors.New("column filter requires a name")
	}
	column := func(item, name interface{}) (interface{}, bool) {
		if m, ok := item.(map[string]interface{}); ok {
			v, ok := m[toString(name)]
			return v, ok
		}
		// getAttribute does not use its render context
		v, err := (*RenderContext)(nil).getAttribute(item, toString(name))
		return v, err == nil && v != nil
	}
	var index interface{}
	if len(args) > 1 {
		index = args[1]
	}

	// As PHP's array_column: keyed by index, in order; an item without an
	// index goes under the next integer key
	list := []interface{}{}
	var hash *Hash
	if index != nil {
		hash = NewHash(0)
	}
	next := 0
	if _, err := eachItem(value, func(_, item interface{}) (bool, error) {
		v, ok := column(item, args[0])
		if !ok {
			return true, nil
		}
		if index == nil {
			list = append(list, v)
			return true, nil
		}
		k := strconv.Itoa(next)
		if key, ok := column(item, index); ok {
			k = itemKey(key)
		}
		if n, isInt := seqIndex(k); isInt && n >= next {
			next = n + 1
		}
		hash.Set(k, v)
		return true, nil
	}); err != nil {
		return nil, err
	}
	if index != nil {
		return listOrHash(hash), nil
	}
	return list, nil
}

func (e *CoreExtension) filterMerge(value interface{}, args ...interface{}) (interface{}, error) {
	if !mergeable(value) {
		return nil, fmt.Errorf(`the merge filter only works with sequences or mappings, got "%T" for argument 1`, value)
	}
	if len(args) == 0 {
		return value, nil
	}
	return e.functionMerge(append([]interface{}{value}, args...)...)
}

// mergeable reports whether merge takes v: a sequence or a mapping
func mergeable(v interface{}) bool {
	if _, ok := v.(*Hash); ok {
		return true
	}
	switch reflect.ValueOf(v).Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return true
	}
	return false
}

func (e *CoreExtension) filterReplace(value interface{}, args ...interface{}) (interface{}, error) {
	s := toString(value)

	// Twig form: replace({"search": "replacement", ...})
	if len(args) == 1 {
		if h, ok := args[0].(*Hash); ok {
			args[0] = h.Map() // the order does not matter: longest first
		}
		pairs, ok := args[0].(map[string]interface{})
		if !ok {
			return s, errors.New("replace filter expects a map of replacements or search and replace values")
		}
		// Longest search first, as PHP's strtr, so map order does not matter
		searches := make([]string, 0, len(pairs))
		for search := range pairs {
			if search != "" { // strtr ignores an empty search
				searches = append(searches, search)
			}
		}
		sort.Slice(searches, func(i, j int) bool {
			if len(searches[i]) != len(searches[j]) {
				return len(searches[i]) > len(searches[j])
			}
			return searches[i] < searches[j]
		})
		oldnew := make([]string, 0, len(pairs)*2)
		for _, search := range searches {
			oldnew = append(oldnew, search, toString(pairs[search]))
		}
		return strings.NewReplacer(oldnew...).Replace(s), nil
	}

	if len(args) < 2 {
		return s, errors.New("replace filter requires at least 2 arguments (search and replace values)")
	}

	// Get search and replace values
	search := toString(args[0])
	replace := toString(args[1])
	if search == "" {
		return s, nil
	}

	return strings.ReplaceAll(s, search, replace), nil
}

func (e *CoreExtension) filterStripTags(value interface{}, args ...interface{}) (interface{}, error) {
	s := toString(value)

	if len(args) == 0 || toString(args[0]) == "" {
		return stripTagsRegexp.ReplaceAllString(s, ""), nil
	}

	// Allowed tags as PHP's strip_tags: "<a><br>" keeps those tags, opening
	// and closing, by name and case-insensitively
	allowed := make(map[string]bool)
	for _, m := range tagNameRegexp.FindAllStringSubmatch(toString(args[0]), -1) {
		allowed[strings.ToLower(m[1])] = true
	}
	return stripTagsRegexp.ReplaceAllStringFunc(s, func(tag string) string {
		if m := tagNameRegexp.FindStringSubmatch(tag); m != nil && allowed[strings.ToLower(m[1])] {
			return tag
		}
		return ""
	}), nil
}

var (
	nl2brReplacer   = strings.NewReplacer("\r\n", "<br />\r\n", "\n\r", "<br />\n\r", "\n", "<br />\n", "\r", "<br />\r")
	stripTagsRegexp = regexp.MustCompile("<[^>]*>")
	tagNameRegexp   = regexp.MustCompile(`<\s*/?\s*([a-zA-Z0-9]+)`)
	spacelessRegexp = regexp.MustCompile(`>\s+<`)
)

func (e *CoreExtension) filterSort(value interface{}, args ...interface{}) (interface{}, error) {
	if value == nil {
		return nil, nil
	}
	var fn func(...interface{}) (interface{}, error)
	if len(args) > 0 {
		var err error
		if fn, err = arrowArg("sort", args); err != nil {
			return nil, err
		}
	}
	keys, values, err := entries(value)
	if err != nil {
		return nil, fmt.Errorf("cannot sort %T", value)
	}

	// As Twig's sort (PHP's asort, or uasort with an arrow function): the
	// items keep their keys, and compare as PHP 8 does, so [3, '10', 2] is
	// [2, 3, '10'] and {b: 2, a: 1} is {a: 1, b: 2}
	order := make([]int, len(values))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := values[order[i]], values[order[j]]
		if fn == nil {
			return phpCompare(a, b) < 0
		}
		if err != nil {
			return false
		}
		var cmp interface{}
		cmp, err = fn(a, b)
		n, _ := toFloat64(cmp)
		return n < 0
	})
	if err != nil {
		return nil, err
	}
	sortedKeys := make([]string, len(order))
	sortedValues := make([]interface{}, len(order))
	for i, o := range order {
		sortedKeys[i], sortedValues[i] = entryKey(keys, o), values[o]
	}
	return phpArray(sortedKeys, sortedValues), nil
}

func (e *CoreExtension) filterNumberFormat(value interface{}, args ...interface{}) (interface{}, error) {
	// As Twig, the value is cast to float
	num := sprintfNumber(value)

	// Default parameters
	decimals := 0
	decPoint := "."
	thousandsSep := ","

	// Parse parameters
	if len(args) > 0 {
		if d, err := toInt(args[0]); err == nil {
			decimals = d
		}
	}

	if len(args) > 1 {
		if d, ok := args[1].(string); ok {
			decPoint = d
		}
	}

	if len(args) > 2 {
		if t, ok := args[2].(string); ok {
			thousandsSep = t
		}
	}

	// Format the number, rounded as PHP; never "-0"
	rounded := phpRound(num, decimals)
	if rounded == 0 {
		rounded = 0
	}
	str := strconv.FormatFloat(rounded, 'f', max(decimals, 0), 64)

	// Split into integer and fractional parts
	parts := strings.Split(str, ".")
	intPart := parts[0]

	// Handle negative numbers specially
	isNegative := false
	if strings.HasPrefix(intPart, "-") {
		isNegative = true
		intPart = intPart[1:] // Remove negative sign for processing
	}

	// Add thousands separator
	if thousandsSep != "" {
		// Insert thousands separator
		var buf bytes.Buffer
		for i, char := range intPart {
			if i > 0 && (len(intPart)-i)%3 == 0 {
				buf.WriteString(thousandsSep)
			}
			buf.WriteRune(char)
		}
		intPart = buf.String()
	}

	// Add back negative sign if needed
	if isNegative {
		intPart = "-" + intPart
	}

	// Add decimal point and fractional part if needed
	if decimals > 0 {
		if len(parts) > 1 {
			return intPart + decPoint + parts[1], nil
		} else {
			// Add zeros if needed
			zeros := strings.Repeat("0", decimals)
			return intPart + decPoint + zeros, nil
		}
	}

	return intPart, nil
}

func (e *CoreExtension) filterAbs(value interface{}, args ...interface{}) (interface{}, error) {
	// PHP's abs: a number, a numeric string, a bool or null; anything else
	// is a TypeError
	if s, ok := value.(string); ok {
		num, ok := numericString(s)
		if !ok {
			return nil, errors.New("abs(): Argument #1 ($num) must be of type int|float, string given")
		}
		return math.Abs(num), nil
	}
	if value == nil {
		return 0, nil
	}
	num, err := toFloat64(value)
	if err != nil {
		return nil, fmt.Errorf("abs(): Argument #1 ($num) must be of type int|float, %T given", value)
	}

	return math.Abs(num), nil
}

// phpRound rounds num to places decimals half away from zero, as PHP's
// round: the product with 10^places is first taken to 15 significant
// digits, so 2.675 rounds to 2.68 though its float64 is 2.67499999...
func phpRound(num float64, places int) float64 {
	if math.IsInf(num, 0) || math.IsNaN(num) || num == 0 {
		return num
	}
	shift := math.Pow(10, float64(places))
	if places >= 14-int(math.Floor(math.Log10(math.Abs(num)))) {
		// Beyond 15 significant digits: no pre-rounding, and a value
		// already that precise is kept, as PHP
		if math.Abs(num*shift) >= 1e15 {
			return num
		}
		return math.Round(num*shift) / shift
	}
	var buf [32]byte
	scaled, err := strconv.ParseFloat(string(strconv.AppendFloat(buf[:0], num*shift, 'g', 15, 64)), 64)
	if err != nil {
		scaled = num * shift
	}
	return math.Round(scaled) / shift
}

func (e *CoreExtension) filterRound(value interface{}, args ...interface{}) (interface{}, error) {
	// Twig casts with (float): "12abc" is 12, "abc" and null are 0
	num := sprintfNumber(value)

	precision := 0
	method := "common"

	// Parse precision argument
	if len(args) > 0 {
		if p, err := toInt(args[0]); err == nil {
			precision = p
		}
	}

	// Parse rounding method argument
	if len(args) > 1 {
		method = toString(args[1])
	}

	// Apply rounding
	var result float64
	switch method {
	case "ceil":
		shift := math.Pow(10, float64(precision))
		result = math.Ceil(num*shift) / shift
	case "floor":
		shift := math.Pow(10, float64(precision))
		result = math.Floor(num*shift) / shift
	case "common":
		result = phpRound(num, precision)
	default:
		return nil, errors.New(`the "round" filter only supports the "common", "ceil", and "floor" methods`)
	}

	// A float, as Twig's: -0.4|round, that is -(0.4|round), is -0
	return result, nil
}

func (e *CoreExtension) filterNl2Br(value interface{}, args ...interface{}) (interface{}, error) {
	s := toString(value)

	// Insert <br /> before each newline and keep the newline, as PHP's nl2br
	return nl2brReplacer.Replace(s), nil
}

// New function implementations

func (e *CoreExtension) functionCycle(args ...interface{}) (interface{}, error) {
	if len(args) < 2 {
		return nil, errors.New("cycle function requires at least two arguments (values to cycle through and position)")
	}

	// The first argument should be the array of values to cycle through
	var values []interface{}
	var position int

	// Check if the first argument is an array
	firstArg := args[0]
	if firstArgVal := reflect.ValueOf(firstArg); firstArgVal.Kind() == reflect.Slice || firstArgVal.Kind() == reflect.Array {
		// Extract values from the array
		values = make([]interface{}, firstArgVal.Len())
		for i := 0; i < firstArgVal.Len(); i++ {
			values[i] = firstArgVal.Index(i).Interface()
		}

		// Position is the second argument
		if len(args) > 1 {
			var err error
			position, err = toInt(args[1])
			if err != nil {
				return nil, err
			}
		}
	} else {
		// Last argument is the position if it's a number
		lastArg := args[len(args)-1]
		if pos, err := toInt(lastArg); err == nil {
			position = pos
			values = args[:len(args)-1]
		} else {
			// All arguments are values to cycle through
			values = args
			// Position defaults to 0
		}
	}

	// Handle empty values
	if len(values) == 0 {
		return nil, nil
	}

	// Get the value at the specified position (with wrapping)
	index := position % len(values)
	if index < 0 {
		index += len(values)
	}

	return values[index], nil
}

func (e *CoreExtension) functionJsonEncode(args ...interface{}) (interface{}, error) {
	if len(args) == 0 {
		return "null", nil
	}

	// Default options
	options := 0

	// Check for options flag
	if len(args) > 1 {
		if opt, err := toInt(args[1]); err == nil {
			options = opt
		}
	}

	// Convert the value to JSON
	data, err := json.Marshal(args[0])
	if err != nil {
		return "", err
	}

	result := string(data)

	// Apply options (simplified)
	// In real Twig, there are constants like JSON_PRETTY_PRINT, JSON_HEX_TAG, etc.
	// Here we just do a simple pretty print if options is non-zero
	if options != 0 {
		var prettyJSON bytes.Buffer
		if err := json.Indent(&prettyJSON, data, "", "  "); err == nil {
			result = prettyJSON.String()
		}
	}

	return result, nil
}

func (e *CoreExtension) functionLength(args ...interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, errors.New("length function requires exactly one argument")
	}

	// Make sure nil is handled properly
	if args[0] == nil {
		return 0, nil
	}

	result, err := length(args[0])
	if err != nil {
		// Return 0 for things that don't have a clear length
		return 0, nil
	}

	return result, nil
}

func (e *CoreExtension) functionMerge(args ...interface{}) (interface{}, error) {
	if len(args) < 2 {
		return nil, errors.New("merge function requires at least two arguments to merge")
	}
	for i, arg := range args {
		if !mergeable(arg) {
			return nil, fmt.Errorf(`the merge filter only works with sequences or mappings, got "%T" for argument %d`, arg, i+1)
		}
	}

	// Sequences only: their items one after the other
	sequences := true
	for _, arg := range args {
		if _, isHash := arg.(*Hash); isHash || reflect.ValueOf(arg).Kind() == reflect.Map {
			sequences = false
			break
		}
	}
	if sequences {
		var list []interface{}
		for _, arg := range args {
			_, values, _ := entries(arg)
			list = append(list, values...)
		}
		if list == nil {
			list = []interface{}{}
		}
		return list, nil
	}

	// As PHP's array_merge: a string key keeps its first place and takes the
	// last value; integer keys are numbered again from 0, in order
	merged := NewHash(0)
	next := 0
	for _, arg := range args {
		if _, err := eachItem(arg, func(key, val interface{}) (bool, error) {
			k := itemKey(key)
			if _, isInt := seqIndex(k); isInt {
				k = strconv.Itoa(next)
				next++
			}
			merged.Set(k, val)
			return true, nil
		}); err != nil {
			return nil, err
		}
	}
	return listOrHash(merged), nil
}

// functionAttribute implements attribute(object, name, arguments): a dynamic
// object.name, or object.name(arguments...) for a method
func (e *CoreExtension) functionAttribute(args ...interface{}) (interface{}, error) {
	if len(args) < 2 {
		return nil, errors.New("attribute function requires an object and an attribute name")
	}
	name := toString(args[1])

	if len(args) > 2 {
		result, ok, err := callObjectMethod(args[0], name, toSlice(args[2]))
		if ok {
			return result, err
		}
		// Without such a method, a key or property, as Twig: the arguments
		// are not used
	}

	// getAttribute does not use its render context
	return (*RenderContext)(nil).getAttribute(args[0], name)
}

func escapeHTML(s string) string {
	return htmlEscaper.Replace(s)
}

// filterFormat implements the format filter similar to fmt.Sprintf
func (e *CoreExtension) filterFormat(value interface{}, args ...interface{}) (interface{}, error) {
	// As Twig, sprintf runs even without arguments: '%%' is '%'
	return phpSprintf(toString(value), args)
}

// phpSprintf formats as PHP's sprintf, which Twig's format filter uses: each
// argument is converted to what its directive expects (%s of 1 is "1", %d of
// "7" is 7), where Go's fmt would print %!s(int=1).
func phpSprintf(format string, args []interface{}) (string, error) {
	var b strings.Builder
	b.Grow(len(format) + 8*len(args))
	next := 0

	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' {
			b.WriteByte(c)
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			b.WriteByte('%')
			i++
			continue
		}

		// %[argnum$][flags]['padchar][width][.precision]verb
		j := i + 1
		argNum := -1
		k := j
		for k < len(format) && format[k] >= '0' && format[k] <= '9' {
			k++
		}
		if k > j && k < len(format) && format[k] == '$' {
			argNum, _ = strconv.Atoi(format[j:k])
			argNum--
			j = k + 1
		}
		// As PHP: '0', ' ' and 'c set the padding character; the padding
		// is applied below, not by fmt
		pad := byte(' ')
		leftAlign, plus := false, false
	flags:
		for j < len(format) {
			switch format[j] {
			case '\'':
				if j+1 < len(format) {
					pad = format[j+1]
					j++
				}
			case '0', ' ':
				pad = format[j]
			case '-':
				leftAlign = true
			case '+':
				plus = true
			default:
				break flags
			}
			j++
		}
		widthStart := j
		for j < len(format) && format[j] >= '0' && format[j] <= '9' {
			j++
		}
		// Atoi of no digits allocates its error: only parse a width given
		width := 0
		if j > widthStart {
			width, _ = strconv.Atoi(format[widthStart:j])
		}
		var spec strings.Builder
		spec.WriteByte('%')
		precStart := j
		if j < len(format) && format[j] == '.' {
			j++
			for j < len(format) && format[j] >= '0' && format[j] <= '9' {
				j++
			}
		}
		if j >= len(format) {
			return "", fmt.Errorf("format: incomplete directive %q", format[i:])
		}
		verb := format[j]
		if plus && strings.IndexByte("dfF", verb) >= 0 {
			spec.WriteByte('+')
		}
		spec.WriteString(format[precStart:j])
		i = j

		if argNum < 0 {
			argNum = next
			next++
		}
		if argNum >= len(args) {
			return "", fmt.Errorf("format: too few arguments for %q", format)
		}
		arg := args[argNum]

		var s string
		switch verb {
		case 's':
			if v, ok := arg.(bool); ok {
				arg = ""
				if v {
					arg = "1"
				}
			}
			s = fmt.Sprintf(spec.String()+"s", toString(arg))
		case 'c':
			// PHP's %c ignores the width
			b.WriteRune(rune(int64(sprintfNumber(arg))))
			continue
		case 'd', 'u', 'b', 'o', 'x', 'X':
			f := sprintfNumber(arg)
			switch verb {
			case 'd':
				s = fmt.Sprintf(spec.String()+"d", int64(f))
			default:
				// PHP prints these as unsigned: %x of -1 is ffffffffffffffff
				if verb == 'u' {
					verb = 'd'
				}
				s = fmt.Sprintf(spec.String()+string(verb), uint64(int64(f)))
			}
		case 'e', 'E', 'g', 'G':
			// PHP writes the exponent without padding: 1.2e+3, not 1.2e+03.
			// %g has a precision of 6 and a mantissa of 1.0, not 1, as PHP's
			f := sprintfNumber(arg)
			prec := format[precStart:j]
			if prec == "" && (verb == 'g' || verb == 'G') {
				prec = ".6"
			}
			sign := ""
			if plus {
				sign = "+"
			}
			s = fmt.Sprintf("%"+sign+prec+string(verb), f)
			if e := strings.LastIndexAny(s, "eE"); e >= 0 {
				k := e + 2
				for k < len(s)-1 && s[k] == '0' {
					s = s[:k] + s[k+1:]
				}
				if (verb == 'g' || verb == 'G') && !strings.Contains(s[:e], ".") {
					s = s[:e] + ".0" + s[e:]
				}
			}
		case 'f', 'F':
			s = fmt.Sprintf(spec.String()+"f", sprintfNumber(arg))
		default:
			return "", fmt.Errorf("format: unknown directive %%%c", verb)
		}

		// Pad up to the width in bytes, as PHP: zeros go after the sign, and
		// %d and %u aligned left pad with spaces, not zeros
		if n := width - len(s); n > 0 {
			switch {
			case leftAlign:
				if pad == '0' && (verb == 'd' || verb == 'u') {
					pad = ' '
				}
				s += strings.Repeat(string(pad), n)
			case pad == '0' && verb != 's' && (s[0] == '-' || s[0] == '+'):
				s = s[:1] + strings.Repeat("0", n) + s[1:]
			default:
				s = strings.Repeat(string(pad), n) + s
			}
		}
		b.WriteString(s)
	}

	return b.String(), nil
}

// sprintfNumber converts a sprintf argument to a number as PHP's (float) does: a
// string is its leading number (" 7" is 7, "12.7abc" is 12.7, "abc" is 0)
func sprintfNumber(arg interface{}) float64 {
	s, ok := arg.(string)
	if !ok {
		f, _ := toFloat64(arg)
		return f
	}
	f, _ := strconv.ParseFloat(leadingNumber(s), 64)
	return f
}

// leadingNumber returns the number a string starts with, after leading
// whitespace, as PHP reads it: "12.7abc" is "12.7", "abc" is ""
func leadingNumber(s string) string {
	s = strings.TrimLeft(s, " \t\n\r\v\f")
	end := 0
	digits := func(i int) int {
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return i
	}
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	if d := digits(i); d > i {
		i = d
		end = d
	}
	if i < len(s) && s[i] == '.' {
		if fracEnd := digits(i + 1); fracEnd > i+1 || end > 0 {
			i = fracEnd
			end = i
		}
	}
	if end > 0 && i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		k := i + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if expEnd := digits(k); expEnd > k {
			end = expEnd
		}
	}
	return s[:end]
}

// PHP's json_encode flags
const (
	jsonHexTag           = 1
	jsonHexAmp           = 2
	jsonHexApos          = 4
	jsonHexQuot          = 8
	jsonUnescapedSlashes = 64
	jsonPrettyPrint      = 128
	jsonUnescapedUnicode = 256
)

// filterJsonEncode encodes a value as PHP's json_encode(value, flags) does:
// / is \/ and other than ASCII is \uXXXX, unless the flags say otherwise
func (e *CoreExtension) filterJsonEncode(value interface{}, args ...interface{}) (interface{}, error) {
	flags := 0
	if len(args) > 0 {
		if opt, err := toInt(args[0]); err == nil {
			flags = opt
		}
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if flags&jsonPrettyPrint != 0 {
		enc.SetIndent("", "    ")
	}
	if err := enc.Encode(jsonFloats(value)); err != nil {
		return "", err
	}
	data := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))

	// Outside strings JSON is ASCII and has none of the characters below
	var out strings.Builder
	out.Grow(len(data))
	escaped, inString, skip := false, false, false
	for i, r := range string(data) {
		switch {
		case skip:
			skip = false
		case r == '"' && !escaped:
			inString = !inString
			out.WriteRune(r)
		case r == '{' && !inString && i+1 < len(data) && data[i+1] == '}':
			// An empty hash is an empty PHP array
			out.WriteString("[]")
			skip = true
		case escaped:
			escaped = false
			if r == '"' && flags&jsonHexQuot != 0 {
				out.WriteString(`u0022`)
			} else {
				out.WriteRune(r)
			}
		case r == '\\':
			escaped = true
			out.WriteRune(r)
		case r == '/' && flags&jsonUnescapedSlashes == 0:
			out.WriteString(`\/`)
		case (r == '<' || r == '>') && flags&jsonHexTag != 0,
			r == '&' && flags&jsonHexAmp != 0,
			r == '\'' && flags&jsonHexApos != 0:
			fmt.Fprintf(&out, `\u%04X`, r)
		case r > 0x7f && flags&jsonUnescapedUnicode == 0:
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&out, `\u%04x`, u)
			}
		default:
			out.WriteRune(r)
		}
	}
	return out.String(), nil
}

// jsonFloats gives the floats in value as PHP's json_encode writes them: the
// shortest digits, with an exponent (1.0e+20, 1.5e-5) below 1e-4 or from 1e17
func jsonFloats(value interface{}) interface{} {
	switch v := value.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return v
		}
		s := strconv.FormatFloat(v, 'e', -1, 64)
		mant, exp, _ := strings.Cut(s, "e")
		e, _ := strconv.Atoi(exp)
		if e >= -4 && e < 17 {
			return json.Number(strconv.FormatFloat(v, 'f', -1, 64))
		}
		if !strings.Contains(mant, ".") {
			mant += ".0"
		}
		if e >= 0 {
			return json.Number(mant + "e+" + strconv.Itoa(e))
		}
		return json.Number(mant + "e" + strconv.Itoa(e))
	case []interface{}:
		out := make([]interface{}, len(v))
		for i, item := range v {
			out[i] = jsonFloats(item)
		}
		return out
	case map[string]interface{}:
		out := make(map[string]interface{}, len(v))
		for k, item := range v {
			out[k] = jsonFloats(item)
		}
		return out
	case *Hash:
		// A hash keyed 0, 1, 2... is a list, as PHP's json_encode writes it
		if _, list := phpArrayKind(v); list && v.Len() > 0 {
			out := make([]interface{}, 0, v.Len())
			v.Each(func(_ string, item interface{}) bool {
				out = append(out, jsonFloats(item))
				return true
			})
			return out
		}
		out := NewHash(v.Len())
		v.Each(func(k string, item interface{}) bool {
			out.Set(k, jsonFloats(item))
			return true
		})
		return out
	}
	return value
}

// filterSpaceless removes whitespace between HTML tags
func (e *CoreExtension) filterSpaceless(value interface{}, args ...interface{}) (interface{}, error) {
	if value == nil {
		return "", nil
	}

	str := toString(value)
	if str == "" {
		return "", nil
	}

	// Remove whitespace between a closing and an opening tag, and around
	// the whole, as Twig
	return strings.Trim(spacelessRegexp.ReplaceAllString(str, "><"), " \t\n\r\x00\x0B"), nil
}
