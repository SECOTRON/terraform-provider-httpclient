// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/object"
)

const mayExist = "The object may exist even though Terraform did not record it. " +
	"Check the API, and import the object if it is there, before applying again."

const untaint = "The object was created, so Terraform will replace it on the next apply. " +
	"If it turns out to be fine, run `terraform untaint` or `tofu untaint` on this resource first."

// Create creates the object, waits for it and reads it back.
func (e *Engine) Create(ctx context.Context, o Object, secret Secret) Outcome {
	c, err := prepare(o.Create, object.Merge(o.Body, o.Create.ExtraBody), nil, secret, false)
	if err != nil {
		return Outcome{Err: fmt.Errorf("create: %w", err)}
	}
	resp, err := e.send(ctx, c)
	if err != nil {
		var te *httpx.TransportError
		if errors.As(err, &te) && te.Sent {
			err = fmt.Errorf("%w\n\n%s", err, mayExist)
		}
		return Outcome{Err: err}
	}
	if err := e.check(c, resp); err != nil {
		if resp.Status >= 500 || c.expectedStatus(resp.Status) && !resp.JSON {
			err = fmt.Errorf("%w\n\n%s", err, mayExist)
		}
		return Outcome{Err: err}
	}

	out := Outcome{Body: o.Body, Exists: true, Save: true}
	headers := make(map[string]any, len(resp.Headers))
	for k, v := range resp.Headers {
		headers[k] = v
	}
	out.Captured, err = capture(o.Capture, nil, map[string]any{"created": resp.Body, "created_headers": headers})
	if err != nil {
		out.Captured = empty(o.Capture)
		out.Err = fmt.Errorf("%w\n\n%s", err, untaint)
		return out
	}
	if o.Create.Poll != nil {
		if err := e.poll(ctx, *o.Create.Poll, out.Captured, nil, c.secrets); err != nil {
			out.Err = fmt.Errorf("%w\n\n%s", err, untaint)
			return out
		}
	}
	if absent := e.afterWrite(ctx, o, &out, c.secrets); absent {
		out.Err = fmt.Errorf("the API accepted the create, but the object cannot be found. Check the read settings: "+
			"if the object does exist, applying again could make a duplicate\n\n%s", untaint)
		return out
	}
	out.Warnings = append(out.Warnings, unresolved(out.Captured)...)
	return out
}

func empty(expressions map[string]string) map[string]any {
	out := make(map[string]any, len(expressions))
	for name := range expressions {
		out[name] = nil
	}
	return out
}
