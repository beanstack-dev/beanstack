package resources_test

import (
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccInstanceDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccInstanceConfig("tf-acc-inst-ds-net", 1257, "10.237.0.0/24", `
					name   = "tf-acc-inst-ds"
					memory = "512MiB"
				`) + `
					data "beanstack_instance" "by_name" {
						name = beanstack_instance.test.name
					}

					data "beanstack_instance" "by_id" {
						id = beanstack_instance.test.id
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.beanstack_instance.by_name", "id", "beanstack_instance.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_instance.by_id", "name", "beanstack_instance.test", "name"),
					resource.TestCheckResourceAttrPair("data.beanstack_instance.by_name", "image", "beanstack_instance.test", "image"),
					resource.TestCheckResourceAttrPair("data.beanstack_instance.by_name", "network.0.network_id", "beanstack_network.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_instance.by_name", "network.0.mac_address", "beanstack_instance.test", "network.0.mac_address"),
					resource.TestCheckResourceAttrPair("data.beanstack_instance.by_name", "network.0.addresses.0", "beanstack_instance.test", "network.0.addresses.0"),
					resource.TestCheckResourceAttr("data.beanstack_instance.by_name", "memory", "512Mi"),
					resource.TestCheckResourceAttr("data.beanstack_instance.by_name", "disk", "1Gi"),
					resource.TestCheckResourceAttr("data.beanstack_instance.by_name", "container.process.args.0", "/bin/sleep"),
					resource.TestCheckNoResourceAttr("data.beanstack_instance.by_name", "microvm.kernel"),
					resource.TestCheckNoResourceAttr("data.beanstack_instance.by_name", "scheduling.node_pool"),
					resource.TestCheckResourceAttr("data.beanstack_instance.by_name", "running", "true"),
					resource.TestCheckResourceAttr("data.beanstack_instance.by_name", "status", "running"),
					resource.TestCheckResourceAttr("data.beanstack_instance.by_name", "reservation_status", "placed"),
					resource.TestCheckResourceAttr("data.beanstack_instance.by_id", "status", "running"),
				),
			},
		},
	})
}

func TestAccInstanceDataSourceErrors(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_instance" "test" {}
				`,
				ExpectError: regexp.MustCompile(`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_instance" "test" {
						id   = "d6f1c4a2-0000-4000-8000-000000000000"
						name = "tf-acc-inst-both"
					}
				`,
				ExpectError: regexp.MustCompile(`Invalid\s+Attribute\s+Combination`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_instance" "test" {
						id = ""
					}
				`,
				ExpectError: regexp.MustCompile(`at\s+least\s+1`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_instance" "test" {
						name = "tf-acc-inst-does-not-exist"
					}
				`,
				ExpectError: regexp.MustCompile(`instance\s+not\s+found`),
			},
		},
	})
}
