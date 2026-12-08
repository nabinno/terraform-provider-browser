// terraform-provider-browser entry point.
//
// Builds with Go 1.22 (terraform-plugin-framework, protocol 6). Verified with
// Terraform 1.5.7 via dev_overrides: `terraform import`/`plan` against the
// freee company_profile adapter succeed end-to-end.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/nabinno/terraform-provider-browser/internal/provider"
)

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run with debugging support")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New, providerserver.ServeOpts{
		Address: "registry.terraform.io/nabinno/browser",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
