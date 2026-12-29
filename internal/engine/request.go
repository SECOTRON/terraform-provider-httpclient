// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/expr"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
)

// DefaultMaxPages limits pagination when Page.MaxPages is zero.
const DefaultMaxPages = 100

// Request is a stand-alone call, outside the life of an object.
type Request struct {
	Op
	Select   string
	Captured map[string]any
	Safe     bool // the call can be repeated without harm
	Hide     bool // never show the response in errors
	Page     *Page
}

// Page describes how to reach the next page of a list.
type Page struct {
	// Next is a JMESPath expression on the response body. It yields a link, or
	// with Param the value of that query parameter. Empty means the Link header.
	Next, Param string
	MaxPages    int
}

// Result is the answer to a Request.
type Result struct {
	Output  any
	Status  int
	Headers map[string]string // without cookies
	Sent    bool              // the call succeeded, even if waiting for it did not
}

// Request sends r. It polls when r.Poll is set, with the output as {captured.output}.
func (e *Engine) Request(ctx context.Context, r Request, secret Secret) (Result, error) {
	c, err := prepare(r.Op, r.Body, r.Captured, secret, r.Safe)
	if err != nil {
		return Result{}, err
	}
	// What a renew or close call was given may be a token, so never show it.
	c.secrets = append(c.secrets, leaves(r.Captured)...)
	c.hide = r.Hide
	out, resp, err := e.call(ctx, c, r.Select)
	if err != nil {
		return Result{}, err
	}
	if r.Page != nil {
		if out.Output, err = e.pages(ctx, c, r, resp, out.Output); err != nil {
			return Result{}, err
		}
	}
	if r.Poll != nil {
		if err := e.poll(ctx, *r.Poll, map[string]any{"output": out.Output}, nil, c); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (e *Engine) call(ctx context.Context, c call, selectExpr string) (Result, httpx.Response, error) {
	resp, err := e.send(ctx, c)
	if err != nil {
		return Result{}, resp, err
	}
	if err := e.check(c, resp); err != nil {
		return Result{}, resp, err
	}
	out := Result{Status: resp.Status, Headers: make(map[string]string, len(resp.Headers)), Sent: true}
	for k, v := range resp.Headers {
		if k != "set-cookie" {
			out.Headers[k] = v
		}
	}
	if !resp.JSON {
		return Result{}, resp, e.fail(c, &resp, errors.New("the response is not JSON; set response_format to text or base64 to accept it"))
	}
	if resp.Body == nil && selectExpr == "" {
		return out, resp, nil
	}
	out.Output, err = e.pick(c, resp, selectExpr)
	return out, resp, err
}

func (e *Engine) pages(ctx context.Context, c call, r Request, resp httpx.Response, first any) (any, error) {
	limit := r.Page.MaxPages
	if limit <= 0 {
		limit = DefaultMaxPages
	}
	all := []any{}
	for n, page := 1, first; ; n++ {
		items, ok := page.([]any)
		if !ok {
			return nil, e.fail(c, &resp, errors.New("paginate needs a list; use select to pick the list in each page"))
		}
		all = append(all, items...)
		next, err := nextPage(*r.Page, resp)
		if err != nil {
			return nil, e.fail(c, &resp, err)
		}
		if next == "" {
			return all, nil
		}
		if n >= limit {
			return nil, e.fail(c, nil, fmt.Errorf("there are more than max_pages (%d) pages", limit))
		}
		if r.Page.Param != "" {
			query := map[string]string{r.Page.Param: next}
			for k, v := range c.request.Query {
				if k != r.Page.Param {
					query[k] = v
				}
			}
			c.request.Query = query
		} else if c.request, err = e.client.Follow(c.request, next); err != nil {
			return nil, e.fail(c, nil, err)
		}
		var result Result
		if result, resp, err = e.call(ctx, c, r.Select); err != nil {
			return nil, err
		}
		page = result.Output
	}
}

func nextPage(p Page, resp httpx.Response) (string, error) {
	if p.Next == "" {
		return nextLink(resp.Headers["link"]), nil
	}
	v, err := expr.Eval(p.Next, resp.Body)
	if err != nil {
		return "", fmt.Errorf("paginate.next: %w", err)
	}
	if v == nil {
		return "", nil
	}
	s, err := expr.ExpandString("{captured.next}", map[string]any{"next": v})
	if err != nil {
		return "", errors.New("paginate.next must return text or a number")
	}
	return s, nil
}

var linkPattern = regexp.MustCompile(`<([^>]*)>([^<]*)`)

// nextLink finds the rel="next" target in a Link header.
func nextLink(header string) string {
	for _, m := range linkPattern.FindAllStringSubmatch(header, -1) {
		for _, param := range strings.Split(m[2], ";") {
			k, v, _ := strings.Cut(strings.Trim(param, " ,"), "=")
			if strings.EqualFold(strings.TrimSpace(k), "rel") && strings.EqualFold(strings.Trim(strings.TrimSpace(v), `"`), "next") {
				return m[1]
			}
		}
	}
	return ""
}
