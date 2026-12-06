package twig

import (
	"fmt"
	"io"
	"reflect"
	"sort"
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

// arrowArg returns the arrow function a filter was given
func arrowArg(filter string, args []interface{}) (func(args ...interface{}) (interface{}, error), error) {
	if len(args) > 0 {
		if fn, ok := args[0].(func(args ...interface{}) (interface{}, error)); ok {
			return fn, nil
		}
	}
	return nil, fmt.Errorf("the %s filter expects an arrow function", filter)
}

// sortWithArrow is sort((a, b) => ...): the items of value, ordered by the
// arrow function, which compares two of them as <=> does
func sortWithArrow(value interface{}, args []interface{}) (interface{}, error) {
	fn, err := arrowArg("sort", args)
	if err != nil {
		return nil, err
	}
	var items []interface{}
	if _, err := eachItem(value, func(_, val interface{}) (bool, error) {
		items = append(items, val)
		return true, nil
	}); err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, j int) bool {
		if err != nil {
			return false
		}
		var cmp interface{}
		cmp, err = fn(items[i], items[j])
		n, _ := toFloat64(cmp)
		return n < 0
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// hasItems is "has some" (every false) and "has every": whether the arrow
// function holds for some or every item of value
func hasItems(every bool, value, arrow interface{}) (bool, error) {
	fn, ok := arrow.(func(args ...interface{}) (interface{}, error))
	if !ok {
		return false, fmt.Errorf("the right side of 'has' must be an arrow function")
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
// or items|map((v, k) => ...). Mappings keep their keys.
func (e *CoreExtension) filterMap(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("map", args)
	if err != nil {
		return nil, err
	}
	var keys []interface{}
	list := []interface{}{}
	isMap, err := eachItem(value, func(key, val interface{}) (bool, error) {
		res, err := fn(val, key)
		keys = append(keys, key)
		list = append(list, res)
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	if isMap {
		return toHash(keys, list), nil
	}
	return list, nil
}

// filterFilter keeps the items an arrow function accepts. Mappings keep
// their keys.
func (e *CoreExtension) filterFilter(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("filter", args)
	if err != nil {
		return nil, err
	}
	var keys []interface{}
	list := []interface{}{}
	isMap, err := eachItem(value, func(key, val interface{}) (bool, error) {
		keep, err := fn(val, key)
		if err == nil && toBool(keep) {
			keys = append(keys, key)
			list = append(list, val)
		}
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	if isMap {
		return toHash(keys, list), nil
	}
	return list, nil
}

// toHash builds a mapping from parallel key and value lists
func toHash(keys, values []interface{}) map[string]interface{} {
	hash := make(map[string]interface{}, len(keys))
	for i, k := range keys {
		if s, ok := k.(string); ok {
			hash[s] = values[i]
		} else {
			hash[fmt.Sprint(k)] = values[i]
		}
	}
	return hash
}

// filterReduce folds the items with an arrow function:
// items|reduce((carry, v) => carry + v, initial)
func (e *CoreExtension) filterReduce(value interface{}, args ...interface{}) (interface{}, error) {
	fn, err := arrowArg("reduce", args)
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
