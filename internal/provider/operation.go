// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/expr"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
)

// requestAttributes are the attributes every request has. extra is added to them.
func requestAttributes(defaultMethod string, extra map[string]schema.Attribute) map[string]schema.Attribute {
	out := map[string]schema.Attribute{
		"method":  optString("HTTP method. Default `" + defaultMethod + "`."),
		"path":    reqString("Path appended to `base_url`. Captured values are URL-escaped. A path that is only a token, such as `{captured.location}`, may also hold a link on the same host."),
		"query":   optStringMap("Query parameters."),
		"headers": headersAttribute("Headers for this request. They are stored in state; put credentials in the provider's `auth` or `headers`."),
		"text":    optString("Send this text instead of JSON. Set `Content-Type` in `headers`; the default is `text/plain`."),
		"form":    optStringMap("Send these fields as `application/x-www-form-urlencoded` instead of JSON."),
		"file":    optString("Send the contents of this local file instead of JSON."),
		"multipart": schema.ListNestedAttribute{Optional: true, MarkdownDescription: "Send these parts as `multipart/form-data` instead of JSON.",
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"name":         reqString("Field name."),
				"value":        optString("Text value. Conflicts with `file`."),
				"file":         optString("Path of a local file to send."),
				"filename":     optString("File name to report. Default: the name of `file`."),
				"content_type": optString("Content type of this part."),
			}}},
		"response_format": optString("`json` (default), `text` or `base64`. The last two expose the response as `{ content = \"...\" }`."),
		"success_status": schema.ListAttribute{Optional: true, ElementType: types.Int64Type,
			MarkdownDescription: "Statuses that mean success. Default: any 2xx."},
		"success_when": optString("JMESPath expression on the response body that must be `true` for the request to count as successful."),
		"retry":        retryAttribute("Retry limits for this request, in place of the provider's."),
	}
	maps.Copy(out, extra)
	return out
}

func operationAttributes(defaultMethod string, extra map[string]schema.Attribute) map[string]schema.Attribute {
	out := requestAttributes(defaultMethod, extra)
	out["timeout"] = optString("Time limit for one attempt, in place of the provider's.")
	return out
}

func bodyAttribute() schema.DynamicAttribute { return optDynamic("JSON body to send.") }

func pollAttribute(text string) schema.SingleNestedAttribute {
	return optObject(text, requestAttributes("GET", map[string]schema.Attribute{
		"body":      bodyAttribute(),
		"until":     optString("JMESPath expression on the response body that is `true` when the work is done."),
		"fail_when": optString("JMESPath expression on the response body that is `true` when the work has failed."),
		"interval":  optString("Wait between polls. Default `5s`."),
		"timeout":   optString("Time limit for the whole wait. Default `10m`."),
	}))
}

// operation reads a request. Validation problems other than durations are left
// to checkOperation.
func (f fields) operation(defaultMethod string) engine.Op {
	op := engine.Op{
		Method: f.strOr("method", defaultMethod), Path: f.str("path"), Query: f.stringMap("query"), Headers: f.stringMap("headers"),
		Body: f.json("body"), ExtraBody: f.json("extra_body"), ResponseFormat: f.str("response_format"),
		Timeout: f.duration("timeout"), Retry: f.retry("retry"),
		SuccessStatus: f.intList("success_status"), SuccessWhen: f.str("success_when"), Payload: f.payload(),
	}
	if poll, ok := f.object("poll"); ok {
		op.Poll = &engine.Poll{Op: poll.operation("GET"), Until: poll.str("until"), FailWhen: poll.str("fail_when"),
			Interval: poll.duration("interval"), Timeout: poll.duration("timeout")}
		op.Poll.Op.Timeout = 0 // timeout limits the whole wait here, not one attempt
	}
	return op
}

func (f fields) payload() *httpx.Payload {
	var p httpx.Payload
	switch {
	case f.known("text"):
		s := f.str("text")
		p.Text = &s
	case f.known("form"):
		p.Form = f.stringMap("form")
	case f.known("file"):
		p.File = f.str("file")
	case f.known("multipart"):
		p.Multipart = []httpx.Part{}
		for _, e := range f.list("multipart") {
			if o, ok := e.(types.Object); ok {
				part := fields{f.path("multipart"), o.Attributes(), f.diags}
				p.Multipart = append(p.Multipart, httpx.Part{Name: part.str("name"), Value: part.str("value"),
					FilePath: part.str("file"), FileName: part.str("filename"), ContentType: part.str("content_type")})
			}
		}
	default:
		return nil
	}
	return &p
}

var methodPattern = regexp.MustCompile(`^[A-Z]+$`)

// scope is the set of captured values an operation may use.
type scope struct {
	declared  []string // every capture; nil when they are not known yet
	available []string
	why       string // why the others are not available
}

func (s scope) check(v any) error {
	if s.declared == nil {
		return nil
	}
	if err := expr.ValidateTokens(v, s.declared); err != nil {
		return err
	}
	if err := expr.ValidateTokens(v, s.available); err != nil {
		return errors.New("a captured value used here is not available: " + s.why)
	}
	return nil
}

func (f fields) checkExpression(name string) {
	if f.known(name) {
		if err := expr.Validate(f.str(name)); err != nil {
			f.fail(name, "Invalid expression", err.Error())
		}
	}
}

func (f fields) checkOperation(s scope) {
	if f.known("method") && !methodPattern.MatchString(f.str("method")) {
		f.fail("method", "Invalid method", fmt.Sprintf("%q is not an HTTP method. Write it in capitals, such as POST.", f.str("method")))
	}
	if format := f.str("response_format"); !slices.Contains([]string{"", "json", "text", "base64"}, format) {
		f.fail("response_format", "Invalid response format", "response_format must be json, text or base64.")
	}
	for _, status := range f.intList("success_status") {
		if status < 100 || status > 599 {
			f.fail("success_status", "Invalid status", fmt.Sprintf("%d is not an HTTP status.", status))
		}
	}
	for _, name := range []string{"success_when", "select", "until", "fail_when"} {
		f.checkExpression(name)
	}
	var kinds []string
	for _, name := range []string{"body", "extra_body", "text", "form", "file", "multipart"} {
		if f.set(name) {
			kinds = append(kinds, name)
		}
	}
	if len(kinds) > 1 {
		f.fail(kinds[1], "More than one body", fmt.Sprintf("Set only one of %v.", kinds))
	}
	var parts []any
	for _, e := range f.list("multipart") {
		if o, ok := e.(types.Object); ok {
			part := fields{f.path("multipart"), o.Attributes(), f.diags}
			if part.set("value") == part.set("file") {
				f.fail("multipart", "Invalid part", fmt.Sprintf("Part %q must have either a value or a file.", part.str("name")))
			}
			parts = append(parts, part.str("value"))
		}
	}
	for name, v := range map[string]any{"path": f.str("path"), "query": anyMap(f.stringMap("query")), "headers": anyMap(f.stringMap("headers")),
		"body": f.json("body"), "extra_body": f.json("extra_body"), "text": f.str("text"), "form": anyMap(f.stringMap("form")), "multipart": parts} {
		if err := s.check(v); err != nil {
			f.fail(name, "Invalid token", err.Error()+".")
		}
	}
}

func (f fields) checkPoll(s scope, needsUntil bool) {
	poll, ok := f.object("poll")
	if !ok {
		return
	}
	poll.checkOperation(s)
	if needsUntil && !poll.set("until") {
		f.fail("poll", "Missing until", "Set until to an expression that is true when the work is done.")
	}
}

func anyMap(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
