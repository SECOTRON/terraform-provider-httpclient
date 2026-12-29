// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Command terraform-provider-httpsmith serves the httpsmith provider.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/SECOTRON/terraform-provider-httpsmith/internal/provider"
)

// version is set by the release build.
var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "run with support for debuggers such as delve")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/SECOTRON/httpsmith",
		Debug:   *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
