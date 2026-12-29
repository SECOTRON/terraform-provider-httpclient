// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

//go:build generate

// Package tools pins the documentation generator.
package tools

import _ "github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs"

//go:generate terraform fmt -recursive ../examples/
//go:generate go run -tags generate github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-dir .. --provider-name httpclient --rendered-provider-name "HTTP Client"
