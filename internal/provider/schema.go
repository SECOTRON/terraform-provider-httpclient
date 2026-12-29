// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Resource attributes also satisfy the attribute interfaces of providers, data
// sources, ephemeral resources and actions, so all of them share these helpers.

func optString(text string) schema.StringAttribute {
	return schema.StringAttribute{Optional: true, MarkdownDescription: text}
}

func optSecret(text string) schema.StringAttribute {
	return schema.StringAttribute{Optional: true, Sensitive: true, MarkdownDescription: text}
}

func reqString(text string) schema.StringAttribute {
	return schema.StringAttribute{Required: true, MarkdownDescription: text}
}

func reqSecret(text string) schema.StringAttribute {
	return schema.StringAttribute{Required: true, Sensitive: true, MarkdownDescription: text}
}

func optBool(text string) schema.BoolAttribute {
	return schema.BoolAttribute{Optional: true, MarkdownDescription: text}
}

func optInt(text string) schema.Int64Attribute {
	return schema.Int64Attribute{Optional: true, MarkdownDescription: text}
}

func optDynamic(text string) schema.DynamicAttribute {
	return schema.DynamicAttribute{Optional: true, MarkdownDescription: text}
}

func optStrings(text string) schema.ListAttribute {
	return schema.ListAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: text}
}

func optStringMap(text string) schema.MapAttribute {
	return schema.MapAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: text}
}

func optObject(text string, attributes map[string]schema.Attribute) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{Optional: true, MarkdownDescription: text, Attributes: attributes}
}

func headersAttribute(text string) schema.MapAttribute {
	return schema.MapAttribute{Optional: true, Sensitive: true, ElementType: types.StringType, MarkdownDescription: text}
}

func retryAttribute(text string) schema.SingleNestedAttribute {
	return optObject(text, map[string]schema.Attribute{
		"max_attempts": optInt("Total number of attempts. Default `4`; `1` turns retries off."),
		"min_wait":     optString("Wait before the first retry; it doubles each time. Default `1s`."),
		"max_wait":     optString("Longest wait between attempts, also for `Retry-After`. Default `30s`."),
	})
}
