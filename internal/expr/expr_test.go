// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package expr

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type m = map[string]any

func TestEvalBool(t *testing.T) {
	for _, c := range []struct {
		expr string
		data any
		want bool
	}{
		{"Success", m{"Success": false}, false},
		{"Success", m{"Success": true}, true},
		{"code == `0`", m{"code": json.Number("0")}, true},
		{"code == `0`", m{"code": json.Number("0.0")}, true},
		{"code > `1`", m{"code": json.Number("2")}, true},
		{"state == 'done'", m{"state": "done"}, true},
	} {
		if got, err := EvalBool(c.expr, c.data); err != nil || got != c.want {
			t.Errorf("%s: got %v, %v", c.expr, got, err)
		}
	}
	for _, data := range []any{m{}, m{"Success": "true"}, nil} {
		if _, err := EvalBool("Success", data); err == nil || !strings.Contains(err.Error(), "boolean") {
			t.Errorf("%v: want an error about a boolean, got %v", data, err)
		}
	}
}

func TestEval(t *testing.T) {
	for _, c := range []struct {
		expr string
		data any
		want any
	}{
		{"id", m{"id": json.Number("9007199254740993")}, json.Number("9007199254740993")},
		{"id", m{"id": json.Number("1000000")}, json.Number("1000000")},
		{"id", m{"id": json.Number("0.1")}, json.Number("0.1")},
		{"length(l)", m{"l": []any{"a", "b"}}, json.Number("2")},
		{"[?id==`2`] | [0]", []any{m{"id": json.Number("1")}, m{"id": json.Number("2"), "n": nil}}, m{"id": json.Number("2"), "n": nil}},
		{"missing", m{}, nil},
	} {
		got, err := Eval(c.expr, c.data)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %#v, %v; want %#v", c.expr, got, err, c.want)
		}
	}
}

func TestEvalDoesNotChangeInput(t *testing.T) {
	data := m{"a": []any{json.Number("1")}}
	if _, err := Eval("a", data); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data, m{"a": []any{json.Number("1")}}) {
		t.Errorf("input changed to %#v", data)
	}
}

func TestValidate(t *testing.T) {
	if err := Validate("a.b[?c=='d']"); err != nil {
		t.Error(err)
	}
	if err := Validate("a.["); err == nil || !strings.Contains(err.Error(), "a.[") {
		t.Errorf("want an error naming the expression, got %v", err)
	}
}

func TestExpand(t *testing.T) {
	captured := m{"id": json.Number("7"), "name": "n", "on": true, "obj": m{"k": "v"}}
	for _, c := range []struct{ in, want any }{
		{m{"D": "{captured.id}"}, m{"D": json.Number("7")}},
		{m{"D": "x-{captured.id}"}, m{"D": "x-7"}},
		{[]any{"{captured.on}", "{captured.name}{captured.id}"}, []any{true, "n7"}},
		{"{captured.obj}", m{"k": "v"}},
		{"{{literal}}", "{literal}"},
		{"{{{captured.name}}}", "{n}"},
		{json.Number("3"), json.Number("3")},
		{nil, nil},
	} {
		got, err := Expand(c.in, captured)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %#v, %v; want %#v", c.in, got, err, c.want)
		}
	}
}

func TestExpandString(t *testing.T) {
	if got, err := ExpandString("{captured.id}", m{"id": json.Number("7")}); err != nil || got != "7" {
		t.Errorf("%q %v", got, err)
	}
}

func TestExpandErrors(t *testing.T) {
	if _, err := Expand("{captured.id}", m{"id": nil}); !errors.Is(err, ErrNullCapture) {
		t.Errorf("null: %v", err)
	}
	for in, want := range map[string]string{
		"{captured.nope}": "nope",
		"x{captured.obj}": "obj",
		"{open":           "{{",
		"close}":          "}}",
		"{captured.}":     "captured.<name>",
		"{captured.a.b}":  "captured.<name>",
	} {
		if _, err := Expand(in, m{"obj": m{}}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want an error containing %q, got %v", in, want, err)
		}
	}
}

func TestExpandPath(t *testing.T) {
	got, err := ExpandPath("/d/{captured.id}/x", m{"id": "a/b c"})
	if err != nil || got != "/d/a%2Fb%20c/x" {
		t.Errorf("got %q, %v", got, err)
	}
	// Any of these would send the request to a parent or collection address.
	for _, v := range []any{"", ".", ".."} {
		if got, err := ExpandPath("/d/{captured.id}", m{"id": v}); err == nil {
			t.Errorf("%q: want an error, got %q", v, got)
		}
	}
	if _, err := ExpandPath("/d/{captured.id}", m{"id": nil}); !errors.Is(err, ErrNullCapture) {
		t.Errorf("null: %v", err)
	}
}

func TestValidateTokens(t *testing.T) {
	names := []string{"id"}
	if err := ValidateTokens(m{"a": []any{"{captured.id}", "{{x}}", true}}, names); err != nil {
		t.Error(err)
	}
	if err := ValidateTokens(m{"a": "{body.x}"}, names); err == nil || !strings.Contains(err.Error(), "captured.<name>") {
		t.Errorf("body token: %v", err)
	}
	if err := ValidateTokens([]any{"{captured.other}"}, names); err == nil || !strings.Contains(err.Error(), "other") {
		t.Errorf("undeclared: %v", err)
	}
}
