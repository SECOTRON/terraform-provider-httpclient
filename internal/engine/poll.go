// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/expr"
)

// poll repeats p until it reports success, for the call from. With absent set,
// an absent object also ends it. Its expression only applies without p.Until:
// then the poll reads the object, otherwise its response may be of any shape.
func (e *Engine) poll(ctx context.Context, p Poll, captured map[string]any, absent *Absent, from call) error {
	if p.Method == "" {
		p.Method = "GET"
	}
	if p.Interval <= 0 {
		p.Interval = DefaultPollInterval
	}
	if p.Timeout <= 0 {
		p.Timeout = DefaultPollTimeout
	}
	c, err := prepare(p.Op, p.Body, captured, Secret{}, true)
	if err != nil {
		return fmt.Errorf("poll: %w", err)
	}
	c.secrets, c.hide = append(c.secrets, from.secrets...), from.hide
	deadline := e.now().Add(p.Timeout)
	for {
		resp, err := e.send(ctx, c)
		if err != nil {
			return err
		}
		if absent != nil && absent.matchesStatus(resp.Status) {
			return nil
		}
		if absent != nil && p.Until == "" {
			if gone, err := e.isAbsent(*absent, c, resp); gone || err != nil {
				return err
			}
		}
		if p.FailWhen != "" && resp.JSON {
			failed, err := expr.EvalBool(p.FailWhen, resp.Body)
			if err != nil {
				return e.fail(c, &resp, fmt.Errorf("poll.fail_when: %w", err))
			}
			if failed {
				return e.fail(c, &resp, fmt.Errorf("the operation failed: poll.fail_when is true: %s", p.FailWhen))
			}
		}
		if err := e.check(c, resp); err != nil {
			return err
		}
		if p.Until != "" {
			if !resp.JSON {
				return e.fail(c, &resp, errors.New("the response is not JSON, so poll.until cannot be checked"))
			}
			done, err := expr.EvalBool(p.Until, resp.Body)
			if err != nil {
				return e.fail(c, &resp, fmt.Errorf("poll.until: %w", err))
			}
			if done {
				return nil
			}
		}
		if !e.now().Add(p.Interval).Before(deadline) {
			return e.fail(c, &resp, fmt.Errorf("the operation did not finish within %s", p.Timeout))
		}
		if err := e.sleep(ctx, p.Interval); err != nil {
			return err
		}
	}
}
