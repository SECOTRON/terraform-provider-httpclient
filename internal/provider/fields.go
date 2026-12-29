// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/tfjson"
)

// fields reads the attributes of an object value. Null, unknown and undeclared
// attributes read as zero values, so the same code serves validation, planning
// and applying, and every kind of operation.
type fields struct {
	at     path.Path
	values map[string]attr.Value
	diags  *diag.Diagnostics
}

func newFields(v types.Object, diags *diag.Diagnostics) fields {
	return fields{path.Empty(), v.Attributes(), diags}
}

func (f fields) path(name string) path.Path {
	if len(f.at.Steps()) == 0 {
		return path.Root(name)
	}
	return f.at.AtName(name)
}

func (f fields) fail(name, summary, detail string) {
	f.diags.AddAttributeError(f.path(name), summary, detail)
}

// set reports whether name has a value, known or not.
func (f fields) set(name string) bool {
	v := f.values[name]
	return v != nil && !v.IsNull()
}

func (f fields) known(name string) bool { return f.set(name) && !f.values[name].IsUnknown() }

func (f fields) object(name string) (fields, bool) {
	v, ok := f.values[name].(types.Object)
	if !ok || v.IsNull() || v.IsUnknown() {
		return fields{at: f.path(name), diags: f.diags}, false
	}
	return fields{f.path(name), v.Attributes(), f.diags}, true
}

func (f fields) str(name string) string {
	v, _ := f.values[name].(types.String)
	return v.ValueString()
}

func (f fields) strOr(name, fallback string) string {
	if f.known(name) {
		return f.str(name)
	}
	return fallback
}

func (f fields) boolean(name string) bool {
	v, _ := f.values[name].(types.Bool)
	return v.ValueBool()
}

func (f fields) integer(name string) int {
	v, _ := f.values[name].(types.Int64)
	return int(v.ValueInt64())
}

func (f fields) stringMap(name string) map[string]string {
	v, _ := f.values[name].(types.Map)
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	out := make(map[string]string, len(v.Elements()))
	for k, e := range v.Elements() {
		if s, ok := e.(types.String); ok && !s.IsNull() && !s.IsUnknown() {
			out[k] = s.ValueString()
		}
	}
	return out
}

func (f fields) list(name string) []attr.Value {
	v, _ := f.values[name].(types.List)
	return v.Elements()
}

func (f fields) stringList(name string) []string {
	var out []string
	for _, e := range f.list(name) {
		if s, ok := e.(types.String); ok && !s.IsNull() && !s.IsUnknown() {
			out = append(out, s.ValueString())
		}
	}
	return out
}

func (f fields) intList(name string) []int {
	var out []int
	for _, e := range f.list(name) {
		if n, ok := e.(types.Int64); ok && !n.IsNull() && !n.IsUnknown() {
			out = append(out, int(n.ValueInt64()))
		}
	}
	return out
}

// json converts name to a JSON value in which tfjson.Unknown stands for unknown parts.
func (f fields) json(name string) any {
	v := f.values[name]
	if v == nil {
		return nil
	}
	j, err := tfjson.ToJSONMarked(v)
	if err != nil {
		f.fail(name, "Unsupported value", err.Error())
	}
	return j
}

func (f fields) duration(name string) time.Duration {
	if !f.known(name) {
		return 0
	}
	d, err := time.ParseDuration(f.str(name))
	if err != nil || d <= 0 {
		f.fail(name, "Invalid duration", fmt.Sprintf("%q is not a duration. Use a number and a unit, such as 30s, 5m or 1h.", f.str(name)))
		return 0
	}
	return d
}

func (f fields) retry(name string) *httpx.Retry {
	r, ok := f.object(name)
	if !ok {
		return nil
	}
	if r.known("max_attempts") && r.integer("max_attempts") < 1 {
		r.fail("max_attempts", "Invalid number of attempts", "max_attempts must be 1 or more. 1 means no retries.")
	}
	return &httpx.Retry{MaxAttempts: r.integer("max_attempts"), MinWait: r.duration("min_wait"), MaxWait: r.duration("max_wait")}
}
