package resources_test

import (
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccVolumeDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVolumeAndPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVolumeConfig("tf-acc-vol-ds-pool", `
					name    = "tf-acc-vol-ds"
					content = "block"
					size    = "1GiB"
				`) + `
					data "beanstack_volume" "by_name" {
						name = beanstack_volume.test.name
					}

					data "beanstack_volume" "by_id" {
						id = beanstack_volume.test.id
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.beanstack_volume.by_name", "id", "beanstack_volume.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_volume.by_id", "name", "beanstack_volume.test", "name"),
					resource.TestCheckResourceAttrPair("data.beanstack_volume.by_name", "pool_id", "beanstack_pool.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_volume.by_name", "node_id", "beanstack_volume.test", "node_id"),
					resource.TestCheckResourceAttrPair("data.beanstack_volume.by_name", "serial", "beanstack_volume.test", "serial"),
					resource.TestCheckResourceAttr("data.beanstack_volume.by_name", "content", "block"),
					resource.TestCheckResourceAttr("data.beanstack_volume.by_name", "size", "1Gi"),
					resource.TestCheckResourceAttr("data.beanstack_volume.by_name", "status", "ready"),
					resource.TestCheckNoResourceAttr("data.beanstack_volume.by_name", "status_error"),
					resource.TestCheckNoResourceAttr("data.beanstack_volume.by_name", "attached_instance_id"),
					resource.TestCheckNoResourceAttr("data.beanstack_volume.by_name", "destination"),
					resource.TestCheckResourceAttr("data.beanstack_volume.by_id", "size", "1Gi"),
				),
			},
		},
	})
}

func TestAccVolumeDataSourceErrors(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_volume" "test" {}
				`,
				ExpectError: regexp.MustCompile(`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_volume" "test" {
						id   = "d6f1c4a2-0000-4000-8000-000000000000"
						name = "tf-acc-vol-both"
					}
				`,
				ExpectError: regexp.MustCompile(`Invalid\s+Attribute\s+Combination`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_volume" "test" {
						id = ""
					}
				`,
				ExpectError: regexp.MustCompile(`at\s+least\s+1`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_volume" "test" {
						name = "tf-acc-vol-does-not-exist"
					}
				`,
				ExpectError: regexp.MustCompile(`volume\s+not\s+found`),
			},
		},
	})
}
