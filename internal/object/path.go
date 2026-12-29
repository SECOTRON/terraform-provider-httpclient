// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package object compares the fields a user manages with what an API returns.
//
// Values are JSON values: nil, bool, string, json.Number, []any and map[string]any.
// Paths are dot-separated object keys. A path through a list applies to every element.
package object

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Rules change how fields are compared.
type Rules struct {
	// ListKeys names the field that identifies each element of a list, by list
	// path. The value "*" compares a list of scalars without order.
	ListKeys map[string]string
	// Ignore lists paths whose remote value is not looked at.
	Ignore []string
}

func (r Rules) ignored(path string) bool {
	for _, i := range r.Ignore {
		if path == i || strings.HasPrefix(path, i+".") {
			return true
		}
	}
	return false
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// Covers reports whether a rule path and a changed path overlap: they are equal
// or one contains the other.
func Covers(rule, path string) bool {
	return rule == path || rule == "" || path == "" ||
		strings.HasPrefix(path, rule+".") || strings.HasPrefix(rule, path+".")
}

// canon returns text that is equal for equal JSON values, whatever the notation
// of their numbers.
func canon(v any) string {
	switch v := v.(type) {
	case json.Number:
		f, _, err := big.ParseFloat(v.String(), 10, 512, big.ToNearestEven)
		if err != nil {
			return "n:" + v.String()
		}
		return "n:" + f.Text('g', 100)
	case string:
		return fmt.Sprintf("s:%q", v)
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = canon(e)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		parts := make([]string, 0, len(v))
		for k, e := range v {
			parts = append(parts, fmt.Sprintf("%q:%s", k, canon(e)))
		}
		sort.Strings(parts)
		return "{" + strings.Join(parts, ",") + "}"
	}
	return fmt.Sprintf("%T:%v", v, v)
}

// index maps the key of each element to its position.
func index(list []any, path, key string) (map[string]int, error) {
	out := make(map[string]int, len(list))
	for i, e := range list {
		m, _ := e.(map[string]any)
		k, ok := m[key]
		if !ok || k == nil {
			return nil, fmt.Errorf("list %q: element %d has no key field %q", path, i, key)
		}
		c := canon(k)
		if _, dup := out[c]; dup {
			return nil, fmt.Errorf("list %q: two elements have the same value for key field %q", path, key)
		}
		out[c] = i
	}
	return out, nil
}
