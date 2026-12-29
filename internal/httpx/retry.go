// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// Retry limits how often and how fast a request is repeated. Zero values mean
// 4 attempts with waits from 1 to 30 seconds.
type Retry struct {
	MaxAttempts      int
	MinWait, MaxWait time.Duration
}

func (r Retry) withDefaults() Retry {
	if r.MaxAttempts <= 0 {
		r.MaxAttempts = 4
	}
	if r.MinWait <= 0 {
		r.MinWait = time.Second
	}
	if r.MaxWait <= 0 {
		r.MaxWait = 30 * time.Second
	}
	r.MaxWait = max(r.MaxWait, r.MinWait)
	return r
}

// AttemptLog describes one attempt. It never holds headers, queries or bodies.
type AttemptLog struct {
	Method, Host, Path string
	Status, Attempt    int // Status is 0 when there was no response
	Duration           time.Duration
}

// again decides whether to repeat a request after the given attempt, and how
// long to wait first.
func (c *Client) again(r Request, retry Retry, resp Response, err error, attempt int) (bool, time.Duration) {
	if attempt >= retry.MaxAttempts || !repeatable(r, resp, err) {
		return false, 0
	}
	if d := c.retryAfter(resp.Headers["retry-after"]); d > 0 {
		return true, min(d, retry.MaxWait)
	}
	wait := retry.MaxWait
	if shift := attempt - 1; shift < 30 && retry.MinWait<<shift < retry.MaxWait && retry.MinWait<<shift > 0 {
		wait = retry.MinWait << shift
	}
	return true, wait/2 + rand.N(wait/2+1) //nolint:gosec // jitter needs no secure randomness
}

func repeatable(r Request, resp Response, err error) bool {
	if err != nil {
		var te *TransportError
		return errors.As(err, &te) && !te.permanent && (r.Safe || !te.Sent)
	}
	switch s := resp.Status; {
	case s == http.StatusTooManyRequests:
		return true
	case s == http.StatusRequestTimeout, s >= 500 && s != http.StatusNotImplemented:
		return r.Safe
	}
	return false
}

func (c *Client) retryAfter(header string) time.Duration {
	if seconds, err := strconv.Atoi(header); err == nil {
		return time.Duration(min(seconds, 86400)) * time.Second
	}
	if at, err := http.ParseTime(header); err == nil {
		return at.Sub(c.now())
	}
	return 0
}

// Sleep waits for d, or until ctx ends.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
