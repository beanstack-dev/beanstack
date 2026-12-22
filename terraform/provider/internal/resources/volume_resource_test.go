package resources_test

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	"fmt"
	"provider/internal/acctest"
	beanstack "provider/internal/client"
	"regexp"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testAccCheckVolumeAndPoolDestroy(s *terraform.State) error {
	err := acctest.CheckVolumeDestroy(s)
	if err != nil {
		return err
	}

	return acctest.CheckPoolDestroy(s)
}

func testAccVolumeConfig(poolName string, volume string) string {
	return acctest.ProviderConfig() + fmt.Sprintf(`
		resource "beanstack_pool" "test" {
			name = %q
			local {}
		}

		resource "beanstack_volume" "test" {
			pool_id = beanstack_pool.test.id
			%s
		}
	`, poolName, volume)
}

func testAccCaptureVolumeID(id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["beanstack_volume.test"]
		if !ok {
			return fmt.Errorf("beanstack_volume.test not found in state")
		}

		*id = rs.Primary.ID

		return nil
	}
}

func testAccCheckVolumeIDUnchanged(id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["beanstack_volume.test"]
		if !ok {
			return fmt.Errorf("beanstack_volume.test not found in state")
		}

		if rs.Primary.ID != *id {
			return fmt.Errorf("volume id changed from %s to %s", *id, rs.Primary.ID)
		}

		return nil
	}
}

func testAccWithClient(t *testing.T, do func(ctx context.Context, client *beanstack.Client)) {
	client, err := beanstack.NewBeanstackClient(acctest.Endpoint())
	if err != nil {
		t.Fatalf("creating beanstack client: %v", err)
	}
	defer acctest.CloseClient(client)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	do(ctx, client)
}

func testAccWaitVolumeGone(ctx context.Context, t *testing.T, client *beanstack.Client, identifier string) {
	for {
		_, err := client.VolumeService().InspectVolume(ctx, connect.NewRequest(&northbound.InspectVolumeRequest{
			Identifier: identifier,
		}))
		if connect.CodeOf(err) == connect.CodeNotFound {
			return
		}

		if err != nil {
			t.Fatalf("waiting for volume %s to be deleted: %v", identifier, err)
		}

		select {
		case <-ctx.Done():
			t.Fatalf("volume %s was not deleted in time", identifier)
		case <-time.After(time.Second):
		}
	}
}

func testAccCheckVolumeGone(id *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		client, err := beanstack.NewBeanstackClient(acctest.Endpoint())
		if err != nil {
			return fmt.Errorf("creating beanstack client: %w", err)
		}
		defer acctest.CloseClient(client)

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		_, err = client.VolumeService().InspectVolume(ctx, connect.NewRequest(&northbound.InspectVolumeRequest{
			Identifier: *id,
		}))
		if err == nil {
			return fmt.Errorf("volume %s still exists", *id)
		}

		if connect.CodeOf(err) != connect.CodeNotFound {
			return fmt.Errorf("inspecting volume %s: %w", *id, err)
		}

		return nil
	}
}

func TestAccVolumeBlock(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVolumeAndPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVolumeConfig("tf-acc-vol-block-pool", `
					name    = "tf-acc-vol-block"
					content = "block"
					size    = "1Gi"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("beanstack_volume.test", "id"),
					resource.TestCheckResourceAttrPair("beanstack_volume.test", "pool_id", "beanstack_pool.test", "id"),
					resource.TestCheckResourceAttr("beanstack_volume.test", "name", "tf-acc-vol-block"),
					resource.TestCheckResourceAttr("beanstack_volume.test", "content", "block"),
					resource.TestCheckResourceAttr("beanstack_volume.test", "size", "1Gi"),
					resource.TestCheckResourceAttrSet("beanstack_volume.test", "node_id"),
					resource.TestMatchResourceAttr("beanstack_volume.test", "serial", regexp.MustCompile(`^[0-9a-f]{20}$`)),
					resource.TestCheckResourceAttr("beanstack_volume.test", "status", "ready"),
					resource.TestCheckNoResourceAttr("beanstack_volume.test", "status_error"),
					resource.TestCheckNoResourceAttr("beanstack_volume.test", "attached_instance_id"),
					resource.TestCheckNoResourceAttr("beanstack_volume.test", "destination"),
				),
			},
			{
				ResourceName:      "beanstack_volume.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "beanstack_volume.test",
				ImportState:       true,
				ImportStateId:     "tf-acc-vol-block",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccVolumeFilesystemSerial(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVolumeAndPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVolumeConfig("tf-acc-vol-fs-pool", `
					name    = "tf-acc-vol-fs"
					content = "filesystem"
					size    = "512Mi"
					serial  = "tf-acc-serial"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_volume.test", "content", "filesystem"),
					resource.TestCheckResourceAttr("beanstack_volume.test", "size", "512Mi"),
					resource.TestCheckResourceAttr("beanstack_volume.test", "serial", "tf-acc-serial"),
					resource.TestCheckResourceAttr("beanstack_volume.test", "status", "ready"),
				),
			},
		},
	})
}

func TestAccVolumeSize(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVolumeAndPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVolumeConfig("tf-acc-vol-size-pool", `
					name    = "tf-acc-vol-size"
					content = "block"
					size    = "1Gi"
				`),
				Check: testAccCaptureVolumeID(&id),
			},
			{
				Config: testAccVolumeConfig("tf-acc-vol-size-pool", `
					name    = "tf-acc-vol-size"
					content = "block"
					size    = "1GiB"
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_volume.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckVolumeIDUnchanged(&id),
					resource.TestCheckResourceAttr("beanstack_volume.test", "size", "1GiB"),
				),
			},
			{
				Config: testAccVolumeConfig("tf-acc-vol-size-pool", `
					name    = "tf-acc-vol-size"
					content = "block"
					size    = "2Gi"
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_volume.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_volume.test", "size", "2Gi"),
					resource.TestCheckResourceAttr("beanstack_volume.test", "status", "ready"),
					testAccCheckVolumeGone(&id),
				),
			},
		},
	})
}

func TestAccVolumeOutOfBandDelete(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVolumeAndPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccVolumeConfig("tf-acc-vol-oob-pool", `
					name    = "tf-acc-vol-oob"
					content = "block"
					size    = "1Gi"
				`),
				Check: resource.TestCheckResourceAttrSet("beanstack_volume.test", "id"),
			},
			{
				PreConfig: func() {
					testAccWithClient(t, func(ctx context.Context, client *beanstack.Client) {
						_, err := client.VolumeService().DeleteVolume(ctx, connect.NewRequest(&northbound.DeleteVolumeRequest{
							Identifier: "tf-acc-vol-oob",
						}))
						if err != nil {
							t.Fatalf("deleting volume out of band: %v", err)
						}

						testAccWaitVolumeGone(ctx, t, client, "tf-acc-vol-oob")
					})
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccVolumeServerRejections(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVolumeAndPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_volume" "test" {
						name    = "tf-acc-vol-nopool"
						pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
						content = "block"
						size    = "1Gi"
					}
				`,
				ExpectError: regexp.MustCompile(`pool\s+not\s+found`),
			},
			{
				Config: testAccVolumeConfig("tf-acc-vol-reject-pool", `
					name    = "d6f1c4a2-0000-4000-8000-000000000001"
					content = "block"
					size    = "1Gi"
				`),
				ExpectError: regexp.MustCompile(`must\s+not\s+be\s+a\s+uuid`),
			},
			{
				Config: testAccVolumeConfig("tf-acc-vol-reject-pool", `
					name    = "tf-acc-vol-nonode"
					content = "block"
					size    = "1Gi"
					node_id = "d6f1c4a2-0000-4000-8000-000000000003"
				`),
				ExpectError: regexp.MustCompile(`node\s+not\s+found`),
			},
			{
				Config: testAccVolumeConfig("tf-acc-vol-reject-pool", `
					name    = "tf-acc-vol-dup"
					content = "block"
					size    = "1Gi"
				`) + `
					resource "beanstack_volume" "second" {
						pool_id = beanstack_pool.test.id
						name    = beanstack_volume.test.name
						content = "block"
						size    = "1Gi"
					}
				`,
				ExpectError: regexp.MustCompile(`a\s+volume\s+with\s+this\s+name\s+already\s+exists`),
			},
		},
	})
}

func TestAccPoolDeleteRefusedWithVolume(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPoolConfig("tf-acc-pool-busy", ""),
			},
			{
				PreConfig: func() {
					testAccWithClient(t, func(ctx context.Context, client *beanstack.Client) {
						_, err := client.VolumeService().CreateVolume(ctx, connect.NewRequest(&northbound.CreateVolumeRequest{
							Name:      "tf-acc-pool-busy-vol",
							Pool:      "tf-acc-pool-busy",
							SizeBytes: 1 << 30,
							Content:   beanstackTypes.VolumeContent_VOLUME_CONTENT_BLOCK,
						}))
						if err != nil {
							t.Fatalf("creating volume out of band: %v", err)
						}
					})
				},
				Config:      acctest.ProviderConfig(),
				ExpectError: regexp.MustCompile(`still\s+has\s+volumes`),
			},
			{
				PreConfig: func() {
					testAccWithClient(t, func(ctx context.Context, client *beanstack.Client) {
						_, err := client.VolumeService().DeleteVolume(ctx, connect.NewRequest(&northbound.DeleteVolumeRequest{
							Identifier: "tf-acc-pool-busy-vol",
						}))
						if err != nil {
							t.Fatalf("deleting volume out of band: %v", err)
						}

						testAccWaitVolumeGone(ctx, t, client, "tf-acc-pool-busy-vol")
					})
				},
				Config: acctest.ProviderConfig(),
			},
		},
	})
}

func testAccVolumeErrorStep(attributes string, expected string) resource.TestStep {
	return resource.TestStep{
		Config: acctest.ProviderConfig() + fmt.Sprintf(`
			resource "beanstack_volume" "test" {
				name = "tf-acc-volume-invalid"
				%s
			}
		`, attributes),
		ExpectError: regexp.MustCompile(expected),
	}
}

func TestAccVolumeInvalidConfigs(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			testAccVolumeErrorStep(`pool_id = "not-a-uuid"
				content = "block"
				size    = "1Gi"`,
				`invalid\s+uuid`),
			testAccVolumeErrorStep(`pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
				content = "bogus"
				size    = "1Gi"`,
				`value\s+must\s+be\s+one\s+of`),
			testAccVolumeErrorStep(`pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
				content = "block"
				size    = "lots"`,
				`invalid\s+size`),
			testAccVolumeErrorStep(`pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
				content = "block"
				size    = "1G"`,
				`not\s+a\s+multiple\s+of\s+4096`),
			testAccVolumeErrorStep(`pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
				content = "block"
				size    = "1Gi"
				node_id = "somenode"`,
				`invalid\s+uuid`),
			testAccVolumeErrorStep(`pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
				content = "block"
				size    = "1Gi"
				serial  = ""`,
				`length\s+must\s+be\s+between\s+1\s+and\s+20`),
			testAccVolumeErrorStep(`pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
				content = "block"
				size    = "1Gi"
				serial  = "abcdefghijklmnopqrstu"`,
				`length\s+must\s+be\s+between\s+1\s+and\s+20`),
			testAccVolumeErrorStep(`pool_id = "d6f1c4a2-0000-4000-8000-000000000000"
				content = "block"
				size    = "1Gi"
				timeouts { update = "1m" }`,
				`An\s+argument\s+named\s+"update"\s+is\s+not\s+expected\s+here`),
		},
	})
}
