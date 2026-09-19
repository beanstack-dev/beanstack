package resources_test

import (
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccNetworkDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name            = "tf-acc-net-ds"
						vlan            = { vlan_id = 1237 }
						subnet          = "10.217.0.0/24"
						dns_nameservers = ["9.9.9.9"]
					}

					data "beanstack_network" "by_name" {
						name = beanstack_network.test.name
					}

					data "beanstack_network" "by_id" {
						id = beanstack_network.test.id
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.beanstack_network.by_name", "id", "beanstack_network.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_network.by_id", "name", "beanstack_network.test", "name"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_name", "vlan.vlan_id", "1237"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_name", "subnet", "10.217.0.0/24"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_name", "nat_enabled", "false"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_name", "ipam_mode", "auto"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_name", "dns_mode", "custom"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_name", "dns_nameservers.0", "9.9.9.9"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_name", "status", "ready"),
					resource.TestCheckNoResourceAttr("data.beanstack_network.by_name", "status_error"),
					resource.TestCheckNoResourceAttr("data.beanstack_network.by_name", "vxlan.fdb"),
					resource.TestCheckNoResourceAttr("data.beanstack_network.by_name", "node_id"),
					resource.TestCheckResourceAttr("data.beanstack_network.by_id", "subnet", "10.217.0.0/24"),
				),
			},
		},
	})
}

func TestAccNetworkDataSourceErrors(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_network" "test" {}
				`,
				ExpectError: regexp.MustCompile(`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_network" "test" {
						id   = "d6f1c4a2-0000-4000-8000-000000000000"
						name = "tf-acc-net-both"
					}
				`,
				ExpectError: regexp.MustCompile(`Invalid\s+Attribute\s+Combination`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_network" "test" {
						id = ""
					}
				`,
				ExpectError: regexp.MustCompile(`at\s+least\s+1`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_network" "test" {
						name = "tf-acc-net-does-not-exist"
					}
				`,
				ExpectError: regexp.MustCompile(`network\s+not\s+found`),
			},
		},
	})
}
