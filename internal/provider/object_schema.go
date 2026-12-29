// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/expr"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/object"
)

const captureHelp = "In any string of an operation, `{captured.<name>}` is replaced by a value from `capture`, and `{{` and `}}` are literal braces."

func (r *objectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	writeExtra := func(poll string) map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"extra_body": optDynamic("Fields merged over `body` for this request only."),
			"poll":       pollAttribute(poll),
		}
	}
	required := func(a schema.SingleNestedAttribute) schema.SingleNestedAttribute {
		a.Optional, a.Required = false, true
		return a
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "An object behind an HTTP API: created, read, updated in place and deleted with the requests you describe. " +
			"Only the fields in `body` are managed; other fields the API returns are ignored.\n\n" + captureHelp,
		Attributes: map[string]schema.Attribute{
			"body": schema.DynamicAttribute{Required: true, MarkdownDescription: "The fields Terraform manages. " +
				"They are sent on create and update, compared with what `read` returns, and stored in state."},
			"secret_body": schema.DynamicAttribute{Optional: true, WriteOnly: true, MarkdownDescription: "Fields merged over `body` on create and update, but never stored or compared. " +
				"Change `secret_body_version` to send new values."},
			"secret_body_version": optInt("Any number. Changing it sends `secret_body` and `secret_headers` again."),
			"secret_headers": schema.MapAttribute{Optional: true, WriteOnly: true, ElementType: types.StringType,
				MarkdownDescription: "Headers added to create and update, but never stored. Read and delete cannot use them; authenticate those through the provider."},
			"create": required(optObject("Request that creates the object. It sends `body`.",
				operationAttributes("POST", writeExtra("Wait for an asynchronous create.")))),
			"read": optObject("Request that reads the object. Required unless `detect_drift` is `false`.",
				operationAttributes("GET", map[string]schema.Attribute{
					"body":   bodyAttribute(),
					"select": optString("JMESPath expression that picks or reshapes the object in the response."),
					"absent": optObject("Which responses mean that the object does not exist. Default: status 404.", map[string]schema.Attribute{
						"status": schema.ListAttribute{Optional: true, ElementType: types.Int64Type, MarkdownDescription: "Statuses that mean absent when reading. A delete that answers with one of them, other than 404 or 410, has failed."},
						"when": optString("JMESPath expression on the whole response body that is `true` when the object is absent. " +
							"It is only used on a success status; to use it on another status, add that status to `success_status`."),
					}),
					"settle_timeout": optString("How long an absent object is read again after a write. Default `30s`."),
				})),
			"update": optObject("Request that updates the object in place. It sends `body`. Without it, every change replaces the object.",
				operationAttributes("PUT", writeExtra("Wait for an asynchronous update."))),
			"delete": optObject("Request that deletes the object. Required unless `on_destroy` is `forget`. An absent object counts as deleted.",
				operationAttributes("DELETE", map[string]schema.Attribute{
					"body": bodyAttribute(),
					"poll": pollAttribute("Wait for an asynchronous delete. It ends when `until` is true or the object is absent."),
				})),
			"on_destroy":   optString("`delete` (default), or `forget` to leave the object in place when it is removed from Terraform."),
			"detect_drift": optBool("Set to `false` for an API that cannot read the object back. Changes made elsewhere then stay unseen."),
			"replace_on":   optStrings("Paths in `body`, such as `region` or `network.id`, whose change replaces the object."),
			"list_keys": optStringMap("Lists in `body` to compare without order. The key is the path of the list, " +
				"the value the field that identifies an element, or `*` for a list of plain values."),
			"ignore_drift": optStrings("Paths in `body` whose remote value is ignored. Changing them in the configuration still sends an update."),
			"capture": optStringMap("Values to keep for later requests, as JMESPath expressions on `created` (create response), " +
				"`created_headers` (its headers, in lower case) or `read` (the object)."),
			"captured": schema.DynamicAttribute{Computed: true, MarkdownDescription: "The values of `capture`. They are stored in state."},
		},
	}
}

var captureName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

func (r *objectResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)

	forget := f.str("on_destroy") == "forget"
	if f.known("on_destroy") && !forget && f.str("on_destroy") != "delete" {
		f.fail("on_destroy", "Invalid on_destroy", "on_destroy must be delete or forget.")
	}
	if !f.set("delete") && !f.set("on_destroy") {
		f.fail("delete", "Missing delete", "Describe how to delete the object, or set on_destroy = \"forget\" to leave it in place.")
	}
	blind := f.known("detect_drift") && !f.boolean("detect_drift")
	if !f.set("read") && !f.set("detect_drift") {
		f.fail("read", "Missing read", "Describe how to read the object, or set detect_drift = false if the API cannot return it.")
	}
	if f.set("read") && blind {
		f.fail("read", "Conflicting settings", "Remove read or detect_drift = false.")
	}

	created, all := f.checkCaptures(blind)
	early := scope{declared: all, available: created, why: "only values captured from created or created_headers can be used here"}
	late := scope{declared: all, available: all}
	if op, ok := f.object("create"); ok {
		op.checkOperation(scope{declared: all, available: []string{}, why: "nothing is captured before the object is created"})
		op.checkPoll(early, true)
		if f.set("secret_body") && op.payload() != nil {
			op.fail("text", "Conflicting body", "secret_body can only be merged into a JSON body.")
		}
	}
	if op, ok := f.object("read"); ok {
		op.checkOperation(early)
		if absent, ok := op.object("absent"); ok {
			absent.checkExpression("when")
		}
	}
	if op, ok := f.object("update"); ok {
		op.checkOperation(late)
		op.checkPoll(late, true)
	}
	if op, ok := f.object("delete"); ok {
		op.checkOperation(late)
		op.checkPoll(late, false)
	}
	f.toEngine() // reports invalid durations and retry limits
}

// checkCaptures validates capture and returns the names available before the
// first read and all names. Both are nil when capture is not known yet.
func (f fields) checkCaptures(blind bool) (created, all []string) {
	if f.set("capture") && !f.known("capture") {
		return nil, nil
	}
	created, all = []string{}, []string{}
	captures := f.stringMap("capture")
	for _, name := range slices.Sorted(maps.Keys(captures)) {
		source, err := engine.CaptureSource(captures[name])
		if err == nil {
			err = expr.Validate(captures[name])
		}
		if err == nil && !captureName.MatchString(name) {
			err = fmt.Errorf("%q is not a valid name; use letters, digits, _ and -", name)
		}
		if err == nil && blind && source == "read" {
			err = fmt.Errorf("%q needs a read, but detect_drift is false", name)
		}
		if err != nil {
			f.diags.AddAttributeError(f.path("capture").AtMapKey(name), "Invalid capture", err.Error()+".")
		}
		all = append(all, name)
		if source != "read" {
			created = append(created, name)
		}
	}
	return created, all
}

func (f fields) rules() object.Rules {
	return object.Rules{ListKeys: f.stringMap("list_keys"), Ignore: f.stringList("ignore_drift")}
}

// toEngine describes the object, without its captured values.
func (f fields) toEngine() engine.Object {
	o := engine.Object{Body: f.json("body"), Capture: f.stringMap("capture"), Rules: f.rules()}
	if op, ok := f.object("create"); ok {
		o.Create = op.operation("POST")
	}
	if op, ok := f.object("read"); ok {
		o.Read = &engine.ReadOp{Op: op.operation("GET"), Select: op.str("select"), SettleTimeout: op.duration("settle_timeout")}
		if absent, ok := op.object("absent"); ok {
			o.Read.Absent = engine.Absent{Status: absent.intList("status"), When: absent.str("when")}
		}
	}
	if op, ok := f.object("update"); ok {
		update := op.operation("PUT")
		o.Update = &update
	}
	if op, ok := f.object("delete"); ok && f.str("on_destroy") != "forget" {
		del := op.operation("DELETE")
		o.Delete = &del
	}
	return o
}

// secret reads the write-only attributes, which only the configuration holds.
func (f fields) secret() engine.Secret {
	return engine.Secret{Body: f.json("secret_body"), Headers: f.stringMap("secret_headers")}
}
