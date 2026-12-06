package twig

import (
	"errors"
	"io"
)

// errNullSafe ends an attribute chain whose ?. object is null
var errNullSafe = errors.New("null-safe short circuit")

// nullCheckNode is the object of a ?.: when it is null, the rest of its
// attribute chain is not evaluated (Twig's null-safe GetAttrExpression)
type nullCheckNode struct {
	ExpressionNode
	node Node
}

// nullSafeNode is an attribute chain with a ?. in it: it is null when the
// object of one of its ?. is
type nullSafeNode struct {
	ExpressionNode
	node Node
}

func (n *nullCheckNode) evaluate(ctx *RenderContext) (interface{}, error) {
	value, err := ctx.EvaluateExpression(n.node)
	if err == nil && value == nil {
		return nil, errNullSafe
	}
	return value, err
}

func (n *nullSafeNode) evaluate(ctx *RenderContext) (interface{}, error) {
	value, err := ctx.EvaluateExpression(n.node)
	if errors.Is(err, errNullSafe) {
		return nil, nil
	}
	return value, err
}

func (n *nullCheckNode) Render(w io.Writer, ctx *RenderContext) error {
	return renderExpression(w, ctx, n)
}

func (n *nullSafeNode) Render(w io.Writer, ctx *RenderContext) error {
	return renderExpression(w, ctx, n)
}

// renderExpression writes the value of an expression node
func renderExpression(w io.Writer, ctx *RenderContext, n Node) error {
	value, err := ctx.EvaluateExpression(n)
	if err != nil {
		return err
	}
	_, err = WriteString(w, ctx.ToString(value))
	return err
}
