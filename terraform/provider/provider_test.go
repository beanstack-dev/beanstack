package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"beanstack": providerserver.NewProtocol6WithError(New()),
}

func testAccEndpoint() string {
	endpoint := os.Getenv("BEANSTACK_ENDPOINT")
	if endpoint == "" {
		endpoint = "localhost:4546"
	}
	return endpoint
}

func testAccProviderConfig() string {
	return fmt.Sprintf(`
		provider "beanstack" {
			endpoint = %q
		}
	`, testAccEndpoint())
}

func TestAccProviderConfigure(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(),
			},
		},
	})
}
