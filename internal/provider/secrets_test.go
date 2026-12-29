// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestAccSecretBody(t *testing.T) {
	h := newHarness(t)
	hcl := func(password, version string) string {
		return rest(`{ name = "a" }`, `secret_body = { password = "`+password+`" }
  secret_headers = { "X-Secret" = "h-`+password+`" }
  secret_body_version = `+version)
	}
	h.run(h.apply(hcl("one", "1"), nil),
		h.apply(hcl("two", "1"), nil, does(plancheck.ResourceActionNoop)),
		h.apply(hcl("two", "2"), nil, does(plancheck.ResourceActionUpdate)))
	create, update := h.api.Requests("create"), h.api.Requests("update")
	if len(create) != 1 || create[0].Body.(map[string]any)["password"] != "one" || create[0].Header.Get("X-Secret") != "h-one" {
		t.Errorf("create %+v", create)
	}
	if len(update) != 1 || update[0].Body.(map[string]any)["password"] != "two" || update[0].Header.Get("X-Secret") != "h-two" {
		t.Errorf("update %+v", update)
	}
}

func TestNoSecretLeak(t *testing.T) {
	h, c := newHarness(t), newCLI(t)
	secrets := map[string]string{"body": "planted-body-secret", "header": "planted-secret-header", "token": "planted-bearer-token", "apikey": "planted-provider-header"}
	log := filepath.Join(c.dir, "provider.log")
	c.env = append(c.env, "TF_LOG_PROVIDER=TRACE", "TF_LOG_PATH="+log)
	var variables strings.Builder
	for name, value := range secrets {
		variables.WriteString("variable \"" + name + "\" {\n  type      = string\n  ephemeral = true\n}\n")
		c.env = append(c.env, "TF_VAR_"+name+"="+value)
	}
	config := func(name, version string) string {
		return strings.Replace(h.config(variables.String()+rest(`{ name = "`+name+`" }`, `secret_body = { nested = [{ password = var.body }] }
  secret_headers = { "X-Secret" = "Token ${var.header}" }
  secret_body_version = `+version)), "  retry", "  auth    = { bearer_token = var.token }\n  headers = { \"X-Api-Key\" = var.apikey }\n  retry", 1)
	}
	var seen strings.Builder // everything a person or a file could show
	c.config(config("a", "1"))
	seen.WriteString(c.must("apply", "-auto-approve"))

	c.config(config("b", "2"))
	seen.WriteString(c.must("plan", "-out=p.bin"))
	seen.WriteString(c.must("show", "-json", "p.bin"))
	for _, op := range []string{"update", "read", "delete"} {
		echo := secrets["token"] + " " + secrets["apikey"]
		if op == "update" { // reads and deletes never hold the write-only values
			echo += " " + secrets["body"] + " " + secrets["header"]
		}
		h.api.FailWith(op, 9, 400, `{"echo":"`+echo+`"}`)
		args := map[string][]string{"update": {"apply", "-auto-approve"}, "read": {"plan"}, "delete": {"destroy", "-auto-approve", "-refresh=false"}}[op]
		out, ok := c.run(args...)
		if ok || !strings.Contains(out, "***") {
			t.Errorf("%s: want a failure with masked values, got:\n%s", op, out)
		}
		seen.WriteString(out)
		h.api.Fail(op, 0, 0)
	}
	state, err := os.ReadFile(filepath.Join(c.dir, "terraform.tfstate"))
	if err != nil {
		t.Fatal(err)
	}
	seen.Write(state)
	var parsed struct {
		Resources []struct {
			Instances []struct{ Private string }
		}
	}
	if err := json.Unmarshal(state, &parsed); err != nil {
		t.Fatal(err)
	}
	for _, r := range parsed.Resources {
		for _, i := range r.Instances {
			private, err := base64.StdEncoding.DecodeString(i.Private)
			if err != nil {
				t.Fatal(err)
			}
			seen.Write(private)
		}
	}
	logged, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logged), "HTTP request") {
		t.Error("the log holds no requests, so this test proves nothing")
	}
	seen.Write(logged)
	for name, value := range secrets {
		if strings.Contains(seen.String(), value) || strings.Contains(seen.String(), base64.StdEncoding.EncodeToString([]byte(value))) {
			t.Errorf("%s leaked", name)
		}
	}
	if r := h.api.Requests("create")[0]; !strings.Contains(r.Raw, secrets["body"]) || r.Header.Get("X-Api-Key") != secrets["apikey"] ||
		r.Header.Get("Authorization") != "Bearer "+secrets["token"] || r.Header.Get("X-Secret") != "Token "+secrets["header"] {
		t.Error("a secret did not reach the API, so this test proves nothing")
	}
}

func TestSecretResponsesStayOutOfErrors(t *testing.T) {
	h, c := newHarness(t), newCLI(t)
	h.answer("/key", `{"api_key":"planted-response-secret"}`)
	for name, hcl := range map[string]string{
		"data":      `data "httpclient_request" "t" { ARGS }`,
		"resource":  `resource "httpclient_request" "t" { ARGS }`,
		"ephemeral": `ephemeral "httpclient_request" "t" { ARGS }`,
	} {
		args := "\n  path = \"/key\"\n  select = \"wrong\"\n"
		if name != "ephemeral" {
			args += "  sensitive = true\n"
		}
		c.config(h.config(strings.Replace(hcl, " ARGS ", args, 1)))
		out, ok := c.run("apply", "-auto-approve")
		if ok || !strings.Contains(out, "select") || strings.Contains(out, "planted-response-secret") {
			t.Errorf("%s: want an error without the response, got:\n%s", name, out)
		}
	}
}
