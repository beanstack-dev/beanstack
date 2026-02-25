package main

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

func main() {
	err := providerserver.Serve(context.Background(), New, providerserver.ServeOpts{
		Address: "registry.terraform.io/your-username/your-provider",
	})
	if err != nil {
		panic(fmt.Errorf("failed to serve: %w", err))
	}
}
