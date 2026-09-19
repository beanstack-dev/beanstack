package resources_test

import (
	"fmt"
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const testAccVmImage = "it-fixture-debian-bookworm"

func testAccVmFixture(t *testing.T) func() {
	return func() {
		name := acctest.Fixture(t, "ensure_fixture_vm_image")
		if name != testAccVmImage {
			t.Fatalf("vm fixture is %q, the tests expect %q", name, testAccVmImage)
		}
	}
}

func testAccVmConfig(networkName string, vlanId int, subnet string, instance string) string {
	return testAccVipNetworkConfig(networkName, vlanId, subnet) + fmt.Sprintf(`
		resource "beanstack_instance" "test" {
			image     = %q
			arch      = "x86_64"
			cpu_cores = 1
			memory    = "1Gi"
			disk      = "8Gi"

			vm {
				cloud_init {
					user = "#cloud-config\n"
				}
			}

			network {
				network_id = beanstack_network.test.id
			}

			%s
		}
	`, testAccVmImage, instance)
}

func TestAccInstanceVm(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccVmFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVmConfig("tf-acc-vm-net", 1256, "10.236.0.0/24", `
					name = "tf-acc-vm"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureInstanceId(&id),
					resource.TestCheckResourceAttr("beanstack_instance.test", "image", testAccVmImage),
					resource.TestCheckResourceAttr("beanstack_instance.test", "vm.cloud_init.user", "#cloud-config\n"),
					resource.TestCheckNoResourceAttr("beanstack_instance.test", "microvm.kernel"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "reservation_status", "placed"),
					resource.TestMatchResourceAttr("beanstack_instance.test", "network.0.addresses.0", regexp.MustCompile(`^10\.236\.0\.\d+$`)),
				),
			},
			{
				ResourceName:      "beanstack_instance.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccVmConfig("tf-acc-vm-net", 1256, "10.236.0.0/24", `
					name    = "tf-acc-vm"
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
				Config: testAccVmConfig("tf-acc-vm-net", 1256, "10.236.0.0/24", `
					name = "tf-acc-vm"
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceId(&id, true),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
				),
			},
		},
	})
}

func TestAccInstanceVmInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			testAccInstanceErrorStep(testAccInstanceBase+`
				vm {}
				microvm { kernel = "k" }`,
				`Invalid\s+Attribute\s+Combination`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				vm {
					cloud_init { usr = "x" }
				}`,
				`An\s+argument\s+named\s+"usr"\s+is\s+not\s+expected\s+here`),
		},
	})
}
