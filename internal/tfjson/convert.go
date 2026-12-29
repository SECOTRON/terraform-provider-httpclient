// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package tfjson converts between Terraform values and JSON values.
//
// JSON values are nil, bool, string, json.Number, []any and map[string]any.
package tfjson

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// ErrUnknown reports a value that is not known until apply.
var ErrUnknown = errors.New("value is not known yet")

const precision = 512

// Unknown stands for an unknown value in the result of ToJSONMarked. A NUL byte
// keeps it apart from real text.
const Unknown = "\x00unknown"

// ToJSON converts a Terraform value to a JSON value.
func ToJSON(v attr.Value) (any, error) { return convert(v, false) }

// ToJSONMarked is ToJSON with Unknown in place of values that are not known yet.
func ToJSONMarked(v attr.Value) (any, error) { return convert(v, true) }

func convert(v attr.Value, marked bool) (any, error) {
	if v == nil {
		return nil, nil
	}
	if v.IsUnknown() {
		if marked {
			return Unknown, nil
		}
		return nil, ErrUnknown
	}
	if v.IsNull() {
		return nil, nil
	}
	switch v := v.(type) {
	case types.Dynamic:
		return convert(v.UnderlyingValue(), marked)
	case types.String:
		return v.ValueString(), nil
	case types.Bool:
		return v.ValueBool(), nil
	case types.Number:
		return number(v.ValueBigFloat()), nil
	case types.Int64:
		return json.Number(fmt.Sprint(v.ValueInt64())), nil
	case types.List:
		return array(v.Elements(), marked)
	case types.Set:
		return array(v.Elements(), marked)
	case types.Tuple:
		return array(v.Elements(), marked)
	case types.Map:
		return object(v.Elements(), marked)
	case types.Object:
		return object(v.Attributes(), marked)
	}
	return nil, fmt.Errorf("unsupported type %T", v)
}

func number(f *big.Float) json.Number {
	if f.IsInt() {
		return json.Number(f.Text('f', 0))
	}
	// Shortest text that reads back as the same number at our precision.
	short := f.Text('g', 40)
	if back, _, err := big.ParseFloat(short, 10, f.Prec(), big.ToNearestEven); err == nil && back.Cmp(f) == 0 {
		return json.Number(short)
	}
	return json.Number(f.Text('g', -1))
}

func array(vs []attr.Value, marked bool) (any, error) {
	out := make([]any, len(vs))
	for i, e := range vs {
		j, err := convert(e, marked)
		if err != nil {
			return nil, err
		}
		out[i] = j
	}
	return out, nil
}

func object(vs map[string]attr.Value, marked bool) (any, error) {
	out := make(map[string]any, len(vs))
	for k, e := range vs {
		j, err := convert(e, marked)
		if err != nil {
			return nil, err
		}
		out[k] = j
	}
	return out, nil
}

// FromJSON converts a JSON value to a Terraform value. like, when not nil, is a
// configured value whose types are kept wherever the JSON value allows it.
func FromJSON(v any, like attr.Value) (attr.Value, error) {
	if d, ok := like.(types.Dynamic); ok {
		if v == nil {
			return types.DynamicNull(), nil
		}
		inner, err := FromJSON(v, d.UnderlyingValue())
		if err != nil {
			return nil, err
		}
		return types.DynamicValue(inner), nil
	}
	switch v := v.(type) {
	case nil:
		return null(like)
	case bool:
		return types.BoolValue(v), nil
	case string:
		return types.StringValue(v), nil
	case json.Number:
		f, _, err := big.ParseFloat(v.String(), 10, precision, big.ToNearestEven)
		if err != nil {
			return nil, fmt.Errorf("number %q: %w", v, err)
		}
		return types.NumberValue(f), nil
	case []any:
		return fromArray(v, like)
	case map[string]any:
		return fromObject(v, like)
	}
	return nil, fmt.Errorf("unsupported JSON type %T", v)
}

func null(like attr.Value) (attr.Value, error) {
	if like == nil {
		return types.DynamicNull(), nil
	}
	ctx := context.Background()
	t := like.Type(ctx)
	return t.ValueFromTerraform(ctx, nullOf(ctx, t))
}

func fromArray(v []any, like attr.Value) (attr.Value, error) {
	var hints []attr.Value
	var elem attr.Type
	switch l := like.(type) {
	case types.List:
		hints, elem = l.Elements(), l.ElementType(context.Background())
	case types.Set:
		hints, elem = l.Elements(), l.ElementType(context.Background())
	case types.Tuple:
		hints = l.Elements()
	}
	vals := make([]attr.Value, len(v))
	ts := make([]attr.Type, len(v))
	same := elem != nil
	for i, e := range v {
		var hint attr.Value
		switch {
		case i < len(hints):
			hint = hints[i]
		case len(hints) > 0:
			hint = hints[0]
		}
		c, err := FromJSON(e, hint)
		if err != nil {
			return nil, err
		}
		vals[i], ts[i] = c, c.Type(context.Background())
		same = same && ts[i].Equal(elem)
	}
	if same {
		if _, ok := like.(types.Set); ok {
			s, d := types.SetValue(elem, vals)
			if !d.HasError() {
				return s, nil
			}
		} else if l, d := types.ListValue(elem, vals); !d.HasError() {
			return l, nil
		}
	}
	t, d := types.TupleValue(ts, vals)
	if d.HasError() {
		return nil, fmt.Errorf("tuple: %s", d.Errors()[0].Detail())
	}
	return t, nil
}

func fromObject(v map[string]any, like attr.Value) (attr.Value, error) {
	hints := map[string]attr.Value{}
	var elem attr.Type
	switch l := like.(type) {
	case types.Map:
		hints, elem = l.Elements(), l.ElementType(context.Background())
	case types.Object:
		hints = l.Attributes()
	}
	vals := make(map[string]attr.Value, len(v))
	ts := make(map[string]attr.Type, len(v))
	same := elem != nil
	for k, e := range v {
		c, err := FromJSON(e, hints[k])
		if err != nil {
			return nil, err
		}
		vals[k], ts[k] = c, c.Type(context.Background())
		same = same && ts[k].Equal(elem)
	}
	if same {
		if m, d := types.MapValue(elem, vals); !d.HasError() {
			return m, nil
		}
	}
	o, d := types.ObjectValue(ts, vals)
	if d.HasError() {
		return nil, fmt.Errorf("object: %s", d.Errors()[0].Detail())
	}
	return o, nil
}

func nullOf(ctx context.Context, t attr.Type) tftypes.Value {
	return tftypes.NewValue(t.TerraformType(ctx), nil)
}
