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

func testAccCheckVipAndNetworkDestroy(s *terraform.State) error {
	err := acctest.CheckVipDestroy(s)
	if err != nil {
		return err
	}

	return acctest.CheckNetworkDestroy(s)
}

func testAccVipNetworkConfig(networkName string, vlanID int, subnet string) string {
	return acctest.ProviderConfig() + fmt.Sprintf(`
		resource "beanstack_network" "test" {
			name   = %q
			subnet = %q
			vlan {
				vlan_id = %d
			}
		}
	`, networkName, subnet, vlanID)
}

func testAccVipConfig(networkName string, vlanID int, subnet string, vip string) string {
	return testAccVipNetworkConfig(networkName, vlanID, subnet) + fmt.Sprintf(`
		resource "beanstack_vip" "test" {
			network_id = beanstack_network.test.id
			%s
		}
	`, vip)
}

func TestAccVipScoped(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVipAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVipConfig("tf-acc-vip-scoped-net", 1240, "10.221.0.0/24", `
					name = "tf-acc-vip-scoped"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("beanstack_vip.test", "id"),
					resource.TestCheckResourceAttr("beanstack_vip.test", "name", "tf-acc-vip-scoped"),
					resource.TestCheckResourceAttrPair("beanstack_vip.test", "network_id", "beanstack_network.test", "id"),
					resource.TestMatchResourceAttr("beanstack_vip.test", "address", regexp.MustCompile(`^10\.221\.0\.\d+$`)),
					resource.TestCheckResourceAttr("beanstack_vip.test", "status", "ready"),
					resource.TestCheckNoResourceAttr("beanstack_vip.test", "status_error"),
					resource.TestCheckNoResourceAttr("beanstack_vip.test", "holder_instance_id"),
				),
			},
			{
				ResourceName:      "beanstack_vip.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "beanstack_vip.test",
				ImportState:       true,
				ImportStateId:     "tf-acc-vip-scoped",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccVipScopedAddress(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVipAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVipConfig("tf-acc-vip-addr-net", 1241, "10.222.0.0/24", `
					name    = "tf-acc-vip-addr"
					address = "10.222.0.50"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_vip.test", "address", "10.222.0.50"),
					resource.TestCheckResourceAttr("beanstack_vip.test", "status", "ready"),
				),
			},
		},
	})
}

func TestAccVipExternal(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckVipDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_vip" "test" {
						name    = "tf-acc-vip-external"
						address = "203.0.113.10"
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_vip.test", "address", "203.0.113.10"),
					resource.TestCheckNoResourceAttr("beanstack_vip.test", "network_id"),
					resource.TestCheckResourceAttr("beanstack_vip.test", "status", "ready"),
				),
			},
			{
				ResourceName:      "beanstack_vip.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccVipRename(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckVipDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_vip" "test" {
						name    = "tf-acc-vip-rename"
						address = "203.0.113.11"
					}
				`,
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources["beanstack_vip.test"].Primary.ID
					return nil
				},
			},
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_vip" "test" {
						name    = "tf-acc-vip-rename-after"
						address = "203.0.113.11"
					}
				`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_vip.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_vip.test", "name", "tf-acc-vip-rename-after"),
					func(s *terraform.State) error {
						if s.RootModule().Resources["beanstack_vip.test"].Primary.ID == id {
							return fmt.Errorf("vip id %s was not replaced", id)
						}

						return nil
					},
				),
			},
		},
	})
}

func TestAccVipOutOfBandDelete(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckVipDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_vip" "test" {
						name    = "tf-acc-vip-oob"
						address = "203.0.113.12"
					}
				`,
			},
			{
				PreConfig: func() {
					testAccWithClient(t, func(ctx context.Context, client *beanstack.Client) {
						_, err := client.VipService().DeleteVip(ctx, connect.NewRequest(&northbound.DeleteVipRequest{
							Identifier: "tf-acc-vip-oob",
						}))
						if err != nil {
							t.Fatalf("deleting vip out of band: %v", err)
						}
					})
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccVipErrorStep(attributes string, expected string) resource.TestStep {
	return resource.TestStep{
		Config: acctest.ProviderConfig() + fmt.Sprintf(`
			resource "beanstack_vip" "test" {
				%s
			}
		`, attributes),
		ExpectError: regexp.MustCompile(expected),
	}
}

func TestAccVipInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			testAccVipErrorStep(`name = "tf-acc-vip-invalid"`,
				`address\s+must\s+be\s+set\s+for\s+an\s+external\s+vip`),
			testAccVipErrorStep(`name    = "tf-acc-vip-invalid"
				address = "not-an-ip"`,
				`is\s+not\s+an\s+IPv4\s+address`),
			testAccVipErrorStep(`name    = "tf-acc-vip-invalid"
				address = "fd00::1"`,
				`is\s+not\s+an\s+IPv4\s+address`),
			testAccVipErrorStep(`name       = "tf-acc-vip-invalid"
				network_id = "not-a-uuid"`,
				`invalid\s+uuid`),
			testAccVipErrorStep(`name    = ""
				address = "203.0.113.13"`,
				`at\s+least\s+1`),
		},
	})
}

func TestAccVipServerRejections(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVipAndNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name      = "tf-acc-vip-unmanaged-net"
						ipam_mode = "unmanaged"
						vxlan {}
					}

					resource "beanstack_vip" "test" {
						name       = "tf-acc-vip-unmanaged"
						network_id = beanstack_network.test.id
					}
				`,
				ExpectError: regexp.MustCompile(`IPAM_MODE_UNMANAGED`),
			},
			{
				Config: testAccVipConfig("tf-acc-vip-reject-net", 1242, "10.223.0.0/24", `
					name    = "tf-acc-vip-outside"
					address = "10.99.0.1"
				`),
				ExpectError: regexp.MustCompile(`is\s+outside\s+the\s+network's\s+subnet`),
			},
			{
				Config: testAccVipConfig("tf-acc-vip-reject-net", 1242, "10.223.0.0/24", `
					name = "d6f1c4a2-0000-4000-8000-000000000002"
				`),
				ExpectError: regexp.MustCompile(`must\s+not\s+be\s+a\s+uuid`),
			},
			{
				Config: testAccVipConfig("tf-acc-vip-reject-net", 1242, "10.223.0.0/24", `
					name    = "tf-acc-vip-inuse"
					address = "10.223.0.60"
				`) + `
					resource "beanstack_vip" "second" {
						network_id = beanstack_network.test.id
						name       = "tf-acc-vip-inuse-second"
						address    = beanstack_vip.test.address
					}
				`,
				ExpectError: regexp.MustCompile(`is\s+already\s+a\s+vip\s+on\s+the\s+network`),
			},
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_vip" "first" {
						name    = "tf-acc-vip-dup"
						address = "203.0.113.14"
					}

					resource "beanstack_vip" "second" {
						name    = beanstack_vip.first.name
						address = "203.0.113.15"
					}
				`,
				ExpectError: regexp.MustCompile(`a\s+vip\s+with\s+this\s+name\s+already\s+exists`),
			},
		},
	})
}
