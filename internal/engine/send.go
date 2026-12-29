// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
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
	if resp != nil {
		text = fmt.Sprintf("%s %s returned status %d: %s", c.request.Method, c.request.Path, resp.Status, err)
		if len(resp.Raw) > 0 && c.request.ResponseFormat != "base64" {
			text += "\n\nResponse: " + string(resp.Raw)
		}
	}
	return &failure{e.client.Redact(text, c.secrets...), err}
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

// isAbsent reports whether resp says that the object does not exist. An
// expression is only trusted on a response the API meant as an answer, so a
// login or server error is never mistaken for a missing object.
func (e *Engine) isAbsent(a Absent, c call, resp httpx.Response) (bool, error) {
	statuses := a.Status
	if len(statuses) == 0 && a.When == "" {
		statuses = []int{404}
	}
	if slices.Contains(statuses, resp.Status) {
		return true, nil
	}
	s := resp.Status
	answer := c.expectedStatus(s) || s >= 400 && s < 500 && s != 401 && s != 403 && s != 407 && s != 408 && s != 429
	if a.When == "" || !answer || !resp.JSON {
		return false, nil
	}
	absent, err := expr.EvalBool(a.When, resp.Body)
	if err != nil {
		return false, e.fail(c, &resp, fmt.Errorf("absent.when: %w", err))
	}
	return absent, nil
}
