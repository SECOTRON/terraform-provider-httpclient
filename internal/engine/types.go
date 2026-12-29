// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package engine turns a description of an API object into the requests that
// create, read, update and delete it, and into outcomes a caller can store.
package engine

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/object"
)

// Defaults for settings left at zero.
const (
	DefaultSettleTimeout = 30 * time.Second
	DefaultPollInterval  = 5 * time.Second
	DefaultPollTimeout   = 10 * time.Minute
)

// Op is one request. Every string in it may contain {captured.<name>} tokens.
type Op struct {
	Method, Path   string
	Query, Headers map[string]string
	Body           any            // JSON body of a read, delete, poll or stand-alone request
	ExtraBody      any            // merged over the object's body in create and update
	Payload        *httpx.Payload // replaces the JSON body
	ResponseFormat string
	Timeout        time.Duration
	Retry          *httpx.Retry
	SuccessStatus  []int  // empty means any 2xx
	SuccessWhen    string // JMESPath boolean on the response body
	Poll           *Poll
}

// ReadOp reads the object.
type ReadOp struct {
	Op
	Select        string // JMESPath that picks the object from the response
	Absent        Absent
	SettleTimeout time.Duration // how long an absent object is retried after a write
}

// Absent tells which responses mean that the object does not exist.
type Absent struct {
	Status []int  // empty means 404
	When   string // JMESPath boolean on the whole response body
}

// Poll repeats a request until an asynchronous operation finishes.
type Poll struct {
	Op
	Until, FailWhen   string
	Interval, Timeout time.Duration
}

// Object describes an API object and how to manage it.
type Object struct {
	Body           any
	Create         Op
	Read           *ReadOp // nil when drift is not detected
	Update, Delete *Op
	Capture        map[string]string // name to expression, see CaptureSource
	Captured       map[string]any
	Rules          object.Rules
	Stale          []string // captures that Update replaces instead of keeping
}

// Secret holds values that are sent but never stored or shown.
type Secret struct {
	Body    any
	Headers map[string]string
}

// Outcome is the result of an operation. Save tells whether Body and Captured
// must be stored, which can be true even when Err is set.
type Outcome struct {
	Body         any
	Captured     map[string]any
	Exists, Save bool
	Warnings     []string
	Err          error
}

// Engine runs operations through one client.
type Engine struct {
	client *httpx.Client
	now    func() time.Time
	sleep  func(context.Context, time.Duration) error
}

// New returns an engine that sends its requests through c.
func New(c *httpx.Client) *Engine {
	return &Engine{client: c, now: time.Now, sleep: httpx.Sleep}
}

var capturePattern = regexp.MustCompile(`^(created_headers|created|read)($|[^A-Za-z0-9_])`)

// CaptureSource returns what a capture expression reads from: "created",
// "created_headers" or "read".
func CaptureSource(expression string) (string, error) {
	match := capturePattern.FindStringSubmatch(expression)
	if match == nil {
		return "", fmt.Errorf("capture expression %q must start with created, created_headers or read", expression)
	}
	return match[1], nil
}
