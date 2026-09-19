package acctest

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	beanstack "provider/internal/client"
	"provider/internal/provider"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"beanstack": providerserver.NewProtocol6WithError(provider.New()),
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
	//goland:noinspection GoUnhandledErrorResult
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_network" {
			continue
		}

		_, err := client.NetworkService().InspectNetwork(ctx, &northbound.InspectNetworkRequest{
			Identifier: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("network %s (%s) still exists after destroy", name, rs.Primary.ID)
		}
		if status.Code(err) != codes.NotFound {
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
	//goland:noinspection GoUnhandledErrorResult
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_pool" {
			continue
		}

		_, err := client.PoolService().InspectPool(ctx, &northbound.InspectPoolRequest{
			Identifier: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("pool %s (%s) still exists after destroy", name, rs.Primary.ID)
		}
		if status.Code(err) != codes.NotFound {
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
	//goland:noinspection GoUnhandledErrorResult
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_volume" {
			continue
		}

		_, err := client.VolumeService().InspectVolume(ctx, &northbound.InspectVolumeRequest{
			Identifier: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("volume %s (%s) still exists after destroy", name, rs.Primary.ID)
		}
		if status.Code(err) != codes.NotFound {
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
	//goland:noinspection GoUnhandledErrorResult
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_vip" {
			continue
		}

		_, err := client.VipService().InspectVip(ctx, &northbound.InspectVipRequest{
			Identifier: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("vip %s (%s) still exists after destroy", name, rs.Primary.ID)
		}
		if status.Code(err) != codes.NotFound {
			return fmt.Errorf("inspecting vip %s (%s): %w", name, rs.Primary.ID, err)
		}
	}

	return nil
}

const (
	ContainerImageName   = "it-fixture-alpine-container"
	containerImageSource = "oci://docker.io/library/alpine:latest"
)

func EnsureContainerImage(t *testing.T) {
	client, err := beanstack.NewBeanstackClient(Endpoint())
	if err != nil {
		t.Fatalf("creating beanstack client: %v", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	images, err := client.ImagesService().ListImages(ctx, &northbound.ListImagesRequest{})
	if err != nil {
		t.Fatalf("listing images: %v", err)
	}

	for _, image := range images.GetImages() {
		if image.GetName() == ContainerImageName {
			return
		}
	}

	name := ContainerImageName
	stream, err := client.ImagesService().CreateImageFromUrl(ctx, &northbound.CreateImageFromUrlRequest{
		Metadata: &northbound.ImageMetadata{
			Type:     northbound.ImageType_ContainerImage,
			Arch:     "x86_64",
			Name:     &name,
			InitMode: types.InitMode_InitImage,
		},
		Source: containerImageSource,
	})
	if err != nil {
		t.Fatalf("importing %s: %v", containerImageSource, err)
	}

	for {
		_, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("importing %s: %v", containerImageSource, err)
		}
	}
}

func CheckInstanceDestroy(s *terraform.State) error {
	client, err := beanstack.NewBeanstackClient(Endpoint())
	if err != nil {
		return fmt.Errorf("creating beanstack client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for name, rs := range s.RootModule().Resources {
		if rs.Type != "beanstack_instance" {
			continue
		}

		_, err := client.InstanceService().InspectInstance(ctx, &northbound.InspectInstanceRequest{
			Identifier: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("instance %s (%s) still exists after destroy", name, rs.Primary.ID)
		}
		if status.Code(err) != codes.NotFound {
			return fmt.Errorf("inspecting instance %s (%s): %w", name, rs.Primary.ID, err)
		}
	}

	return nil
}
