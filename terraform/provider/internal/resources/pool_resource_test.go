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

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func testAccPoolConfig(name string, extra string) string {
	return acctest.ProviderConfig() + fmt.Sprintf(`
		resource "beanstack_pool" "test" {
			name = %q
			local {}
			%s
		}
	`, name, extra)
}

func testAccCapturePoolId(id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["beanstack_pool.test"]
		if !ok {
			return fmt.Errorf("beanstack_pool.test not found in state")
		}

		*id = rs.Primary.ID

		return nil
	}
}

func testAccCheckPoolIdUnchanged(id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["beanstack_pool.test"]
		if !ok {
			return fmt.Errorf("beanstack_pool.test not found in state")
		}

		if rs.Primary.ID != *id {
			return fmt.Errorf("pool id changed from %s to %s", *id, rs.Primary.ID)
		}

		return nil
	}
}

func testAccCheckPoolGone(id *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		client, err := beanstack.NewBeanstackClient(acctest.Endpoint())
		if err != nil {
			return fmt.Errorf("creating beanstack client: %w", err)
		}
		//goland:noinspection GoUnhandledErrorResult
		defer client.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		_, err = client.PoolService().InspectPool(ctx, &northbound.InspectPoolRequest{
			Identifier: *id,
		})
		if err == nil {
			return fmt.Errorf("pool %s still exists", *id)
		}

		if status.Code(err) != codes.NotFound {
			return fmt.Errorf("inspecting pool %s: %w", *id, err)
		}

		return nil
	}
}

func testAccDeletePoolOutOfBand(t *testing.T, identifier string) func() {
	return func() {
		client, err := beanstack.NewBeanstackClient(acctest.Endpoint())
		if err != nil {
			t.Fatalf("creating beanstack client: %v", err)
		}
		//goland:noinspection GoUnhandledErrorResult
		defer client.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		_, err = client.PoolService().DeletePool(ctx, &northbound.DeletePoolRequest{
			Identifier: identifier,
		})
		if err != nil {
			t.Fatalf("deleting pool out of band: %v", err)
		}

		for {
			_, err = client.PoolService().InspectPool(ctx, &northbound.InspectPoolRequest{
				Identifier: identifier,
			})
			if status.Code(err) == codes.NotFound {
				return
			}

			if err != nil {
				t.Fatalf("waiting for out of band pool delete: %v", err)
			}

			select {
			case <-ctx.Done():
				t.Fatalf("pool %s was not deleted out of band in time", identifier)
			case <-time.After(time.Second):
			}
		}
	}
}

func TestAccPoolLocal(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPoolConfig("tf-acc-pool-local", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("beanstack_pool.test", "id"),
					resource.TestCheckResourceAttr("beanstack_pool.test", "name", "tf-acc-pool-local"),
					resource.TestCheckResourceAttr("beanstack_pool.test", "scope", "nodelocal"),
					resource.TestCheckResourceAttr("beanstack_pool.test", "status", "ready"),
					resource.TestCheckNoResourceAttr("beanstack_pool.test", "status_error"),
				),
			},
			{
				ResourceName:      "beanstack_pool.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "beanstack_pool.test",
				ImportState:       true,
				ImportStateId:     "tf-acc-pool-local",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccPoolRename(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPoolConfig("tf-acc-pool-rename", ""),
				Check:  testAccCapturePoolId(&id),
			},
			{
				Config: testAccPoolConfig("tf-acc-pool-rename-after", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_pool.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("beanstack_pool.test", "name", "tf-acc-pool-rename-after"),
					resource.TestCheckResourceAttr("beanstack_pool.test", "status", "ready"),
					testAccCheckPoolGone(&id),
				),
			},
		},
	})
}

func TestAccPoolTimeoutsUpdate(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPoolConfig("tf-acc-pool-timeouts", ""),
				Check:  testAccCapturePoolId(&id),
			},
			{
				Config: testAccPoolConfig("tf-acc-pool-timeouts", `timeouts {
					create = "10m"
					delete = "10m"
				}`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("beanstack_pool.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckPoolIdUnchanged(&id),
					resource.TestCheckResourceAttr("beanstack_pool.test", "timeouts.create", "10m"),
					resource.TestCheckResourceAttr("beanstack_pool.test", "timeouts.delete", "10m"),
					resource.TestCheckResourceAttr("beanstack_pool.test", "status", "ready"),
				),
			},
		},
	})
}

func TestAccPoolOutOfBandDelete(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPoolConfig("tf-acc-pool-oob", ""),
				Check:  resource.TestCheckResourceAttrSet("beanstack_pool.test", "id"),
			},
			{
				PreConfig:          testAccDeletePoolOutOfBand(t, "tf-acc-pool-oob"),
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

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

func TestAccPoolServerRejections(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		CheckDestroy:             acctest.CheckPoolDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccPoolConfig("d6f1c4a2-0000-4000-8000-000000000000", ""),
				ExpectError: regexp.MustCompile(`names\s+cannot\s+be\s+a\s+uuid`),
			},
			{
				Config: acctest.ProviderConfig() + `
					resource "beanstack_pool" "first" {
						name = "tf-acc-pool-dup"
						local {}
					}

					resource "beanstack_pool" "second" {
						name = beanstack_pool.first.name
						local {}
					}
				`,
				ExpectError: regexp.MustCompile(`unique\s+constraint\s+violation`),
			},
		},
	})
}
