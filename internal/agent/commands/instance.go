package commands

import (
	"beanstack/api/networkmanager"
	"beanstack/api/networkmanager/networkmanagerconnect"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"time"

	"github.com/The127/go-clock"
	"github.com/google/uuid"
)

type NetworkInfo struct {
	AdapterID            uuid.UUID
	AdapterConfigVersion uint64
	NetworkID            uuid.UUID
	MACAddress           string
	Details              repositories.NetworkDetails
	NATEnabled           bool
	Subnet               string
	FixedAddresses       []string
	FloatingAddresses    []string
	IPAMMode             repositories.IpamMode
	DNSMode              repositories.DNSMode
	DNSNameservers       []string
	ConfigVersion        uint64
}

type CloudInit struct {
	Meta    string
	Vendor  string
	User    string
	Network string
}

func resolveNetwork(ctx context.Context, dbContext db.Context, info NetworkInfo) (*repositories.Network, error) {
	network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithID(info.NetworkID))
	if err != nil {
		return nil, fmt.Errorf("getting network %s from database: %w", info.NetworkID, err)
	}

	if network != nil {
		if info.ConfigVersion < network.GetConfigVersion() {
			return network, nil
		}

		network.SetDNSMode(info.DNSMode)
		network.SetDNSNameservers(info.DNSNameservers)
		network.SetConfigVersion(info.ConfigVersion)
		dbContext.Networks().Update(network)

		return network, nil
	}

	network = repositories.NewNetwork(info.NetworkID, info.Details, info.NATEnabled, info.Subnet, info.IPAMMode, info.DNSMode, info.DNSNameservers, info.ConfigVersion)
	dbContext.Networks().Insert(network)

	return network, nil
}

func removeAdapters(ctx context.Context, dbContext db.Context, networkManager networkmanagerconnect.NetworkServiceClient, adapters []*repositories.NetworkAdapter, adapterType networkmanager.AdapterType) ([]uuid.UUID, error) {
	networkIDs := make([]uuid.UUID, 0, len(adapters))

	for _, adapter := range adapters {
		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return nil, fmt.Errorf("getting network of adapter %s: %w", adapter.GetAdapterKey(), err)
		}

		err = reconciler.RemoveNetworkAdapter(ctx, networkManager, network, adapter, adapterType)
		if err != nil {
			return nil, fmt.Errorf("calling network manager to remove adapter: %w", err)
		}

		networkIDs = append(networkIDs, adapter.GetNetworkID())
		dbContext.NetworkAdapters().Delete(adapter)
	}

	return networkIDs, nil
}

func instanceDeletedEvent(clk clock.Service, instanceID string) *types.Event {
	return &types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(clk.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: instanceID,
				Kind: &types.InstanceEvent_DeletedEvent{
					DeletedEvent: &types.InstanceDeletedEvent{},
				},
			},
		},
	}
}

func waitForSerialConsole(ctx context.Context, terminalService services.TerminalService, instanceID uuid.UUID, startTerminalServer func(ctx context.Context) error) (int, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	waitChannel := terminalService.WaitForTerminalReady(instanceID)

	err := startTerminalServer(ctx)
	if err != nil {
		return 0, err
	}

	select {
	case terminalResponse := <-waitChannel:
		return terminalResponse.Port, nil

	case <-ctx.Done():
		return 0, ctx.Err()

	case <-time.After(time.Second * 5):
		return 0, fmt.Errorf("starting terminal server timed out")
	}
}
