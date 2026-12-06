package twig

import (
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
)

// ArrowNode is an arrow function, x => x * 2 or (a, b) => a + b. It
// evaluates to a func(args ...interface{}) (interface{}, error), which
// filters such as map and filter call.
type ArrowNode struct {
	ExpressionNode
	params []string
	body   Node
}

// NewArrowNode creates a new arrow function node
func NewArrowNode(params []string, body Node, line int) *ArrowNode {
	return &ArrowNode{
		ExpressionNode: ExpressionNode{exprType: ExprArrow, line: line},
		params:         params,
		body:           body,
	}
}

// Render reports an error: an arrow function cannot be printed
func (n *ArrowNode) Render(w io.Writer, ctx *RenderContext) error {
	return fmt.Errorf("an arrow function cannot be printed at line %d", n.line)
}

// callable returns the arrow function as a Go function. Each call binds the
// parameters in a child of ctx, so they do not leak into the template.
func (n *ArrowNode) callable(ctx *RenderContext) func(args ...interface{}) (interface{}, error) {
	return func(args ...interface{}) (interface{}, error) {
		child := NewRenderContext(ctx.env, nil, ctx.engine)
		defer child.Release()
		child.parent = ctx
		child.sandboxed = ctx.sandboxed
		for i, name := range n.params {
			var arg interface{}
			if i < len(args) {
				arg = args[i]
			}
			child.SetVariable(name, arg)
		}
		return child.EvaluateExpression(n.body)
	}
}

// errArrowString is Twig's error for a Closure used as a string
var errArrowString = fmt.Errorf("an arrow function cannot be converted to a string")

// isArrowFunc reports whether v is an evaluated arrow function
func isArrowFunc(v interface{}) bool {
	_, ok := v.(func(args ...interface{}) (interface{}, error))
	return ok
}

// arrowArg returns the arrow function a filter was given
func arrowArg(filter string, args []interface{}) (func(args ...interface{}) (interface{}, error), error) {
	if len(args) > 0 {
		if fn, ok := args[0].(func(args ...interface{}) (interface{}, error)); ok {
			return fn, nil
		}
	}
	return nil, fmt.Errorf("the %s filter expects an arrow function", filter)
}

// nullItems is the error of a filter or test given null for its items, as
// Twig's: eachItem walks null as empty, as a for loop does
func nullItems(name string, value interface{}) error {
	if value == nil {
		return fmt.Errorf("the %q filter expects a sequence or a mapping, got null", name)
	}
	return nil
}

// hasItems is "has some" (every false) and "has every": whether the arrow
// function holds for some or every item of value
func hasItems(every bool, value, arrow interface{}) (bool, error) {
	fn, ok := arrow.(func(args ...interface{}) (interface{}, error))
	if !ok {
		return false, fmt.Errorf("the right side of 'has' must be an arrow function")
	}
	if value == nil {
		return false, fmt.Errorf("the 'has' test expects a sequence or a mapping, got null")
	}
	result := every
	_, err := eachItem(value, func(key, val interface{}) (bool, error) {
		holds, err := fn(val, key)
		if err != nil {
			return false, err
		}
		if toBool(holds) != every {
			result = !every
			return false, nil
		}
		return true, nil
	})
	return result, err
}

// eachItem calls fn with every key and value of a sequence or mapping, in
// order; mappings are walked in key order. It reports whether value is a
// mapping.
func eachItem(value interface{}, fn func(key, val interface{}) (bool, error)) (bool, error) {
	if value == nil {
		return false, nil
	}
	switch v := value.(type) {
	case []interface{}:
		for i, item := range v {
			if more, err := fn(i, item); err != nil || !more {
				return false, err
			}
		}
		return false, nil
	case *Hash:
		var err error
		v.Each(func(k string, item interface{}) bool {
			var more bool
			more, err = fn(k, item)
			return err == nil && more
		})
		return true, err
	case map[string]interface{}:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if more, err := fn(k, v[k]); err != nil || !more {
				return true, err
			}
		}
		return true, nil
	}

	rv := reflect.ValueOf(value)
	for rv.Kind() == reflect.Ptr && !rv.IsNil() {
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if more, err := fn(i, rv.Index(i).Interface()); err != nil || !more {
				return false, err
			}
		}
		return false, nil
	case reflect.Map:
		keys := rv.MapKeys()
		sort.Slice(keys, func(i, j int) bool {
			return fmt.Sprint(keys[i].Interface()) < fmt.Sprint(keys[j].Interface())
		})
		for _, k := range keys {
			if more, err := fn(k.Interface(), rv.MapIndex(k).Interface()); err != nil || !more {
				return true, err
			}
		}
		return true, nil
	}
	return false, fmt.Errorf("cannot iterate over %T", value)
}

// filterMap applies an arrow function to every item: items|map(v => ...)
// or items|map((v, k) => ...). The items keep their keys.
func (e *CoreExtension) filterMap(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("map", args)
	if err == nil {
		err = nullItems("map", value)
	}
	if err != nil {
		return nil, err
	}
	var keys []string
	var list []interface{}
	if _, err := eachItem(value, func(key, val interface{}) (bool, error) {
		res, err := fn(val, key)
		keys = append(keys, itemKey(key))
		list = append(list, res)
		return err == nil, err
	}); err != nil {
		return nil, err
	}
	return phpArray(keys, list), nil
}

// filterFilter keeps the items an arrow function accepts, with their keys,
// as PHP's array_filter: [1, 5]|filter(v => v > 1) is {1: 5}
func (e *CoreExtension) filterFilter(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("filter", args)
	if err == nil {
		err = nullItems("filter", value)
	}
	if err != nil {
		return nil, err
	}
	var keys []string
	var list []interface{}
	if _, err := eachItem(value, func(key, val interface{}) (bool, error) {
		keep, err := fn(val, key)
		if err == nil && toBool(keep) {
			keys = append(keys, itemKey(key))
			list = append(list, val)
		}
		return err == nil, err
	}); err != nil {
		return nil, err
	}
	return phpArray(keys, list), nil
}

// entries returns the keys and values of a sequence or mapping, in order.
// The keys of a sequence are nil: they are its indexes. The values must not
// be changed: they may be the sequence itself.
func entries(value interface{}) ([]string, []interface{}, error) {
	if list, ok := value.([]interface{}); ok {
		return nil, list, nil
	}
	var keys []string
	var values []interface{}
	isMap, err := eachItem(value, func(key, val interface{}) (bool, error) {
		keys = append(keys, itemKey(key))
		values = append(values, val)
		return true, nil
	})
	if !isMap {
		keys = nil
	}
	return keys, values, err
}

// entryKey is the key of the i-th entry: keys[i], or i for a sequence
func entryKey(keys []string, i int) string {
	if keys == nil {
		return strconv.Itoa(i)
	}
	return keys[i]
}

// itemKey is the key of an item as a Hash keeps it: 0 is "0"
func itemKey(key interface{}) string {
	switch k := key.(type) {
	case string:
		return k
	case int:
		return strconv.Itoa(k)
	}
	return toString(key)
}

// phpArray returns keys and their values as PHP keeps an array: a list when
// the keys are 0, 1, 2... in order (array_is_list) or nil, else a Hash in
// order. The keys must be unique.
func phpArray(keys []string, values []interface{}) interface{} {
	for i, k := range keys {
		if k != strconv.Itoa(i) {
			h := &Hash{entries: make([]hashEntry, len(keys))}
			for i, k := range keys {
				h.entries[i] = hashEntry{k, values[i]}
			}
			if len(keys) > hashIndexMin {
				h.index = make(map[string]int, len(keys))
				for i, k := range keys {
					h.index[k] = i
				}
			}
			return h
		}
	}
	if values == nil {
		return []interface{}{}
	}
	return values
}

// listOrHash returns h as a list when its keys are 0, 1, 2... in order
func listOrHash(h *Hash) interface{} {
	list := make([]interface{}, 0, h.Len())
	isList := true
	h.Each(func(k string, v interface{}) bool {
		isList = k == strconv.Itoa(len(list))
		list = append(list, v)
		return isList
	})
	if isList {
		return list
	}
	return h
}

// nextIndex is the key PHP gives an item appended to an array with keys:
// one more than its largest integer key, or 0
func nextIndex(keys []string) int {
	next := 0
	for _, k := range keys {
		if n, ok := seqIndex(k); ok && n >= next {
			next = n + 1
		}
	}
	return next
}

// filterReduce folds the items with an arrow function:
// items|reduce((carry, v) => carry + v, initial)
func (e *CoreExtension) filterReduce(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("reduce", args)
	if err == nil {
		err = nullItems("reduce", value)
	}
	if err != nil {
		return nil, err
	}
	var carry interface{}
	if len(args) > 1 {
		carry = args[1]
	}
	_, err = eachItem(value, func(key, val interface{}) (bool, error) {
		carry, err = fn(carry, val, key)
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	return carry, nil
}

// filterFind returns the first item an arrow function accepts, or null
func (e *CoreExtension) filterFind(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("find", args)
	if err == nil {
		err = nullItems("find", value)
	}
	if err != nil {
		return nil, err
	}
	var found interface{}
	_, err = eachItem(value, func(key, val interface{}) (bool, error) {
		ok, err := fn(val, key)
		if err != nil {
			return false, err
		}
		if toBool(ok) {
			found = val
			return false, nil
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return found, nil
}
