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
	if gone, err := e.isAbsent(absent, c, resp); gone || err != nil {
		return err
	}
	if err := e.check(c, resp); err != nil {
		return err
	}
	if o.Delete.Poll != nil {
		return e.poll(ctx, *o.Delete.Poll, o.Captured, &absent, c.secrets)
	}
	return nil
}
