package acctest

import (
	"beanstack/api/controlplane/northbound"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	beanstack "provider/internal/client"
	"provider/internal/provider"
	"runtime"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var ProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"beanstack": providerserver.NewProtocol6WithError(provider.New()),
}

func CloseClient(client *beanstack.Client) {
	err := client.Close()
	if err != nil {
		log.Printf("closing beanstack client: %v", err)
	}
}

func Endpoint() string {
	endpoint := os.Getenv("BEANSTACK_ENDPOINT")
	if endpoint == "" {
		endpoint = "localhost:4546"
	}

	return endpoint
}

func ProviderConfig() string {
	return fmt.Sprintf(`
		provider "beanstack" {
			endpoint = %q
		}
	`, Endpoint())
}

func CheckNetworkDestroy(s *terraform.State) error {
	client, err := beanstack.NewBeanstackClient(Endpoint())
	if err != nil {
		return fmt.Errorf("creating beanstack client: %w", err)
	}
	defer CloseClient(client)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_network" {
			continue
		}

		_, err := client.NetworkService().InspectNetwork(ctx, connect.NewRequest(&northbound.InspectNetworkRequest{
			Identifier: rs.Primary.ID,
		}))
		if err == nil {
			return fmt.Errorf("network %s (%s) still exists after destroy", name, rs.Primary.ID)
		}

		if connect.CodeOf(err) != connect.CodeNotFound {
			return fmt.Errorf("inspecting network %s (%s): %w", name, rs.Primary.ID, err)
		}
	}

	return nil
}

func CheckPoolDestroy(s *terraform.State) error {
	client, err := beanstack.NewBeanstackClient(Endpoint())
	if err != nil {
		return fmt.Errorf("creating beanstack client: %w", err)
	}
	defer CloseClient(client)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_pool" {
			continue
		}

		_, err := client.PoolService().InspectPool(ctx, connect.NewRequest(&northbound.InspectPoolRequest{
			Identifier: rs.Primary.ID,
		}))
		if err == nil {
			return fmt.Errorf("pool %s (%s) still exists after destroy", name, rs.Primary.ID)
		}

		if connect.CodeOf(err) != connect.CodeNotFound {
			return fmt.Errorf("inspecting pool %s (%s): %w", name, rs.Primary.ID, err)
		}
	}

	return nil
}

func CheckVolumeDestroy(s *terraform.State) error {
	client, err := beanstack.NewBeanstackClient(Endpoint())
	if err != nil {
		return fmt.Errorf("creating beanstack client: %w", err)
	}
	defer CloseClient(client)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_volume" {
			continue
		}

		_, err := client.VolumeService().InspectVolume(ctx, connect.NewRequest(&northbound.InspectVolumeRequest{
			Identifier: rs.Primary.ID,
		}))
		if err == nil {
			return fmt.Errorf("volume %s (%s) still exists after destroy", name, rs.Primary.ID)
		}

		if connect.CodeOf(err) != connect.CodeNotFound {
			return fmt.Errorf("inspecting volume %s (%s): %w", name, rs.Primary.ID, err)
		}
	}

	return nil
}

func CheckVipDestroy(s *terraform.State) error {
	client, err := beanstack.NewBeanstackClient(Endpoint())
	if err != nil {
		return fmt.Errorf("creating beanstack client: %w", err)
	}
	defer CloseClient(client)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_vip" {
			continue
		}

		_, err := client.VipService().InspectVip(ctx, connect.NewRequest(&northbound.InspectVipRequest{
			Identifier: rs.Primary.ID,
		}))
		if err == nil {
			return fmt.Errorf("vip %s (%s) still exists after destroy", name, rs.Primary.ID)
		}

		if connect.CodeOf(err) != connect.CodeNotFound {
			return fmt.Errorf("inspecting vip %s (%s): %w", name, rs.Primary.ID, err)
		}
	}

	return nil
}

func fixturesScript() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "test", "e2e", "helpers", "fixtures.bash")
}

func Fixture(t *testing.T, function string) string {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("fixtures need TF_ACC and a running cluster")
	}

	command := exec.Command("bash", "-c", fmt.Sprintf("source %q && %s", fixturesScript(), function)) //nolint:gosec // The fixture function names are constants in the tests.
	command.Stderr = os.Stderr

	output, err := command.Output()
	if err != nil {
		t.Fatalf("ensuring fixture with %s: %v", function, err)
	}

	name := strings.TrimSpace(string(output))
	if name == "" {
		t.Fatalf("%s printed no fixture name", function)
	}

	return name
}

func CheckInstanceDestroy(s *terraform.State) error {
	client, err := beanstack.NewBeanstackClient(Endpoint())
	if err != nil {
		return fmt.Errorf("creating beanstack client: %w", err)
	}
	defer CloseClient(client)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_instance" {
			continue
		}

		_, err := client.InstanceService().InspectInstance(ctx, connect.NewRequest(&northbound.InspectInstanceRequest{
			Identifier: rs.Primary.ID,
		}))
		if err == nil {
			return fmt.Errorf("instance %s (%s) still exists after destroy", name, rs.Primary.ID)
		}

		if connect.CodeOf(err) != connect.CodeNotFound {
			return fmt.Errorf("inspecting instance %s (%s): %w", name, rs.Primary.ID, err)
		}
	}

	return nil
}
