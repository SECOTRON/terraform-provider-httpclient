// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/expr"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/object"
)

// call is a request whose tokens are all resolved.
type call struct {
	op      Op
	request httpx.Request
	secrets []string
	hide    bool // never show the response
}

// prepare resolves every token of op, so that a missing value fails before
// anything is sent. body replaces op.Body.
func prepare(op Op, body any, captured map[string]any, secret Secret, safe bool) (call, error) {
	c := call{op: op, request: httpx.Request{Method: op.Method, Safe: safe,
		ResponseFormat: op.ResponseFormat, Timeout: op.Timeout, Retry: op.Retry}}
	var err error
	if c.request.Path, err = expr.ExpandPath(op.Path, captured); err != nil {
		return c, fmt.Errorf("path: %w", err)
	}
	c.request.Link = expr.Link(op.Path, captured)
	if c.request.Query, err = expandStrings(op.Query, captured); err != nil {
		return c, fmt.Errorf("query: %w", err)
	}
	if c.request.Headers, err = expandStrings(op.Headers, captured); err != nil {
		return c, fmt.Errorf("headers: %w", err)
	}
	c.secrets = append(leaves(secret.Body), httpx.HeaderSecrets(secret.Headers)...)
	c.secrets = append(c.secrets, httpx.HeaderSecrets(c.request.Headers)...)
	if len(secret.Headers) > 0 {
		merged := map[string]string{}
		for _, headers := range []map[string]string{c.request.Headers, secret.Headers} {
			for k, v := range headers {
				merged[strings.ToLower(k)] = v
			}
		}
		c.request.Headers = merged
	}
	if op.Payload != nil {
		if secret.Body != nil {
			return c, errors.New("secret_body can only be used with a JSON body")
		}
		c.request.Payload, err = expandPayload(*op.Payload, captured)
		return c, err
	}
	expanded, err := expr.Expand(body, captured)
	if err != nil {
		return c, fmt.Errorf("body: %w", err)
	}
	c.request.Payload.JSON = object.Merge(expanded, secret.Body)
	return c, nil
}

func expandStrings(in map[string]string, captured map[string]any) (map[string]string, error) {
	if in == nil {
		return nil, nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		s, err := expr.ExpandString(v, captured)
		if err != nil {
			return nil, err
		}
		out[k] = s
	}
	return out, nil
}

func expandPayload(p httpx.Payload, captured map[string]any) (httpx.Payload, error) {
	var err error
	if p.Text != nil {
		s, err := expr.ExpandString(*p.Text, captured)
		if err != nil {
			return p, fmt.Errorf("text: %w", err)
		}
		p.Text = &s
	}
	if p.Form, err = expandStrings(p.Form, captured); err != nil {
		return p, fmt.Errorf("form: %w", err)
	}
	p.Multipart = slices.Clone(p.Multipart)
	for i := range p.Multipart {
		if p.Multipart[i].Value, err = expr.ExpandString(p.Multipart[i].Value, captured); err != nil {
			return p, fmt.Errorf("multipart: %w", err)
		}
	}
	return p, nil
}

// leaves returns every string and number inside v.
func leaves(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case json.Number:
		return []string{v.String()}
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, leaves(e)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, e := range v {
			out = append(out, leaves(e)...)
		}
		return out
	}
	return nil
}

func (e *Engine) send(ctx context.Context, c call) (httpx.Response, error) {
	resp, err := e.client.Do(ctx, c.request)
	if err != nil {
		return resp, e.fail(c, nil, err)
	}
	return resp, nil
}

// failure is an error whose text is safe to show.
type failure struct {
	text string
	err  error
}

func (f *failure) Error() string { return f.text }
func (f *failure) Unwrap() error { return f.err }

// fail describes a failed call, with secrets hidden.
func (e *Engine) fail(c call, resp *httpx.Response, err error) error {
	text := fmt.Sprintf("%s %s: %s", c.request.Method, c.request.Path, err)
	secrets := c.secrets
	if resp != nil {
		text = fmt.Sprintf("%s %s returned status %d: %s", c.request.Method, c.request.Path, resp.Status, err)
		if c.hide {
			secrets = append(slices.Clone(secrets), leaves(resp.Body)...)
			text += "\n\nThe response is not shown, because it may hold secrets."
		} else if len(resp.Raw) > 0 && c.request.ResponseFormat != "base64" {
			text += "\n\nResponse: " + string(resp.Raw)
		}
	}
	return &failure{e.client.Redact(text, secrets...), err}
}

func (c call) expectedStatus(status int) bool {
	if len(c.op.SuccessStatus) == 0 {
		return status >= 200 && status < 300
	}
	return slices.Contains(c.op.SuccessStatus, status)
}

// check applies success_status and success_when.
func (e *Engine) check(c call, resp httpx.Response) error {
	if !c.expectedStatus(resp.Status) {
		return e.fail(c, &resp, errors.New("not a success status"))
	}
	if isHTML(resp) {
		return e.fail(c, &resp, errors.New("the response is an HTML page, not JSON, which often means a login page or a wrong path; "+
			"set response_format to text if this is the expected answer"))
	}
	if c.op.SuccessWhen == "" {
		return nil
	}
	if !resp.JSON {
		return e.fail(c, &resp, errors.New("the response is not JSON, so success_when cannot be checked"))
	}
	ok, err := expr.EvalBool(c.op.SuccessWhen, resp.Body)
	if err != nil {
		return e.fail(c, &resp, fmt.Errorf("success_when: %w", err))
	}
	if !ok {
		return e.fail(c, &resp, fmt.Errorf("success_when is false: %s", c.op.SuccessWhen))
	}
	return nil
}

func isHTML(resp httpx.Response) bool {
	if resp.JSON {
		return false
	}
	start := strings.ToLower(string(bytes.TrimSpace(resp.Raw[:min(len(resp.Raw), 512)])))
	return strings.HasPrefix(start, "<!doctype html") || strings.HasPrefix(start, "<html") ||
		strings.HasPrefix(start, "<") && strings.HasPrefix(resp.Headers["content-type"], "text/html")
}

// isAbsent reports whether the response to a read says that the object does not
// exist. The expression is only used on success statuses: a rejected request
// has another shape, in which any field may be missing.
func (e *Engine) isAbsent(a Absent, c call, resp httpx.Response) (bool, error) {
	if a.matchesStatus(resp.Status) {
		return true, nil
	}
	if a.When == "" || !c.expectedStatus(resp.Status) || !resp.JSON {
		return false, nil
	}
	absent, err := expr.EvalBool(a.When, resp.Body)
	if err != nil {
		return false, e.fail(c, &resp, fmt.Errorf("absent.when: %w", err))
	}
	return absent, nil
}

func (a Absent) matchesStatus(status int) bool {
	if len(a.Status) == 0 && a.When == "" {
		return status == 404
	}
	return slices.Contains(a.Status, status)
}

// matchesGone is matchesStatus for a response that is not a read of the object,
// such as the one to a delete. A status that means absent on a read, say 500,
// may mean there that the delete failed, so only the two unambiguous ones count.
func (a Absent) matchesGone(status int) bool {
	return (status == 404 || status == 410) && a.matchesStatus(status)
}

// confirms returns the part of a that can confirm a failed delete. A server
// error cannot: an outage would fail the delete and the read alike.
func (a Absent) confirms() (Absent, bool) {
	statuses := slices.DeleteFunc(slices.Clone(a.Status), func(s int) bool { return s >= 500 })
	return Absent{Status: statuses, When: a.When}, len(statuses) > 0 || a.When != ""
}
