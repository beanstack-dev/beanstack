package provider_test

import (
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProviderConfigure(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig(),
			},
		},
	})
}

func TestAccProviderEnvEndpoint(t *testing.T) {
	t.Setenv("BEANSTACK_ENDPOINT", acctest.Endpoint())
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: `
					provider "beanstack" {}

					resource "beanstack_network" "test" {
						name  = "tf-acc-provider-env"
						vxlan = {}
					}
				`,
				Check: resource.TestCheckResourceAttrSet("beanstack_network.test", "id"),
			},
		},
	})
}

func TestAccProviderMissingEndpoint(t *testing.T) {
	t.Setenv("BEANSTACK_ENDPOINT", "")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
					provider "beanstack" {}

					resource "beanstack_network" "test" {
						name  = "tf-acc-provider-noendpoint"
						vxlan = {}
					}
				`,
				ExpectError: regexp.MustCompile(`Missing\s+Beanstack\s+Endpoint`),
			},
		},
	})
}
