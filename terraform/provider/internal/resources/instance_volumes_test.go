package resources_test

import (
	"fmt"
	"provider/internal/acctest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testAccVolumesConfig(poolName string, content string) string {
	return fmt.Sprintf(`
		resource "beanstack_pool" "test" {
			name = %q
			local {}
		}

		resource "beanstack_volume" "data" {
			count   = 2
			name    = "%s-${count.index}"
			pool_id = beanstack_pool.test.id
			content = %q
			size    = "1Gi"
		}
	`, poolName, poolName, content)
}

func testAccCheckInstanceVolumesDestroy(s *terraform.State) error {
	err := testAccCheckInstanceAndNetworkDestroy(s)
	if err != nil {
		return err
	}

	return testAccCheckVolumeAndPoolDestroy(s)
}

func testAccCheckAttachedVolume(volume string) resource.TestCheckFunc {
	return resource.TestCheckTypeSetElemAttrPair("beanstack_instance.test", "volume.*.volume_id", volume, "id")
}

func TestAccInstanceMicroVmVolumes(t *testing.T) {
	kernel := testAccMicroVMFixtures(t)

	var id string

	config := func(instance string) string {
		return testAccMicroVMConfig("tf-acc-mvm-vol-net", 1270, "10.250.0.0/24", kernel, `name = "tf-acc-mvm-vol"`+"\n"+instance) +
			testAccVolumesConfig("tf-acc-mvm-vol", "block")
	}

	first := `volume { volume_id = beanstack_volume.data[0].id }`
	second := `volume { volume_id = beanstack_volume.data[1].id }`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceVolumesDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(first),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureInstanceID(&id),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "volume.#", "1"),
					testAccCheckAttachedVolume("beanstack_volume.data.0"),
				),
			},
			{
				ResourceName:            "beanstack_instance.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"allow_stopping_for_update"},
			},
			{
				Config:      config(second),
				ExpectError: regexp.MustCompile(`allow_stopping_for_update`),
			},
			{
				Config: config(second + "\nallow_stopping_for_update = true"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceID(&id, true),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "volume.#", "1"),
					testAccCheckAttachedVolume("beanstack_volume.data.1"),
				),
			},
			{
				Config: config("running = false"),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceID(&id, true),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "stopped"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "volume.#", "0"),
				),
			},
		},
	})
}

func TestAccInstanceContainerVolumes(t *testing.T) {
	var id string

	config := func(volume int) string {
		return testAccInstanceConfig("tf-acc-inst-vol-net", 1271, "10.251.0.0/24", fmt.Sprintf(`
			name   = "tf-acc-inst-vol"
			memory = "512Mi"

			volume {
				volume_id   = beanstack_volume.data[%d].id
				destination = "/data"
			}
		`, volume)) + testAccVolumesConfig("tf-acc-inst-vol", "filesystem")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceVolumesDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(0),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureInstanceID(&id),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
					testAccCheckAttachedVolume("beanstack_volume.data.0"),
				),
			},
			{
				Config: config(1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceID(&id, false),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
					testAccCheckAttachedVolume("beanstack_volume.data.1"),
				),
			},
		},
	})
}
