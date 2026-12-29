// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/fakeapi"
)

// recorder keeps the diagnostics a provider returns, because the test framework
// has no way to look at warnings.
type recorder struct {
	mu    sync.Mutex
	texts []string
}

func (r *recorder) note(phase string, ds []*tfprotov6.Diagnostic) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range ds {
		r.texts = append(r.texts, fmt.Sprintf("%s %s: %s: %s", phase, d.Severity, d.Summary, d.Detail))
	}
}

func (r *recorder) count(parts ...string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
next:
	for _, t := range r.texts {
		for _, p := range parts {
			if !strings.Contains(t, p) {
				continue next
			}
		}
		n++
	}
	return n
}

// harness runs acceptance tests against a fake API.
type harness struct {
	*testing.T
	api *fakeapi.API
	rec *recorder
}

func newHarness(t *testing.T) *harness {
	t.Parallel()
	return &harness{t, fakeapi.New(t), &recorder{}}
}

func (h *harness) factories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){"httpclient": func() (tfprotov6.ProviderServer, error) {
		s, err := providerserver.NewProtocol6WithError(New("test")())()
		if err != nil {
			return nil, err
		}
		return &recording{s, s.(tfprotov6.ActionServer), h.rec}, nil
	}}
}

// recording is one server instance that reports to a shared recorder.
type recording struct {
	tfprotov6.ProviderServer
	tfprotov6.ActionServer
	rec *recorder
}

func (r *recording) PlanResourceChange(ctx context.Context, req *tfprotov6.PlanResourceChangeRequest) (*tfprotov6.PlanResourceChangeResponse, error) {
	resp, err := r.ProviderServer.PlanResourceChange(ctx, req)
	if resp != nil {
		r.rec.note("plan", resp.Diagnostics)
	}
	return resp, err
}

func (r *recording) ApplyResourceChange(ctx context.Context, req *tfprotov6.ApplyResourceChangeRequest) (*tfprotov6.ApplyResourceChangeResponse, error) {
	resp, err := r.ProviderServer.ApplyResourceChange(ctx, req)
	if resp != nil {
		r.rec.note("apply", resp.Diagnostics)
	}
	return resp, err
}

func (r *recording) ReadResource(ctx context.Context, req *tfprotov6.ReadResourceRequest) (*tfprotov6.ReadResourceResponse, error) {
	resp, err := r.ProviderServer.ReadResource(ctx, req)
	if resp != nil {
		r.rec.note("read", resp.Diagnostics)
	}
	return resp, err
}

// config prefixes hcl with a provider for the fake API.
func (h *harness) config(hcl string) string {
	return fmt.Sprintf("provider \"httpclient\" {\n  base_url = %q\n  retry = { min_wait = \"1ms\", max_wait = \"1ms\" }\n}\n%s", h.api.URL, hcl)
}

func (h *harness) run(steps ...resource.TestStep) {
	h.Helper()
	resource.Test(h.T, resource.TestCase{ProtoV6ProviderFactories: h.factories(), Steps: steps})
}

// apply applies hcl after before has run, and expects an empty plan afterwards.
func (h *harness) apply(hcl string, before func(), checks ...plancheck.PlanCheck) resource.TestStep {
	return resource.TestStep{PreConfig: before, Config: h.config(hcl),
		ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: checks}}
}

// sent returns how many requests of the given operations arrived.
func (h *harness) sent(ops ...string) int { return len(h.api.Requests(ops...)) }

func does(a plancheck.ResourceActionType) plancheck.PlanCheck {
	return plancheck.ExpectResourceAction("httpclient_object.t", a)
}
