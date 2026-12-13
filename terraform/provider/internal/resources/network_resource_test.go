package resources_test

import (
	"beanstack/api/controlplane/northbound"
	"context"
	"fmt"
	"provider/internal/acctest"
	beanstack "provider/internal/client"
	"regexp"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccNetworkVxlanDefaults(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name  = "tf-acc-net-defaults"
						vxlan {}
					}
				`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("beanstack_network.test", tfjsonpath.New("ipam_mode"), knownvalue.StringExact("manual")),
						plancheck.ExpectKnownValue("beanstack_network.test", tfjsonpath.New("dns_mode"), knownvalue.StringExact("default")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("beanstack_network.test", "id"),
					resource.TestCheckResourceAttr("beanstack_network.test", "name", "tf-acc-net-defaults"),
					resource.TestCheckResourceAttr("beanstack_network.test", "vxlan.fdb", "vtep"),
					resource.TestCheckResourceAttr("beanstack_network.test", "nat_enabled", "false"),
					resource.TestCheckResourceAttr("beanstack_network.test", "ipam_mode", "manual"),
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_mode", "default"),
					resource.TestCheckNoResourceAttr("beanstack_network.test", "vlan.vlan_id"),
					resource.TestCheckNoResourceAttr("beanstack_network.test", "subnet"),
					resource.TestCheckNoResourceAttr("beanstack_network.test", "node_id"),
					resource.TestCheckResourceAttr("beanstack_network.test", "status", "ready"),
					resource.TestCheckNoResourceAttr("beanstack_network.test", "status_error"),
				),
			},
			{
				ResourceName:      "beanstack_network.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccNetworkVlanNat(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name        = "tf-acc-net-vlan"
						vlan { vlan_id = 1234 }
						nat_enabled = true
						subnet      = "10.213.0.0/24"
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_network.test", "vlan.vlan_id", "1234"),
					resource.TestCheckResourceAttr("beanstack_network.test", "nat_enabled", "true"),
					resource.TestCheckResourceAttr("beanstack_network.test", "subnet", "10.213.0.0/24"),
					resource.TestCheckResourceAttr("beanstack_network.test", "ipam_mode", "auto"),
					resource.TestCheckNoResourceAttr("beanstack_network.test", "vxlan.fdb"),
				),
			},
		},
	})
}

func TestAccNetworkVlanNatIpv6(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name        = "tf-acc-net-vlan6"
						vlan { vlan_id = 1236 }
						nat_enabled = true
						subnet      = "fd00:beef:4d4::/64"
					}
				`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("beanstack_network.test", tfjsonpath.New("ipam_mode"), knownvalue.StringExact("auto")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_network.test", "vlan.vlan_id", "1236"),
					resource.TestCheckResourceAttr("beanstack_network.test", "nat_enabled", "true"),
					resource.TestCheckResourceAttr("beanstack_network.test", "subnet", "fd00:beef:4d4::/64"),
					resource.TestCheckResourceAttr("beanstack_network.test", "ipam_mode", "auto"),
					resource.TestCheckResourceAttr("beanstack_network.test", "status", "ready"),
				),
			},
			{
				ResourceName:      "beanstack_network.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccNetworkLocalCustomDns(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name            = "tf-acc-net-local"
						local {}
						subnet          = "10.214.0.0/24"
						dns_nameservers = ["9.9.9.9", "149.112.112.112"]
					}
				`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("beanstack_network.test", tfjsonpath.New("ipam_mode"), knownvalue.StringExact("auto")),
						plancheck.ExpectKnownValue("beanstack_network.test", tfjsonpath.New("dns_mode"), knownvalue.StringExact("custom")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_network.test", "ipam_mode", "auto"),
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_mode", "custom"),
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_nameservers.#", "2"),
					resource.TestCheckResourceAttrSet("beanstack_network.test", "node_id"),
					resource.TestCheckNoResourceAttr("beanstack_network.test", "vxlan.fdb"),
				),
			},
			{
				ResourceName:      "beanstack_network.test",
				ImportState:       true,
				ImportStateId:     "tf-acc-net-local",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccNetworkLocalPinnedNode(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "first" {
						name = "tf-acc-net-local-first"
						local {}
					}

					resource "beanstack_network" "pinned" {
						name    = "tf-acc-net-local-pinned"
						node_id = beanstack_network.first.node_id
						local {}
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("beanstack_network.first", "node_id"),
					resource.TestCheckResourceAttrPair("beanstack_network.pinned", "node_id", "beanstack_network.first", "node_id"),
				),
			},
			{
				ResourceName:      "beanstack_network.pinned",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccNetworkRename(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name  = "tf-acc-net-rename"
						vxlan {}
					}
				`,
				Check: resource.TestCheckResourceAttrSet("beanstack_network.test", "id"),
			},
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name  = "tf-acc-net-rename-after"
						vxlan {}
					}
				`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_network.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("beanstack_network.test", "name", "tf-acc-net-rename-after"),
			},
		},
	})
}

func TestAccNetworkModifyDns(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name            = "tf-acc-net-dns"
						vxlan {}
						subnet          = "10.216.0.0/24"
						dns_nameservers = ["9.9.9.9"]
					}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_mode", "custom"),
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_nameservers.0", "9.9.9.9"),
				),
			},
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name            = "tf-acc-net-dns"
						vxlan {}
						subnet          = "10.216.0.0/24"
						dns_nameservers = ["1.1.1.1", "8.8.8.8"]
					}
				`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_network.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_mode", "custom"),
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_nameservers.#", "2"),
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_nameservers.0", "1.1.1.1"),
					resource.TestCheckResourceAttrSet("beanstack_network.test", "status"),
				),
			},
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name   = "tf-acc-net-dns"
						vxlan {}
						subnet = "10.216.0.0/24"
					}
				`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_network.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue("beanstack_network.test", tfjsonpath.New("dns_mode"), knownvalue.StringExact("default")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_network.test", "dns_mode", "default"),
					resource.TestCheckNoResourceAttr("beanstack_network.test", "dns_nameservers.#"),
				),
			},
		},
	})
}

func testAccDeleteNetworkOutOfBand(t *testing.T, identifier string) func() {
	return func() {
		client, err := beanstack.NewBeanstackClient(acctest.Endpoint())
		if err != nil {
			t.Fatalf("creating beanstack client: %v", err)
		}
		defer acctest.CloseClient(client)

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		_, err = client.NetworkService().DeleteNetwork(ctx, connect.NewRequest(&northbound.DeleteNetworkRequest{
			Identifier: identifier,
		}))
		if err != nil {
			t.Fatalf("deleting network out of band: %v", err)
		}
	}
}

func TestAccNetworkOutOfBandDelete(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckNetworkDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_network" "test" {
						name  = "tf-acc-net-oob"
						vxlan {}
					}
				`,
				Check: resource.TestCheckResourceAttrSet("beanstack_network.test", "id"),
			},
			{
				PreConfig:          testAccDeleteNetworkOutOfBand(t, "tf-acc-net-oob"),
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccNetworkErrorStep(attributes string, expected string) resource.TestStep {
	return resource.TestStep{
		Config: acctest.ProviderConfig() + fmt.Sprintf(`
			resource "beanstack_network" "test" {
				name = "tf-acc-net-invalid"
				%s
			}
		`, attributes),
		ExpectError: regexp.MustCompile(expected),
	}
}

func TestAccNetworkInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			testAccNetworkErrorStep(``,
				`Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			testAccNetworkErrorStep(`vxlan {}
				local {}`,
				`Invalid\s+Attribute\s+Combination`),
			testAccNetworkErrorStep(`vxlan { fbd = "evpn" }`,
				`An\s+argument\s+named\s+"fbd"\s+is\s+not\s+expected\s+here`),
			testAccNetworkErrorStep(`vlan {}`,
				`Attribute\s+"vlan.vlan_id"\s+must\s+be\s+specified\s+when\s+"vlan"\s+is\s+specified`),
			testAccNetworkErrorStep(`vlan { vlan_id = 0 }`,
				`value\s+must\s+be\s+between\s+1\s+and\s+4094`),
			testAccNetworkErrorStep(`vlan { vlan_id = 4095 }`,
				`value\s+must\s+be\s+between\s+1\s+and\s+4094`),
			testAccNetworkErrorStep(`vxlan { fdb = "bogus" }`,
				`value\s+must\s+be\s+one\s+of`),
			testAccNetworkErrorStep(`vxlan {}
				nat_enabled = true`,
				`subnet\s+is\s+required\s+when\s+nat_enabled\s+is\s+true`),
			testAccNetworkErrorStep(`local {}
				node_id = "somenode"`,
				`invalid\s+uuid`),
			testAccNetworkErrorStep(`vxlan {}
				node_id = "d6f1c4a2-0000-4000-8000-000000000000"`,
				`node_id\s+only\s+applies\s+to\s+local\s+transport\s+networks`),
			testAccNetworkErrorStep(`vxlan {}
				ipam_mode = "bogus"`,
				`value\s+must\s+be\s+one\s+of`),
			testAccNetworkErrorStep(`vxlan {}
				dns_mode = "bogus"`,
				`value\s+must\s+be\s+one\s+of`),
			testAccNetworkErrorStep(`vxlan {}
				dns_nameservers = []`,
				`at\s+least\s+1`),
			testAccNetworkErrorStep(`vxlan {}
				subnet = ""`,
				`at\s+least\s+1`),
		},
	})
}

func TestAccNetworkServerRejections(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			testAccNetworkErrorStep(`vxlan {}
				ipam_mode = "unmanaged"
				subnet = "10.215.0.0/24"`,
				`subnet:\s+must\s+be\s+empty\s+when\s+ipam_mode\s+is\s+IPAM_MODE_UNMANAGED`),
			testAccNetworkErrorStep(`vxlan {}
				ipam_mode   = "unmanaged"
				nat_enabled = true
				subnet      = "10.215.0.0/24"`,
				`nat_enabled:\s+must\s+be\s+false\s+when\s+ipam_mode\s+is\s+IPAM_MODE_UNMANAGED`),
			testAccNetworkErrorStep(`vxlan {}
				ipam_mode = "unmanaged"
				dns_mode = "none"`,
				`dns_mode:\s+must\s+be\s+DNS_MODE_DEFAULT\s+when\s+ipam_mode\s+is\s+IPAM_MODE_UNMANAGED`),
			testAccNetworkErrorStep(`vxlan {}
				ipam_mode = "auto"`,
				`subnet:\s+must\s+not\s+be\s+empty\s+when\s+ipam_mode\s+is\s+IPAM_MODE_AUTO`),
			testAccNetworkErrorStep(`vxlan {}
				subnet = "not-a-cidr"`,
				`subnet:\s+must\s+be\s+a\s+valid\s+CIDR`),
			testAccNetworkErrorStep(`vxlan {}
				dns_mode = "custom"
				subnet = "10.215.0.0/24"`,
				`dns_nameservers:\s+must\s+not\s+be\s+empty\s+when\s+dns_mode\s+is\s+DNS_MODE_CUSTOM`),
			testAccNetworkErrorStep(`vxlan {}
				dns_mode = "default"
				dns_nameservers = ["9.9.9.9"]
				subnet = "10.215.0.0/24"`,
				`dns_nameservers:\s+must\s+be\s+empty\s+unless\s+dns_mode\s+is\s+DNS_MODE_CUSTOM`),
			testAccNetworkErrorStep(`vxlan {}
				dns_nameservers = ["9.9.9.9"]`,
				`dns_mode:\s+must\s+not\s+be\s+DNS_MODE_CUSTOM\s+when\s+subnet\s+is\s+empty`),
			testAccNetworkErrorStep(`vxlan {}
				dns_nameservers = ["not-an-ip"]
				subnet = "10.215.0.0/24"`,
				`dns_nameservers\[0\]:\s+must\s+be\s+a\s+valid\s+IPv4\s+address`),
			testAccNetworkErrorStep(`vxlan {}
				dns_nameservers = ["fd00::1"]
				subnet = "10.215.0.0/24"`,
				`dns_nameservers\[0\]:\s+must\s+be\s+a\s+valid\s+IPv4\s+address`),
			testAccNetworkErrorStep(`vxlan {}
				dns_nameservers = ["9.9.9.9", "9.9.9.9"]
				subnet = "10.215.0.0/24"`,
				`dns_nameservers\[1\]:\s+duplicate\s+nameserver`),
			testAccNetworkErrorStep(`local {}
				node_id = "d6f1c4a2-0000-4000-8000-000000000000"`,
				`node\s+not\s+found`),
		},
	})
}
