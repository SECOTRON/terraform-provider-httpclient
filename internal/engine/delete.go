// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"context"
	"fmt"
)

// Delete deletes the object. An object that is already gone is a success.
func (e *Engine) Delete(ctx context.Context, o Object) error {
	if o.Delete == nil {
		return nil
	}
	c, err := prepare(*o.Delete, o.Delete.Body, o.Captured, Secret{}, true)
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	if err := preparePoll(o.Delete.Poll, o.Captured); err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	var absent Absent
	if o.Read != nil {
		absent = o.Read.Absent
	}
	resp, err := e.send(ctx, c)
	if err != nil {
		return err
	}
	if absent.matchesStatus(resp.Status) {
		return nil
	}
	if err := e.check(c, resp); err != nil {
		// absent.when describes the response to a read, so only a read can tell
		// whether the delete failed because the object is already gone.
		if absent.When != "" {
			if _, gone, readErr := e.fetch(ctx, *o.Read, o.Captured, c.secrets); readErr == nil && gone {
				return nil
			}
		}
		return err
	}
	if o.Delete.Poll != nil {
		return e.poll(ctx, *o.Delete.Poll, o.Captured, &absent, c)
	}
	return nil
}
