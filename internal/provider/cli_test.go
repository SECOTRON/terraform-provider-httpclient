// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var buildProvider = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "httpclient-cli")
	if err != nil {
		return "", err
	}
	out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "terraform-provider-httpclient"), "../..").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, out)
	}
	return dir, nil
})

// cli runs the real provider binary under the real command line tool, for
// options and output that the test framework does not reach.
type cli struct {
	*testing.T
	dir, tool string
	env       []string
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC is not set")
	}
	tool := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if tool == "" {
		var err error
		if tool, err = exec.LookPath("terraform"); err != nil {
			t.Skip("no terraform on the PATH")
		}
	}
	bin, err := buildProvider()
	if err != nil {
		t.Fatal(err)
	}
	c := &cli{T: t, dir: t.TempDir(), tool: tool}
	rc := filepath.Join(c.dir, "cli.tfrc")
	if err := os.WriteFile(rc, fmt.Appendf(nil, "provider_installation {\n  dev_overrides { \"secotron/httpclient\" = %q }\n  direct {}\n}\n", bin), 0o600); err != nil {
		t.Fatal(err)
	}
	c.env = append(os.Environ(), "TF_CLI_CONFIG_FILE="+rc, "TF_IN_AUTOMATION=1", "CHECKPOINT_DISABLE=1")
	return c
}

func (c *cli) config(hcl string) {
	c.Helper()
	hcl = "terraform {\n  required_providers {\n    httpclient = { source = \"secotron/httpclient\" }\n  }\n}\n" + hcl
	if err := os.WriteFile(filepath.Join(c.dir, "main.tf"), []byte(hcl), 0o600); err != nil {
		c.Fatal(err)
	}
}

// run returns the combined output and whether the command succeeded.
func (c *cli) run(args ...string) (string, bool) {
	if args[0] != "state" {
		args = append(args, "-no-color")
	}
	cmd := exec.Command(c.tool, args...)
	cmd.Dir, cmd.Env = c.dir, c.env
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func (c *cli) must(args ...string) string {
	c.Helper()
	out, ok := c.run(args...)
	if !ok {
		c.Fatalf("%s failed:\n%s", strings.Join(args, " "), out)
	}
	return out
}
