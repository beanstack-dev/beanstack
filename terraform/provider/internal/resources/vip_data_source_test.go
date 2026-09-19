package resources_test

import (
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccVipDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVipAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVipConfig("tf-acc-vip-ds-net", 1243, "10.224.0.0/24", `
					name = "tf-acc-vip-ds"
				`) + `
					data "beanstack_vip" "by_name" {
						name = beanstack_vip.test.name
					}

					data "beanstack_vip" "by_id" {
						id = beanstack_vip.test.id
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.beanstack_vip.by_name", "id", "beanstack_vip.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_vip.by_id", "name", "beanstack_vip.test", "name"),
					resource.TestCheckResourceAttrPair("data.beanstack_vip.by_name", "network_id", "beanstack_network.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_vip.by_name", "address", "beanstack_vip.test", "address"),
					resource.TestCheckResourceAttr("data.beanstack_vip.by_name", "status", "ready"),
					resource.TestCheckNoResourceAttr("data.beanstack_vip.by_name", "status_error"),
					resource.TestCheckNoResourceAttr("data.beanstack_vip.by_name", "holder_instance_id"),
					resource.TestCheckResourceAttrPair("data.beanstack_vip.by_id", "address", "beanstack_vip.test", "address"),
				),
			},
		},
	})
}

func TestAccVipDataSourceErrors(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_vip" "test" {}
				`,
				ExpectError: regexp.MustCompile(`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_vip" "test" {
						id   = "d6f1c4a2-0000-4000-8000-000000000000"
						name = "tf-acc-vip-both"
					}
				`,
				ExpectError: regexp.MustCompile(`Invalid\s+Attribute\s+Combination`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_vip" "test" {
						id = ""
					}
				`,
				ExpectError: regexp.MustCompile(`at\s+least\s+1`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_vip" "test" {
						name = "tf-acc-vip-does-not-exist"
					}
				`,
				ExpectError: regexp.MustCompile(`vip\s+not\s+found`),
			},
		},
	})
}
