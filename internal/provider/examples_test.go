// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	hclBlock     = regexp.MustCompile("(?s)```hcl[^\n]*\n(.*?)```")
	variableUse  = regexp.MustCompile(`\bvar\.(\w+)`)
	requiresTerm = regexp.MustCompile(`(?m)^terraform \{`)
)

// TestExamplesValidate checks every example and every hcl block of the guides
// with the real command line tool. Undeclared variables are added.
func TestExamplesValidate(t *testing.T) {
	newCLI(t)
	tofu := strings.Contains(os.Getenv("TF_ACC_TERRAFORM_PATH"), "tofu")
	check := func(name, hcl string) {
		hcl = "\n" + hcl
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if tofu && strings.Contains(hcl, "\naction \"") {
				t.Skip("OpenTofu has no actions")
			}
			c := newCLI(t)
			if !strings.Contains(hcl, `provider "httpclient"`) {
				hcl += "\nprovider \"httpclient\" {\n  base_url = \"https://api.example.com\"\n}\n"
			}
			declared := map[string]bool{}
			for _, m := range variableUse.FindAllStringSubmatch(hcl, -1) {
				if name := m[1]; !declared[name] && !strings.Contains(hcl, `variable "`+name+`"`) {
					declared[name] = true
					hcl += "\nvariable \"" + name + "\" {\n  type = string\n}\n"
				}
			}
			if requiresTerm.MatchString(hcl) {
				if err := os.WriteFile(filepath.Join(c.dir, "main.tf"), []byte(hcl), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				c.config(hcl)
			}
			if out, ok := c.run("validate"); !ok {
				t.Errorf("%s\n%s", hcl, out)
			}
		})
	}
	found := 0
	for _, root := range []string{"../../examples", "../../site", "../../README.md"} {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			text, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			switch filepath.Ext(p) {
			case ".tf":
				found++
				check(p, string(text))
			case ".md":
				for i, m := range hclBlock.FindAllStringSubmatch(string(text), -1) {
					found++
					check(p+"#"+string(rune('a'+i)), m[1])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if found < 10 {
		t.Errorf("only %d examples found", found)
	}
}
