package resources_test

import (
	"fmt"
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testAccPoolErrorStep(attributes string, expected string) resource.TestStep {
	return resource.TestStep{
		Config: acctest.ProviderConfig() + fmt.Sprintf(`
			resource "beanstack_pool" "test" {
				name = "tf-acc-pool-invalid"
				%s
			}
		`, attributes),
		ExpectError: regexp.MustCompile(expected),
	}
}

func TestAccPoolInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			testAccPoolErrorStep(``,
				`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			testAccPoolErrorStep(`local { bogus = "x" }`,
				`An\s+argument\s+named\s+"bogus"\s+is\s+not\s+expected\s+here`),
			testAccPoolErrorStep(`local {}
				timeouts { create = "soon" }`,
				`Invalid\s+Attribute\s+Value\s+Time\s+Duration`),
			testAccPoolErrorStep(`local {}
				timeouts { delete = "soon" }`,
				`Invalid\s+Attribute\s+Value\s+Time\s+Duration`),
			testAccPoolErrorStep(`local {}
				timeouts { update = "1m" }`,
				`An\s+argument\s+named\s+"update"\s+is\s+not\s+expected\s+here`),
		},
	})
}
