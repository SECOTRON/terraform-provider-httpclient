// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package expr evaluates JMESPath expressions and expands captured values.
//
// Values are JSON values: nil, bool, string, json.Number, []any and map[string]any.
package expr

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"

	"github.com/jmespath/go-jmespath"
)

// Validate reports whether expression is valid JMESPath.
func Validate(expression string) error {
	if _, err := jmespath.Compile(expression); err != nil {
		return fmt.Errorf("invalid JMESPath expression %q: %w", expression, err)
	}
	return nil
}

// Eval evaluates expression against data, which it does not modify. Numbers too
// large or precise for a float64 pass through unchanged but cannot be compared.
func Eval(expression string, data any) (any, error) {
	compiled, err := jmespath.Compile(expression)
	if err != nil {
		return nil, fmt.Errorf("invalid JMESPath expression %q: %w", expression, err)
	}
	out, err := compiled.Search(toFloats(data))
	if err != nil {
		return nil, fmt.Errorf("JMESPath expression %q: %w", expression, err)
	}
	return fromFloats(out)
}

// EvalBool evaluates an expression that must return true or false.
func EvalBool(expression string, data any) (bool, error) {
	v, err := Eval(expression, data)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("JMESPath expression %q must return a boolean, but returned %s", expression, kind(v))
	}
	return b, nil
}

// kind names a JSON type without showing the value, which may be secret.
func kind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "a boolean"
	case string:
		return "a string"
	case json.Number:
		return "a number"
	case []any:
		return "a list"
	}
	return "an object"
}

func toFloats(v any) any {
	switch v := v.(type) {
	case json.Number:
		if f, ok := exactFloat(v.String()); ok {
			return f
		}
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = toFloats(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = toFloats(e)
		}
		return out
	}
	return v
}

// exactFloat converts s only if printing the result gives the same number back.
func exactFloat(s string) (float64, bool) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	want, _, err := big.ParseFloat(s, 10, 512, big.ToNearestEven)
	if err != nil {
		return 0, false
	}
	got, _, err := big.ParseFloat(strconv.FormatFloat(f, 'g', -1, 64), 10, 512, big.ToNearestEven)
	return f, err == nil && got.Cmp(want) == 0
}

func fromFloats(v any) (any, error) {
	switch v := v.(type) {
	case float64:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		return json.Number(b), nil
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			c, err := fromFloats(e)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			c, err := fromFloats(e)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	}
	return v, nil
}
