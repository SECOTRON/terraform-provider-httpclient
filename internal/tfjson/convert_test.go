// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package tfjson

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func num(s string) types.Number {
	f, _, err := big.ParseFloat(s, 10, 512, big.ToNearestEven)
	if err != nil {
		panic(err)
	}
	return types.NumberValue(f)
}

func obj(m map[string]attr.Value) types.Object {
	ts := map[string]attr.Type{}
	for k, v := range m {
		ts[k] = v.Type(context.Background())
	}
	return types.ObjectValueMust(ts, m)
}

func tup(vs ...attr.Value) types.Tuple {
	ts := make([]attr.Type, len(vs))
	for i, v := range vs {
		ts[i] = v.Type(context.Background())
	}
	if vs == nil {
		vs = []attr.Value{}
	}
	return types.TupleValueMust(ts, vs)
}

func str(s string) types.String { return types.StringValue(s) }

func TestRoundTrip(t *testing.T) {
	cases := map[string]attr.Value{
		"object":       obj(map[string]attr.Value{"a": str("x"), "n": num("1.5"), "b": types.BoolValue(true)}),
		"tuple":        tup(str("a"), num("1")),
		"list":         types.ListValueMust(types.StringType, []attr.Value{str("a"), str("b")}),
		"set":          types.SetValueMust(types.StringType, []attr.Value{str("a"), str("b")}),
		"map":          types.MapValueMust(types.StringType, map[string]attr.Value{"k": str("v")}),
		"big integer":  num("9007199254740993"),
		"decimal":      num("0.1"),
		"null string":  obj(map[string]attr.Value{"x": types.StringNull()}),
		"null dynamic": obj(map[string]attr.Value{"x": types.DynamicNull()}),
		"empty tuple":  tup(),
		"empty object": obj(map[string]attr.Value{}),
		"empty list":   types.ListValueMust(types.StringType, []attr.Value{}),
		"nested":       obj(map[string]attr.Value{"o": obj(map[string]attr.Value{"t": tup(obj(map[string]attr.Value{"k": str("v")}))})}),
		"dynamic":      types.DynamicValue(obj(map[string]attr.Value{"a": str("x")})),
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			j, err := ToJSON(v)
			if err != nil {
				t.Fatal(err)
			}
			got, err := FromJSON(j, v)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(v) {
				t.Errorf("got %s, want %s", got, v)
			}
		})
	}
}

func TestToJSONNumbers(t *testing.T) {
	for in, want := range map[string]json.Number{"9007199254740993": "9007199254740993", "0.1": "0.1", "1.0": "1", "1e3": "1000"} {
		got, err := ToJSON(num(in))
		if err != nil || got != want {
			t.Errorf("%s: got %v (%v), want %v", in, got, err, want)
		}
	}
}

func TestFromJSONFollowsRemoteShape(t *testing.T) {
	got, err := FromJSON([]any{"a", "b"}, tup(str("a")))
	if err != nil || !got.Equal(tup(str("a"), str("b"))) {
		t.Errorf("longer tuple: %v %v", got, err)
	}
	got, err = FromJSON([]any{"a", json.Number("1")}, types.ListValueMust(types.StringType, []attr.Value{str("a")}))
	if err != nil || !got.Equal(tup(str("a"), num("1"))) {
		t.Errorf("mixed list: %v %v", got, err)
	}
	got, err = FromJSON(json.Number("1.0"), num("1"))
	if err != nil || !got.Equal(num("1")) {
		t.Errorf("1.0: %v %v", got, err)
	}
	got, err = FromJSON("7", num("1"))
	if err != nil || !got.Equal(str("7")) {
		t.Errorf("type change must stay visible: %v %v", got, err)
	}
	got, err = FromJSON(map[string]any{"a": []any{}}, nil)
	if err != nil || !got.Equal(obj(map[string]attr.Value{"a": tup()})) {
		t.Errorf("unguided: %v %v", got, err)
	}
}

func TestToJSONUnknown(t *testing.T) {
	for _, v := range []attr.Value{
		types.StringUnknown(), types.DynamicUnknown(), obj(map[string]attr.Value{"a": types.StringUnknown()}),
	} {
		if _, err := ToJSON(v); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s: err = %v", v, err)
		}
	}
}

func TestToJSONShape(t *testing.T) {
	got, err := ToJSON(obj(map[string]attr.Value{"a": tup(str("x")), "n": types.StringNull()}))
	if err != nil || !reflect.DeepEqual(got, map[string]any{"a": []any{"x"}, "n": nil}) {
		t.Errorf("%#v %v", got, err)
	}
}

func TestToJSONMarked(t *testing.T) {
	got, err := ToJSONMarked(obj(map[string]attr.Value{"a": types.StringUnknown(), "b": tup(str("x"), types.DynamicUnknown())}))
	if err != nil || !reflect.DeepEqual(got, map[string]any{"a": Unknown, "b": []any{"x", Unknown}}) {
		t.Errorf("%#v %v", got, err)
	}
	if got, err := ToJSONMarked(types.DynamicUnknown()); err != nil || got != Unknown {
		t.Errorf("%#v %v", got, err)
	}
}
