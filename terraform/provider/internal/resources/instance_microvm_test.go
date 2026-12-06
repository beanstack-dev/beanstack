package resources_test

import (
	"fmt"
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const testAccRootfsImage = "it-fixture-alpine-rootfs"

func testAccMicroVmFixtures(t *testing.T) string {
	rootfs := acctest.Fixture(t, "ensure_fixture_rootfs")
	if rootfs != testAccRootfsImage {
		t.Fatalf("rootfs fixture is %q, the tests expect %q", rootfs, testAccRootfsImage)
	}

	return acctest.Fixture(t, "ensure_fixture_kernel")
}

func testAccMicroVmConfig(networkName string, vlanId int, subnet string, kernel string, instance string) string {
	return testAccVipNetworkConfig(networkName, vlanId, subnet) + fmt.Sprintf(`
		resource "beanstack_instance" "test" {
			image     = %q
			arch      = "x86_64"
			cpu_cores = 1
			memory    = "512Mi"
			disk      = "4Gi"

			microvm {
				kernel = %q

				cloud_init {
					user = "#cloud-config\n"
				}
			}

			network {
				network_id = beanstack_network.test.id
			}

			%s
		}
	`, testAccRootfsImage, kernel, instance)
}

func TestAccInstanceMicroVm(t *testing.T) {
	kernel := testAccMicroVmFixtures(t)

	var id string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccMicroVmConfig("tf-acc-mvm-net", 1255, "10.235.0.0/24", kernel, `
					name = "tf-acc-mvm"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureInstanceId(&id),
					resource.TestCheckResourceAttr("beanstack_instance.test", "image", testAccRootfsImage),
					resource.TestCheckResourceAttr("beanstack_instance.test", "microvm.kernel", kernel),
					resource.TestCheckResourceAttr("beanstack_instance.test", "microvm.cloud_init.user", "#cloud-config\n"),
					resource.TestCheckNoResourceAttr("beanstack_instance.test", "container.%"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "reservation_status", "placed"),
					resource.TestMatchResourceAttr("beanstack_instance.test", "network.0.addresses.0", regexp.MustCompile(`^10\.235\.0\.\d+$`)),
				),
			},
			{
				ResourceName:      "beanstack_instance.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccMicroVmConfig("tf-acc-mvm-net", 1255, "10.235.0.0/24", kernel, `
					name    = "tf-acc-mvm"
					running = false
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceId(&id, true),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "stopped"),
				),
			},
			{
				Config: testAccMicroVmConfig("tf-acc-mvm-net", 1255, "10.235.0.0/24", kernel, `
					name = "tf-acc-mvm"
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceId(&id, true),
					resource.TestCheckResourceAttr("beanstack_instance.test", "running", "true"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
				),
			},
		},
	})
}

func TestAccInstanceMicroVmInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			testAccInstanceErrorStep(testAccInstanceBase+`
				microvm {}`,
				`Attribute\s+"microvm.kernel"\s+must\s+be\s+specified\s+when\s+"microvm"\s+is\s+specified`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container {}
				microvm { kernel = "k" }`,
				`Invalid\s+Attribute\s+Combination`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				microvm {
					kernel = "k"
					cloud_init { usr = "x" }
				}`,
				`An\s+argument\s+named\s+"usr"\s+is\s+not\s+expected\s+here`),
		},
	})
}
