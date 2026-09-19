package resources_test

import (
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccPoolDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_pool" "test" {
						name = "tf-acc-pool-ds"
						local {}
					}

					data "beanstack_pool" "by_name" {
						name = beanstack_pool.test.name
					}

					data "beanstack_pool" "by_id" {
						id = beanstack_pool.test.id
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.beanstack_pool.by_name", "id", "beanstack_pool.test", "id"),
					resource.TestCheckResourceAttrPair("data.beanstack_pool.by_id", "name", "beanstack_pool.test", "name"),
					resource.TestCheckResourceAttr("data.beanstack_pool.by_name", "local.%", "0"),
					resource.TestCheckResourceAttr("data.beanstack_pool.by_name", "scope", "nodelocal"),
					resource.TestCheckResourceAttr("data.beanstack_pool.by_name", "status", "ready"),
					resource.TestCheckNoResourceAttr("data.beanstack_pool.by_name", "status_error"),
					resource.TestCheckResourceAttr("data.beanstack_pool.by_id", "local.%", "0"),
					resource.TestCheckResourceAttr("data.beanstack_pool.by_id", "scope", "nodelocal"),
					resource.TestCheckResourceAttr("data.beanstack_pool.by_id", "status", "ready"),
				),
			},
		},
	})
}

func TestAccPoolDataSourceErrors(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_pool" "test" {}
				`,
				ExpectError: regexp.MustCompile(`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_pool" "test" {
						id   = "d6f1c4a2-0000-4000-8000-000000000000"
						name = "tf-acc-pool-both"
					}
				`,
				ExpectError: regexp.MustCompile(`Invalid\s+Attribute\s+Combination`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_pool" "test" {
						id = ""
					}
				`,
				ExpectError: regexp.MustCompile(`at\s+least\s+1`),
			},
			{
				Config: acctest.ProviderConfig() + `
					data "beanstack_pool" "test" {
						name = "tf-acc-pool-does-not-exist"
					}
				`,
				ExpectError: regexp.MustCompile(`pool\s+not\s+found`),
			},
		},
	})
}
