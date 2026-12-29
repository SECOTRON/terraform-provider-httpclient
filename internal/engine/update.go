// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/object"
)

// Update changes the object in place and reads it back. With write false it only
// reads, to check changed read settings and fill in new captures.
func (e *Engine) Update(ctx context.Context, o Object, secret Secret, write bool) Outcome {
	if !write {
		return e.refresh(ctx, o)
	}
	if o.Update == nil {
		return Outcome{Err: errors.New("the object has no update operation")}
	}
	c, err := prepare(*o.Update, object.Merge(o.Body, o.Update.ExtraBody), o.Captured, secret, strings.EqualFold(o.Update.Method, http.MethodPut))
	if err != nil {
		return Outcome{Err: fmt.Errorf("update: %w", err)}
	}
	if err := preparePoll(o.Update.Poll, o.Captured); err != nil {
		return Outcome{Err: fmt.Errorf("update: %w", err)}
	}
	resp, err := e.send(ctx, c)
	if err != nil {
		return Outcome{Err: err}
	}
	if err := e.check(c, resp); err != nil {
		return Outcome{Err: err}
	}
	if o.Update.Poll != nil {
		if err := e.poll(ctx, *o.Update.Poll, o.Captured, nil, c.secrets); err != nil {
			return Outcome{Err: err}
		}
	}
	out := Outcome{Body: o.Body, Captured: o.Captured, Exists: true, Save: true}
	if absent := e.afterWrite(ctx, o, &out, c.secrets); absent {
		return Outcome{Err: errors.New("the API accepted the update, but the object cannot be found afterwards. " +
			"Check the read settings; the next plan will show whether the object still exists")}
	}
	out.Captured = keep(o, out.Captured)
	return out
}

func (e *Engine) refresh(ctx context.Context, o Object) Outcome {
	got := e.Read(ctx, o)
	if got.Err != nil {
		return got
	}
	if !got.Exists {
		return Outcome{Err: errors.New("the object cannot be found with the new read settings; nothing was saved")}
	}
	out := Outcome{Body: o.Body, Captured: keep(o, got.Captured), Exists: true, Save: true}
	if paths := object.Diff(o.Body, got.Body, o.Rules); len(paths) > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"With the new settings these fields differ from the API: %s. The next plan will show them as changes.", strings.Join(paths, ", ")))
	}
	return out
}

// keep returns planned values, because a plan's known values may not change
// during apply, and fresh ones where the plan had none.
func keep(o Object, fresh map[string]any) map[string]any {
	if fresh == nil {
		return nil
	}
	out := make(map[string]any, len(fresh))
	for name, v := range fresh {
		if p := o.Captured[name]; p != nil && !slices.Contains(o.Stale, name) {
			v = p
		}
		out[name] = v
	}
	return out
}

// preparePoll checks that every token a poll needs has a value.
func preparePoll(p *Poll, captured map[string]any) error {
	if p == nil {
		return nil
	}
	if _, err := prepare(p.Op, p.Body, captured, Secret{}, true); err != nil {
		return fmt.Errorf("poll: %w", err)
	}
	return nil
}
