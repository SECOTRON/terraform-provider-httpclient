// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/expr"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/object"
)

// Read fetches the object and returns it in the shape of o.Body.
func (e *Engine) Read(ctx context.Context, o Object) Outcome {
	if o.Read == nil {
		return Outcome{Body: o.Body, Captured: o.Captured, Exists: true, Save: true}
	}
	selected, absent, err := e.fetch(ctx, *o.Read, o.Captured, nil)
	if err != nil {
		return Outcome{Err: err}
	}
	if absent {
		return Outcome{}
	}
	body, err := object.Project(o.Body, selected, o.Rules)
	if err != nil {
		return Outcome{Err: err}
	}
	captured, err := capture(o.Capture, o.Captured, map[string]any{"read": selected})
	if err != nil {
		return Outcome{Err: err}
	}
	return Outcome{Body: body, Captured: captured, Exists: true, Save: true}
}

// fetch sends one read and returns the selected object.
func (e *Engine) fetch(ctx context.Context, r ReadOp, captured map[string]any, secrets []string) (selected any, absent bool, err error) {
	c, err := prepare(r.Op, r.Body, captured, Secret{}, true)
	if err != nil {
		return nil, false, fmt.Errorf("read: %w", err)
	}
	c.secrets = append(c.secrets, secrets...)
	resp, err := e.send(ctx, c)
	if err != nil {
		return nil, false, err
	}
	if absent, err = e.isAbsent(r.Absent, c, resp); absent || err != nil {
		return nil, absent, err
	}
	if err := e.check(c, resp); err != nil {
		return nil, false, err
	}
	selected, err = e.pick(c, resp, r.Select)
	return selected, false, err
}

// pick applies select to a successful response.
func (e *Engine) pick(c call, resp httpx.Response, selectExpr string) (any, error) {
	if !resp.JSON {
		return nil, e.fail(c, &resp, errors.New("the response is not JSON"))
	}
	if selectExpr == "" {
		if resp.Body == nil {
			return nil, e.fail(c, &resp, errors.New("the response is empty"))
		}
		return resp.Body, nil
	}
	v, err := expr.Eval(selectExpr, resp.Body)
	if err != nil {
		return nil, e.fail(c, &resp, fmt.Errorf("select: %w", err))
	}
	if v == nil {
		return nil, e.fail(c, &resp, fmt.Errorf("select returned null: %s", selectExpr))
	}
	return v, nil
}

// fetchAfterWrite reads until the object is visible or the settle time is over.
func (e *Engine) fetchAfterWrite(ctx context.Context, r ReadOp, captured map[string]any, secrets []string) (any, bool, error) {
	limit := r.SettleTimeout
	if limit <= 0 {
		limit = DefaultSettleTimeout
	}
	deadline := e.now().Add(limit)
	for wait := time.Second; ; wait = min(2*wait, 5*time.Second) {
		selected, absent, err := e.fetch(ctx, r, captured, secrets)
		if err != nil || !absent || !e.now().Before(deadline) {
			return selected, absent, err
		}
		if err := e.sleep(ctx, wait); err != nil {
			return nil, false, err
		}
	}
}

// capture evaluates the expressions whose source is in sources. A null result
// keeps the previous value; names never seen before become nil.
func capture(expressions map[string]string, previous, sources map[string]any) (map[string]any, error) {
	if len(expressions) == 0 {
		return nil, nil
	}
	out := make(map[string]any, len(expressions))
	for name, expression := range expressions {
		out[name] = previous[name]
		source, err := CaptureSource(expression)
		if err != nil {
			return nil, err
		}
		if _, ok := sources[source]; !ok {
			continue
		}
		v, err := expr.Eval(expression, sources)
		if err != nil {
			return nil, fmt.Errorf("capture %s: %w", name, err)
		}
		if v != nil {
			out[name] = v
		}
	}
	return out, nil
}

func unresolved(captured map[string]any) []string {
	var warnings []string
	for _, name := range slices.Sorted(maps.Keys(captured)) {
		if captured[name] == nil {
			warnings = append(warnings, fmt.Sprintf("Capture %q found no value. Operations that use {captured.%s} will fail until it does.", name, name))
		}
	}
	return warnings
}

// afterWrite reads the object back and adds the result to out, whose Body stays
// the planned one.
func (e *Engine) afterWrite(ctx context.Context, o Object, out *Outcome, secrets []string) (absent bool) {
	if o.Read == nil {
		return false
	}
	selected, absent, err := e.fetchAfterWrite(ctx, *o.Read, out.Captured, secrets)
	if absent {
		return true
	}
	var body any
	if err == nil {
		body, err = object.Project(o.Body, selected, o.Rules)
	}
	var captured map[string]any
	if err == nil {
		captured, err = capture(o.Capture, out.Captured, map[string]any{"read": selected})
	}
	if err != nil {
		out.Warnings = append(out.Warnings, "The write succeeded, but reading the object back failed. The next plan will try again.\n\n"+err.Error())
		return false
	}
	out.Captured = captured
	if paths := object.Diff(o.Body, body, o.Rules); len(paths) > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"The API returned different values than were sent for: %s. The next plan will show them as changes. "+
				"If the API never returns these fields, or rewrites them, add them to ignore_drift or adjust read.select.",
			strings.Join(paths, ", ")))
	}
	return false
}
