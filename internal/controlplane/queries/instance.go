package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

type InspectInstanceNetwork struct {
	Network   *models.Network
	Adapter   *models.NetworkAdapter
	Addresses []string
}

type InspectInstanceQuery struct {
	Identifier string
}

type InspectInstanceResult struct {
	Instance *models.Instance
	Image    string
	Kernel   string
	Networks []InspectInstanceNetwork
	Volumes  []*models.Volume
}

type InspectInstanceHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewInspectInstanceHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *InspectInstanceHandler {
	return &InspectInstanceHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *InspectInstanceHandler) Handle(ctx context.Context, query InspectInstanceQuery) (InspectInstanceResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, query.Identifier)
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

	networksByID := make(map[uuid.UUID]*models.Network, len(instanceNetworks))
	for _, instanceNetwork := range instanceNetworks {
		networksByID[instanceNetwork.GetID()] = instanceNetwork
	}

	networks := make([]InspectInstanceNetwork, 0, len(instanceNetworks))

	for _, networkID := range instance.GetNetworkOrder() {
		instanceNetwork, ok := networksByID[networkID]
		if !ok {
			return InspectInstanceResult{}, fmt.Errorf("network %s from the instance's network order not found", networkID)
		}

		var networkAdapter *models.NetworkAdapter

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

	microVMDetails, isMicroVM := instance.GetDetails().(*models.MicroVMDetails)
	if isMicroVM {
		kernel, err = imageIdentifier(ctx, dbContext, &microVMDetails.KernelImageID)
		if err != nil {
			return InspectInstanceResult{}, err
		}
	}

	volumes, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter().WithAttachedInstanceID(instance.GetID()))
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("getting attached volumes: %w", err)
	}

	return InspectInstanceResult{
		Instance: instance,
		Image:    image,
		Kernel:   kernel,
		Networks: networks,
		Volumes:  volumes,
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
	Instance *models.Instance
}

type GetInstanceStatusHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewGetInstanceStatusHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *GetInstanceStatusHandler {
	return &GetInstanceStatusHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *GetInstanceStatusHandler) Handle(ctx context.Context, query GetInstanceStatusQuery) (GetInstanceStatusResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return GetInstanceStatusResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, query.Identifier)
	if err != nil {
		return GetInstanceStatusResult{}, err
	}

	return GetInstanceStatusResult{Instance: instance}, nil
}

type ListInstancesQuery struct{}

type ListInstancesResult struct {
	Instances []*models.Instance
}

type ListInstancesHandler struct {
	dbFactory db.Factory
}

func NewListInstancesHandler(dbFactory db.Factory) *ListInstancesHandler {
	return &ListInstancesHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListInstancesHandler) Handle(ctx context.Context, _ ListInstancesQuery) (ListInstancesResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ListInstancesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instances, err := dbContext.Instances().List(ctx, repositories.NewInstanceFilter())
	if err != nil {
		return ListInstancesResult{}, fmt.Errorf("getting instances: %w", err)
	}

	return ListInstancesResult{Instances: instances}, nil
}

type ResolveInstanceNameQuery struct {
	RequestingInstanceID uuid.UUID
	InstanceName         string
	NetworkName          string
}

type ResolvedInstanceAddress struct {
	Address     string
	NetworkName string
}

type ResolveInstanceNameResult struct {
	Addresses []ResolvedInstanceAddress
}

type ResolveInstanceNameHandler struct {
	dbFactory db.Factory
}

func NewResolveInstanceNameHandler(dbFactory db.Factory) *ResolveInstanceNameHandler {
	return &ResolveInstanceNameHandler{
		dbFactory: dbFactory,
	}
}

func (h *ResolveInstanceNameHandler) Handle(ctx context.Context, query ResolveInstanceNameQuery) (ResolveInstanceNameResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ResolveInstanceNameResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", query.RequestingInstanceID))

	requesterAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(query.RequestingInstanceID))
	if err != nil {
		return ResolveInstanceNameResult{}, fmt.Errorf("getting adapters of requesting instance: %w", err)
	}

	requesterNetworks := make(map[uuid.UUID]bool, len(requesterAdapters))
	for _, adapter := range requesterAdapters {
		requesterNetworks[adapter.GetNetworkID()] = true
	}

	var restrictTo *uuid.UUID

	if query.NetworkName != "" {
		network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithName(query.NetworkName))
		if err != nil {
			return ResolveInstanceNameResult{}, fmt.Errorf("getting network %q: %w", query.NetworkName, err)
		}

		if network == nil || !requesterNetworks[network.GetID()] {
			return ResolveInstanceNameResult{}, models.ErrRequestingInstanceNotOnNetwork
		}

		id := network.GetID()
		restrictTo = &id
	}

	target, err := dbContext.Instances().FirstOrNil(ctx, repositories.NewInstanceFilter().WithName(query.InstanceName))
	if err != nil {
		return ResolveInstanceNameResult{}, fmt.Errorf("getting instance %q: %w", query.InstanceName, err)
	}

	networkNames := make(map[uuid.UUID]string)

	resolved := []ResolvedInstanceAddress{}
	matched := 0

	appendAdapter := func(adapter *models.NetworkAdapter) error {
		matched++

		name, ok := networkNames[adapter.GetNetworkID()]
		if !ok {
			network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
			if err != nil {
				return fmt.Errorf("getting network %s: %w", adapter.GetNetworkID(), err)
			}

			name = network.GetName()
			networkNames[adapter.GetNetworkID()] = name
		}

		addresses, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithNetworkAdapterID(adapter.GetID()))
		if err != nil {
			return fmt.Errorf("getting addresses of adapter %s: %w", adapter.GetID(), err)
		}

		for _, address := range addresses {
			resolved = append(resolved, ResolvedInstanceAddress{
				Address:     address.GetAddress(),
				NetworkName: name,
			})
		}

		return nil
	}

	if target != nil {
		targetAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(target.GetID()))
		if err != nil {
			return ResolveInstanceNameResult{}, fmt.Errorf("getting adapters of instance %q: %w", query.InstanceName, err)
		}

		for _, adapter := range targetAdapters {
			if !requesterNetworks[adapter.GetNetworkID()] {
				continue
			}

			if restrictTo != nil && *restrictTo != adapter.GetNetworkID() {
				continue
			}

			err = appendAdapter(adapter)
			if err != nil {
				return ResolveInstanceNameResult{}, err
			}
		}
	}

	searchNetworks := make([]uuid.UUID, 0, len(requesterNetworks))
	if restrictTo != nil {
		searchNetworks = append(searchNetworks, *restrictTo)
	} else {
		for networkID := range requesterNetworks {
			searchNetworks = append(searchNetworks, networkID)
		}
	}

	if len(searchNetworks) > 0 {
		candidates, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithNetworkIDs(searchNetworks))
		if err != nil {
			return ResolveInstanceNameResult{}, fmt.Errorf("getting adapters on the requester's networks: %w", err)
		}

		for _, adapter := range candidates {
			if !slices.Contains(adapter.GetAliases(), query.InstanceName) {
				continue
			}

			if target != nil && adapter.GetInstanceID() == target.GetID() {
				continue
			}

			err = appendAdapter(adapter)
			if err != nil {
				return ResolveInstanceNameResult{}, err
			}
		}
	}

	if matched == 0 {
		return ResolveInstanceNameResult{}, models.ErrInstanceNameNotResolved
	}

	return ResolveInstanceNameResult{Addresses: resolved}, nil
}
