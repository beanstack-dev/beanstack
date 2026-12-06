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
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testAccVipAttachmentConfig(kernel string, withSecond bool, attachment string) string {
	second := ""
	if withSecond {
		second = fmt.Sprintf(`
			resource "beanstack_instance" "b" {
				name      = "tf-acc-vipatt-b"
				image     = %q
				arch      = "x86_64"
				cpu_cores = 1
				memory    = "512Mi"
				disk      = "4Gi"
				microvm { kernel = %q }
				network { network_id = beanstack_network.test.id }
			}
		`, testAccRootfsImage, kernel)
	}

	return testAccVipNetworkConfig("tf-acc-vipatt-net", 1258, "10.238.0.0/24") + fmt.Sprintf(`
		resource "beanstack_instance" "a" {
			name      = "tf-acc-vipatt-a"
			image     = %q
			arch      = "x86_64"
			cpu_cores = 1
			memory    = "512Mi"
			disk      = "4Gi"
			microvm { kernel = %q }
			network { network_id = beanstack_network.test.id }
		}

		resource "beanstack_vip" "test" {
			name       = "tf-acc-vipatt"
			network_id = beanstack_network.test.id
		}
	`, testAccRootfsImage, kernel) + second + attachment
}

const testAccVipAttachmentToA = `
	resource "beanstack_vip_attachment" "test" {
		vip_id      = beanstack_vip.test.id
		instance_id = beanstack_instance.a.id
	}
`

func testAccCheckVipHolder(vipName string, instanceResource string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		instanceID := s.RootModule().Resources[instanceResource].Primary.ID

		client, err := beanstack.NewBeanstackClient(acctest.Endpoint())
		if err != nil {
			return fmt.Errorf("creating beanstack client: %w", err)
		}
		defer acctest.CloseClient(client)

		vip, err := client.VipService().InspectVip(context.Background(), connect.NewRequest(&northbound.InspectVipRequest{Identifier: vipName}))
		if err != nil {
			return fmt.Errorf("inspecting vip %s: %w", vipName, err)
		}

		if vip.Msg.GetHolderInstanceId() != instanceID {
			return fmt.Errorf("vip %s is held by %q, expected %s", vipName, vip.Msg.GetHolderInstanceId(), instanceID)
		}

		return nil
	}
}

func testAccCheckAllDestroyed(s *terraform.State) error {
	err := acctest.CheckInstanceDestroy(s)
	if err != nil {
		return err
	}

	err = acctest.CheckVipDestroy(s)
	if err != nil {
		return err
	}

	return acctest.CheckNetworkDestroy(s)
}

func TestAccVipAttachment(t *testing.T) {
	kernel := testAccMicroVMFixtures(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAllDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccVipAttachmentConfig(kernel, false, testAccVipAttachmentToA),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("beanstack_vip_attachment.test", "id", "beanstack_vip.test", "id"),
					resource.TestCheckResourceAttrPair("beanstack_vip_attachment.test", "holder_instance_id", "beanstack_instance.a", "id"),
					resource.TestCheckResourceAttr("beanstack_vip_attachment.test", "take", "false"),
					testAccCheckVipHolder("tf-acc-vipatt", "beanstack_instance.a"),
				),
			},
			{
				ResourceName:      "beanstack_vip_attachment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccVipAttachmentConfig(kernel, true, testAccVipAttachmentToA),
			},
			{
				PreConfig: func() {
					testAccWithClient(t, func(ctx context.Context, client *beanstack.Client) {
						_, err := client.VipService().AttachVip(ctx, connect.NewRequest(&northbound.AttachVipRequest{
							Identifier: "tf-acc-vipatt",
							Instance:   "tf-acc-vipatt-b",
							Take:       true,
						}))
						if err != nil {
							t.Fatalf("claiming vip out of band: %v", err)
						}
					})
				},
				Config: testAccVipAttachmentConfig(kernel, true, testAccVipAttachmentToA),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("beanstack_vip_attachment.test", "instance_id", "beanstack_instance.a", "id"),
					resource.TestCheckResourceAttrPair("beanstack_vip_attachment.test", "holder_instance_id", "beanstack_instance.b", "id"),
					testAccCheckVipHolder("tf-acc-vipatt", "beanstack_instance.b"),
				),
			},
			{
				Config: testAccVipAttachmentConfig(kernel, true, ""),
				Check:  testAccCheckVipHolder("tf-acc-vipatt", "beanstack_instance.b"),
			},
			{
				Config:      testAccVipAttachmentConfig(kernel, true, testAccVipAttachmentToA),
				ExpectError: regexp.MustCompile(`attached\s+to\s+another\s+instance`),
			},
			{
				Config: testAccVipAttachmentConfig(kernel, true, `
					resource "beanstack_vip_attachment" "test" {
						vip_id      = beanstack_vip.test.id
						instance_id = beanstack_instance.a.id
						take        = true
					}
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("beanstack_vip_attachment.test", "holder_instance_id", "beanstack_instance.a", "id"),
					testAccCheckVipHolder("tf-acc-vipatt", "beanstack_instance.a"),
				),
			},
		},
	})
}

func TestAccVipAttachmentServerRejections(t *testing.T) {
	kernel := testAccMicroVMFixtures(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 testAccContainerFixture(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAllDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccVipNetworkConfig("tf-acc-vipatt-rej-net", 1259, "10.239.0.0/24") + fmt.Sprintf(`
					resource "beanstack_instance" "c" {
						name      = "tf-acc-vipatt-ctr"
						image     = %q
						arch      = "x86_64"
						cpu_cores = 1
						memory    = "512Mi"
						disk      = "1Gi"
						container {
							process { args = ["/bin/sleep", "3600"] }
						}
						network { network_id = beanstack_network.test.id }
					}

					resource "beanstack_vip" "test" {
						name       = "tf-acc-vipatt-rej"
						network_id = beanstack_network.test.id
					}

					resource "beanstack_vip_attachment" "test" {
						vip_id      = beanstack_vip.test.id
						instance_id = beanstack_instance.c.id
					}
				`, testAccContainerImage),
				ExpectError: regexp.MustCompile(`cannot\s+be\s+attached\s+to\s+containers`),
			},
			{
				Config: testAccVipNetworkConfig("tf-acc-vipatt-rej-net", 1259, "10.239.0.0/24") + fmt.Sprintf(`
					resource "beanstack_instance" "m" {
						name      = "tf-acc-vipatt-mvm"
						image     = %q
						arch      = "x86_64"
						cpu_cores = 1
						memory    = "512Mi"
						disk      = "4Gi"
						microvm { kernel = %q }
						network { network_id = beanstack_network.test.id }
					}

					resource "beanstack_vip" "external" {
						name    = "tf-acc-vipatt-ext"
						address = "203.0.113.20"
					}

					resource "beanstack_vip_attachment" "test" {
						vip_id      = beanstack_vip.external.id
						instance_id = beanstack_instance.m.id
					}
				`, testAccRootfsImage, kernel),
				ExpectError: regexp.MustCompile(`attaching\s+external\s+vips\s+is\s+not\s+supported`),
			},
		},
	})
}

func TestAccVipAttachmentInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_vip_attachment" "test" {
						vip_id      = "not-a-uuid"
						instance_id = "d6f1c4a2-0000-4000-8000-000000000000"
					}
				`,
				ExpectError: regexp.MustCompile(`invalid\s+uuid`),
			},
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_vip_attachment" "test" {
						vip_id      = "d6f1c4a2-0000-4000-8000-000000000000"
						instance_id = "not-a-uuid"
					}
				`,
				ExpectError: regexp.MustCompile(`invalid\s+uuid`),
			},
		},
	})
}
