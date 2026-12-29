// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// changedOnly checks that a plan changes just one body field, whose old value
// contains text.
type changedOnly struct{ field, text string }

func before(_ *testing.T, field, text string) plancheck.PlanCheck { return changedOnly{field, text} }

func (c changedOnly) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	for _, rc := range req.Plan.ResourceChanges {
		if rc.Address != "httpclient_object.t" {
			continue
		}
		old, _ := rc.Change.Before.(map[string]any)["body"].(map[string]any)
		now, _ := rc.Change.After.(map[string]any)["body"].(map[string]any)
		for k := range now {
			a, _ := json.Marshal(old[k])
			b, _ := json.Marshal(now[k])
			if (string(a) != string(b)) != (k == c.field) || k == c.field && !strings.Contains(string(a), c.text) {
				resp.Error = fmt.Errorf("field %s: %s -> %s", k, a, b)
			}
		}
	}
}
