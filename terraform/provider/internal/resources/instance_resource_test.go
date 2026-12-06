package resources_test

import (
	"beanstack/api/controlplane/northbound"
	"context"
	"fmt"
	"provider/internal/acctest"
	beanstack "provider/internal/client"
	"regexp"
	"testing"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testAccInstanceErrorStep(attributes string, expected string) resource.TestStep {
	return resource.TestStep{
		Config: acctest.ProviderConfig() + fmt.Sprintf(`
			resource "beanstack_instance" "test" {
				name = "tf-acc-inst-invalid"
				%s
			}
		`, attributes),
		ExpectError: regexp.MustCompile(expected),
	}
}

const testAccContainerImage = "it-fixture-alpine-container"

func testAccContainerFixture(t *testing.T) func() {
	return func() {
		name := acctest.Fixture(t, "ensure_fixture_container_image")
		if name != testAccContainerImage {
			t.Fatalf("container fixture is %q, the tests expect %q", name, testAccContainerImage)
		}
	}
}

const testAccInstanceBase = `
	image     = "it-fixture-alpine-container"
	arch      = "x86_64"
	cpu_cores = 1
	memory    = "512Mi"
	disk      = "1Gi"
`

func TestAccInstanceInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_instance" "test" {
						name = "tf-acc-inst-plan"
				` + testAccInstanceBase + `
						container {}
					}
				`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			testAccInstanceErrorStep(testAccInstanceBase,
				`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container { bogus = "x" }`,
				`An\s+argument\s+named\s+"bogus"\s+is\s+not\s+expected\s+here`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container {
					process { argz = ["x"] }
				}`,
				`An\s+argument\s+named\s+"argz"\s+is\s+not\s+expected\s+here`),
			testAccInstanceErrorStep(`
				image     = "it-fixture-alpine-container"
				arch      = "x86_64"
				cpu_cores = 0
				memory    = "512Mi"
				disk      = "1Gi"
				container {}`,
				`value\s+must\s+be\s+at\s+least\s+1`),
			testAccInstanceErrorStep(`
				image     = "it-fixture-alpine-container"
				arch      = "x86_64"
				cpu_cores = 1
				memory    = "lots"
				disk      = "1Gi"
				container {}`,
				`invalid\s+size`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container {}
				network { network_id = "not-a-uuid" }`,
				`invalid\s+uuid`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container {}
				network { mac_address = "02:00:00:00:00:01" }`,
				`network_id`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container {}
				network {
					network_id  = "d6f1c4a2-0000-4000-8000-000000000000"
					mac_address = "not-a-mac"
				}`,
				`invalid\s+MAC`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container {}
				network {
					network_id = "d6f1c4a2-0000-4000-8000-000000000000"
					netwrk_id  = "typo"
				}`,
				`An\s+argument\s+named\s+"netwrk_id"\s+is\s+not\s+expected\s+here`),
			testAccInstanceErrorStep(testAccInstanceBase+`
				container {
					process { args = [] }
				}`,
				`at\s+least\s+1`),
		},
	})
}

func testAccCheckInstanceAndNetworkDestroy(s *terraform.State) error {
	err := acctest.CheckInstanceDestroy(s)
	if err != nil {
		return err
	}

	return acctest.CheckNetworkDestroy(s)
}

func testAccInstanceConfig(networkName string, vlanID int, subnet string, instance string) string {
	return testAccVipNetworkConfig(networkName, vlanID, subnet) + fmt.Sprintf(`
		resource "beanstack_instance" "test" {
			image     = %q
			arch      = "x86_64"
			cpu_cores = 1
			disk      = "1Gi"

			container {
				process {
					args = ["/bin/sleep", "3600"]
					cwd  = "/"
				}
			}

			network {
				network_id = beanstack_network.test.id
			}

			%s
		}
	`, testAccContainerImage, instance)
}

func testAccCaptureInstanceID(id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["beanstack_instance.test"]
		if !ok {
			return fmt.Errorf("beanstack_instance.test not found in state")
		}

		*id = rs.Primary.ID

		return nil
	}
}

func testAccCheckInstanceID(id *string, same bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		current := s.RootModule().Resources["beanstack_instance.test"].Primary.ID
		if same && current != *id {
			return fmt.Errorf("instance id changed from %s to %s", *id, current)
		}

		if !same && current == *id {
			return fmt.Errorf("instance id %s was not replaced", current)
		}

		return nil
	}
}

func TestAccInstanceContainer(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccInstanceConfig("tf-acc-inst-net", 1250, "10.230.0.0/24", `
					name   = "tf-acc-inst"
					memory = "512Mi"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("beanstack_instance.test", "id"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "image", testAccContainerImage),
					resource.TestCheckResourceAttr("beanstack_instance.test", "memory", "512Mi"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "running", "true"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "reservation_status", "placed"),
					resource.TestCheckNoResourceAttr("beanstack_instance.test", "reservation_error"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "container.process.args.0", "/bin/sleep"),
					resource.TestCheckResourceAttrPair("beanstack_instance.test", "network.0.network_id", "beanstack_network.test", "id"),
					resource.TestMatchResourceAttr("beanstack_instance.test", "network.0.mac_address", regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)),
					resource.TestMatchResourceAttr("beanstack_instance.test", "network.0.addresses.0", regexp.MustCompile(`^10\.230\.0\.\d+$`)),
				),
			},
			{
				ResourceName:      "beanstack_instance.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "beanstack_instance.test",
				ImportState:       true,
				ImportStateId:     "tf-acc-inst",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccInstanceStop(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccInstanceConfig("tf-acc-inst-power-net", 1251, "10.231.0.0/24", `
					name   = "tf-acc-inst-power"
					memory = "512Mi"
				`),
				Check: testAccCaptureInstanceID(&id),
			},
			{
				Config: testAccInstanceConfig("tf-acc-inst-power-net", 1251, "10.231.0.0/24", `
					name    = "tf-acc-inst-power"
					memory  = "512Mi"
					running = false
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceID(&id, true),
					resource.TestCheckResourceAttr("beanstack_instance.test", "running", "false"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "stopped"),
				),
			},
		},
	})
}

func TestAccInstanceCreateStopped(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccInstanceConfig("tf-acc-inst-stopped-net", 1252, "10.232.0.0/24", `
					name    = "tf-acc-inst-stopped"
					memory  = "512Mi"
					running = false
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_instance.test", "running", "false"),
					resource.TestCheckResourceAttr("beanstack_instance.test", "reservation_status", "placed"),
					resource.TestMatchResourceAttr("beanstack_instance.test", "status", regexp.MustCompile(`^(creating|stopped)$`)),
				),
			},
		},
	})
}

func TestAccInstanceReplaceAndRespell(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccInstanceConfig("tf-acc-inst-replace-net", 1253, "10.233.0.0/24", `
					name   = "tf-acc-inst-replace"
					memory = "512Mi"
				`),
				Check: testAccCaptureInstanceID(&id),
			},
			{
				Config: testAccInstanceConfig("tf-acc-inst-replace-net", 1253, "10.233.0.0/24", `
					name   = "tf-acc-inst-replace"
					memory = "512MiB"
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceID(&id, true),
					resource.TestCheckResourceAttr("beanstack_instance.test", "memory", "512MiB"),
				),
			},
			{
				Config: testAccInstanceConfig("tf-acc-inst-replace-net", 1253, "10.233.0.0/24", `
					name   = "tf-acc-inst-replace-after"
					memory = "512MiB"
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_instance.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckInstanceID(&id, false),
					resource.TestCheckResourceAttr("beanstack_instance.test", "status", "running"),
				),
			},
		},
	})
}

func TestAccInstanceOutOfBand(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccInstanceConfig("tf-acc-inst-oob-net", 1254, "10.234.0.0/24", `
					name   = "tf-acc-inst-oob"
					memory = "512Mi"
				`),
			},
			{
				PreConfig: func() {
					testAccWithClient(t, func(ctx context.Context, client *beanstack.Client) {
						_, err := client.InstanceService().StopInstance(ctx, connect.NewRequest(&northbound.StopInstanceRequest{
							Identifier: "tf-acc-inst-oob",
						}))
						if err != nil {
							t.Fatalf("stopping instance out of band: %v", err)
						}
					})
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check:              resource.TestCheckResourceAttr("beanstack_instance.test", "running", "false"),
			},
			{
				PreConfig: func() {
					testAccWithClient(t, func(ctx context.Context, client *beanstack.Client) {
						_, err := client.InstanceService().DeleteInstance(ctx, connect.NewRequest(&northbound.DeleteInstanceRequest{
							Identifier: "tf-acc-inst-oob",
							Force:      true,
						}))
						if err != nil {
							t.Fatalf("deleting instance out of band: %v", err)
						}
					})
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccInstanceServerRejections(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckInstanceAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_instance" "test" {
						name      = "tf-acc-inst-noimage"
						image     = "tf-acc-image-does-not-exist"
						arch      = "x86_64"
						cpu_cores = 1
						memory    = "512Mi"
						disk      = "1Gi"
						container {}
					}
				`,
				ExpectError: regexp.MustCompile(`image\s+not\s+found`),
			},
			{
				Config: acctest.ProviderConfig() + fmt.Sprintf(`
					resource "beanstack_instance" "test" {
						name      = "tf-acc-inst-nonet"
						image     = %q
						arch      = "x86_64"
						cpu_cores = 1
						memory    = "512Mi"
						disk      = "1Gi"
						container {}
						network {
							network_id = "d6f1c4a2-0000-4000-8000-000000000000"
						}
					}
				`, testAccContainerImage),
				ExpectError: regexp.MustCompile(`network\s+not\s+found`),
			},
		},
	})
}
