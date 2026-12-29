// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/tfjson"
)

var _ resource.ResourceWithImportState = (*objectResource)(nil)

const importHelp = `

The import ID is a JSON document, because an import cannot see the configuration. "read" holds the read settings, "body" the fields to manage, whose values may be null, and "captured" the captured values the requests need. For example:

  {"read": {"path": "/objects/{captured.id}"}, "body": {"name": null}, "captured": {"id": "42"}}`

func (r *objectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fail := func(format string, args ...any) {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf(format, args...)+importHelp)
	}
	d := json.NewDecoder(strings.NewReader(req.ID))
	d.UseNumber()
	var id map[string]any
	if err := d.Decode(&id); err != nil || d.More() {
		fail("The import ID is not a JSON object.")
		return
	}
	for _, key := range slices.Sorted(maps.Keys(id)) {
		if !slices.Contains([]string{"read", "body", "captured"}, key) {
			fail("Unknown key %q.", key)
		}
	}
	for _, key := range []string{"read", "body"} {
		if id[key] == nil {
			fail("The key %q is missing.", key)
		}
	}
	captured, ok := id["captured"].(map[string]any)
	if !ok && id["captured"] != nil {
		fail("captured must be an object.")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	readType, diags := resp.State.Schema.TypeAtPath(ctx, path.Root("read"))
	resp.Diagnostics.Append(diags...)
	read, err := typed(ctx, readType, id["read"], "read")
	if err != nil {
		fail("%s.", err)
		return
	}
	if o, ok := read.(types.Object); ok && o.Attributes()["path"].IsNull() {
		fail("read.path is missing.")
		return
	}
	body, err := tfjson.FromJSON(id["body"], nil)
	if err != nil {
		fail("body: %s.", err)
		return
	}
	values, err := capturedValue(captured)
	if err != nil {
		fail("captured: %s.", err)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("read"), read)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("body"), types.DynamicValue(body))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("captured"), values)...)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, []byte("true"))...)
}

// typed converts JSON to a value of type t. at names the value in errors.
func typed(ctx context.Context, t attr.Type, v any, at string) (attr.Value, error) {
	if v == nil {
		return t.ValueFromTerraform(ctx, tftypes.NewValue(t.TerraformType(ctx), nil))
	}
	wrong := fmt.Errorf("%s has the wrong type", at)
	switch t := t.(type) {
	case types.ObjectType:
		m, ok := v.(map[string]any)
		if !ok {
			return nil, wrong
		}
		for _, k := range slices.Sorted(maps.Keys(m)) {
			if _, ok := t.AttrTypes[k]; !ok {
				return nil, fmt.Errorf("unknown setting %s.%s", at, k)
			}
		}
		values := make(map[string]attr.Value, len(t.AttrTypes))
		for k, et := range t.AttrTypes {
			e, err := typed(ctx, et, m[k], at+"."+k)
			if err != nil {
				return nil, err
			}
			values[k] = e
		}
		return types.ObjectValueMust(t.AttrTypes, values), nil
	case types.MapType:
		m, ok := v.(map[string]any)
		if !ok {
			return nil, wrong
		}
		values := make(map[string]attr.Value, len(m))
		for k, e := range m {
			c, err := typed(ctx, t.ElemType, e, at+"."+k)
			if err != nil {
				return nil, err
			}
			values[k] = c
		}
		return types.MapValueMust(t.ElemType, values), nil
	case types.ListType:
		l, ok := v.([]any)
		if !ok {
			return nil, wrong
		}
		values := make([]attr.Value, len(l))
		for i, e := range l {
			c, err := typed(ctx, t.ElemType, e, fmt.Sprintf("%s[%d]", at, i))
			if err != nil {
				return nil, err
			}
			values[i] = c
		}
		return types.ListValueMust(t.ElemType, values), nil
	}
	if t.Equal(types.Int64Type) {
		n, ok := v.(json.Number)
		if !ok {
			return nil, wrong
		}
		i, err := n.Int64()
		if err != nil {
			return nil, wrong
		}
		return types.Int64Value(i), nil
	}
	c, err := tfjson.FromJSON(v, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", at, err)
	}
	if t.Equal(types.DynamicType) {
		return types.DynamicValue(c), nil
	}
	if !c.Type(ctx).Equal(t) {
		return nil, wrong
	}
	return c, nil
}
