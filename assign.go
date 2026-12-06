package twig

import (
	"fmt"
	"io"
)

// AssignNode is an assignment expression, as Twig's SetBinary and its
// destructuring forms: a = value, [a, , b] = value and {p, q: r} = value.
// Its value is the assigned one.
type AssignNode struct {
	ExpressionNode
	names []string // the variables assigned; "" skips an item of [a, , b]
	keys  []string // {p, q: r}: the attribute each name is given
	seq   bool     // [a, b] = value
	value Node
}

// parseAssignment parses the value of target = value; the parser is at "="
func (p *Parser) parseAssignment(target Node) (Node, error) {
	line := p.tokens[p.tokenIndex].Line
	node := &AssignNode{ExpressionNode: ExpressionNode{exprType: ExprAssign, line: line}}

	switch t := target.(type) {
	case *VariableNode:
		node.names = []string{t.name}
	case *ArrayNode:
		node.seq = true
		empty := true
		for _, item := range t.items {
			name := ""
			if item != nil {
				v, ok := item.(*VariableNode)
				if !ok {
					return nil, fmt.Errorf("only variables can be assigned in sequence destructuring at line %d", line)
				}
				name, empty = v.name, false
			}
			node.names = append(node.names, name)
		}
		if empty {
			return nil, fmt.Errorf("cannot destructure to an empty list of variables at line %d", line)
		}
	case *HashNode:
		for _, item := range t.items {
			v, ok := item.value.(*VariableNode)
			key, isLiteral := item.key.(*LiteralNode)
			if !ok || !isLiteral {
				return nil, fmt.Errorf("only variables can be assigned in mapping destructuring at line %d", line)
			}
			node.keys = append(node.keys, fmt.Sprint(key.value))
			node.names = append(node.names, v.name)
		}
		if len(node.names) == 0 {
			return nil, fmt.Errorf("cannot destructure to an empty list of variables at line %d", line)
		}
	default:
		return nil, fmt.Errorf("cannot assign to an expression, only variables can be assigned at line %d", line)
	}

	p.tokenIndex++ // Skip "="
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	node.value = value
	return node, nil
}

// evaluate assigns the value and returns it
func (n *AssignNode) evaluate(ctx *RenderContext) (interface{}, error) {
	value, err := ctx.EvaluateExpression(n.value)
	if err != nil {
		return nil, err
	}

	switch {
	case n.keys != nil:
		// Each name takes its attribute of the value, as value.key
		values := make([]interface{}, len(n.names))
		for i, key := range n.keys {
			if values[i], err = ctx.getAttribute(value, key); err != nil {
				return nil, err
			}
		}
		for i, name := range n.names {
			ctx.SetVariable(name, values[i])
		}
		return values, nil

	case n.seq:
		// Each name takes the item at its position, null when missing
		if array, _ := phpArrayKind(value); !array {
			return nil, fmt.Errorf("only an array can be destructured into a sequence at line %d", n.line)
		}
		for i, name := range n.names {
			if name == "" {
				continue
			}
			item, err := ctx.getItem(value, i)
			if err != nil {
				return nil, err
			}
			ctx.SetVariable(name, item)
		}
		// As Twig, a shorter list is padded with nulls
		if s, ok := value.([]interface{}); ok && len(s) < len(n.names) {
			padded := make([]interface{}, len(n.names))
			copy(padded, s)
			value = padded
		}
		return value, nil
	}

	ctx.SetVariable(n.names[0], value)
	return value, nil
}

// Render assigns the value and prints it
func (n *AssignNode) Render(w io.Writer, ctx *RenderContext) error {
	result, err := n.evaluate(ctx)
	if err != nil {
		return err
	}
	_, err = WriteString(w, ctx.ToString(result))
	return err
}
