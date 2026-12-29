// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Command terraform-provider-httpclient serves the httpclient provider.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/provider"
)

// version is set by the release build.
var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "run with support for debuggers such as delve")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/SECOTRON/httpclient",
		Debug:   *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
