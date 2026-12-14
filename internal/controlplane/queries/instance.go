package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type InspectInstanceNetwork struct {
	Network   *repositories.Network
	Adapter   *repositories.NetworkAdapter
	Addresses []string
}

type InspectInstanceQuery struct {
	Identifier string
}

type InspectInstanceResult struct {
	Instance *repositories.Instance
	Image    string
	Kernel   string
	Networks []InspectInstanceNetwork
}

func HandleInspectInstance(ctx context.Context, query InspectInstanceQuery) (InspectInstanceResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, scope, dbContext, query.Identifier)
	if err != nil {
		return InspectInstanceResult{}, err
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instance.GetID()))

	instanceNetworks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIDs(instance.GetNetworkOrder()))
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("getting networks: %w", err)
	}

	networkAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instance.GetID()))
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("getting network adapters: %w", err)
	}

	networks := make([]InspectInstanceNetwork, 0, len(instanceNetworks))

	for _, instanceNetwork := range instanceNetworks {
		var networkAdapter *repositories.NetworkAdapter

		for _, adapter := range networkAdapters {
			if adapter.GetNetworkID() == instanceNetwork.GetID() {
				networkAdapter = adapter
				break
			}
		}

		if networkAdapter == nil {
			return InspectInstanceResult{}, fmt.Errorf("network adapter not found for network %s", instanceNetwork.GetID().String())
		}

		ipAddresses, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithNetworkAdapterID(networkAdapter.GetID()))
		if err != nil {
			return InspectInstanceResult{}, fmt.Errorf("getting addresses of network adapter %s: %w", networkAdapter.GetID(), err)
		}

		addresses := make([]string, 0, len(ipAddresses))
		for _, ipAddress := range ipAddresses {
			addresses = append(addresses, ipAddress.GetAddress())
		}

		networks = append(networks, InspectInstanceNetwork{
			Network:   instanceNetwork,
			Adapter:   networkAdapter,
			Addresses: addresses,
		})
	}

	image, err := imageIdentifier(ctx, dbContext, instance.GetImageID())
	if err != nil {
		return InspectInstanceResult{}, err
	}

	kernel := ""

	microVMDetails, isMicroVM := instance.GetDetails().(*repositories.MicroVMDetails)
	if isMicroVM {
		kernel, err = imageIdentifier(ctx, dbContext, &microVMDetails.KernelImageID)
		if err != nil {
			return InspectInstanceResult{}, err
		}
	}

	return InspectInstanceResult{
		Instance: instance,
		Image:    image,
		Kernel:   kernel,
		Networks: networks,
	}, nil
}

func imageIdentifier(ctx context.Context, dbContext db.Context, imageID *uuid.UUID) (string, error) {
	if imageID == nil {
		return "", nil
	}

	image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithID(*imageID))
	if err != nil {
		return "", fmt.Errorf("getting image %s: %w", imageID, err)
	}

	if image.GetName() != nil {
		return *image.GetName(), nil
	}

	return image.GetSha256(), nil
}

type GetInstanceStatusQuery struct {
	Identifier string
}

type GetInstanceStatusResult struct {
	Instance *repositories.Instance
}

func HandleGetInstanceStatus(ctx context.Context, query GetInstanceStatusQuery) (GetInstanceStatusResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return GetInstanceStatusResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, scope, dbContext, query.Identifier)
	if err != nil {
		return GetInstanceStatusResult{}, err
	}

	return GetInstanceStatusResult{Instance: instance}, nil
}

type ListInstancesQuery struct{}

type ListInstancesResult struct {
	Instances []*repositories.Instance
}

func HandleListInstances(ctx context.Context, _ ListInstancesQuery) (ListInstancesResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListInstancesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instances, err := dbContext.Instances().List(ctx, repositories.NewInstanceFilter())
	if err != nil {
		return ListInstancesResult{}, fmt.Errorf("getting instances: %w", err)
	}

	return ListInstancesResult{Instances: instances}, nil
}
