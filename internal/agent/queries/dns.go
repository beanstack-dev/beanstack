package queries

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/vishvananda/netlink"
)

type ResolveInstanceNameQuery struct {
	InterfaceIndex uint32
	InstanceName   string
	NetworkName    string
}

type ResolvedName struct {
	Address     string
	NetworkName string
}

type ResolveInstanceNameResult struct {
	Names []ResolvedName
}

type ResolveInstanceNameHandler struct {
	dbFactory         db.Factory
	nodeConfig        node.Config
	tlsConfigProvider tlsConfig.Provider
}

func NewResolveInstanceNameHandler(dbFactory db.Factory, nodeConfig node.Config, tlsConfigProvider tlsConfig.Provider) *ResolveInstanceNameHandler {
	return &ResolveInstanceNameHandler{
		dbFactory:         dbFactory,
		nodeConfig:        nodeConfig,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (h *ResolveInstanceNameHandler) Handle(ctx context.Context, query ResolveInstanceNameQuery) (ResolveInstanceNameResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ResolveInstanceNameResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instanceID, err := resolveRequestingInstance(ctx, dbContext, query.InterfaceIndex)
	if err != nil {
		return ResolveInstanceNameResult{}, err
	}

	conn, err := network.NewConnectConn(h.nodeConfig.ControlPlaneAddress, h.tlsConfigProvider.ClientConfig(""))
	if err != nil {
		return ResolveInstanceNameResult{}, fmt.Errorf("creating control plane client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := southboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resolved, err := client.ResolveInstanceName(ctx, connect.NewRequest(&southbound.ResolveInstanceNameRequest{
		RequestingInstanceId: instanceID.String(),
		InstanceName:         query.InstanceName,
		NetworkName:          query.NetworkName,
	}))
	if err != nil {
		return ResolveInstanceNameResult{}, fmt.Errorf("resolving name via control plane: %w", err)
	}

	names := make([]ResolvedName, 0, len(resolved.Msg.GetAddresses()))
	for _, address := range resolved.Msg.GetAddresses() {
		names = append(names, ResolvedName{
			Address:     address.GetAddress(),
			NetworkName: address.GetNetworkName(),
		})
	}

	return ResolveInstanceNameResult{Names: names}, nil
}

func resolveRequestingInstance(ctx context.Context, dbContext db.Context, interfaceIndex uint32) (*uuid.UUID, error) {
	iface, err := netlink.LinkByIndex(int(interfaceIndex))
	if err != nil {
		return nil, fmt.Errorf("querying network interface: %w", err)
	}

	adapterKey, ok := netdev.KeyFromName(iface.Attrs().Name)
	if !ok {
		return nil, fmt.Errorf("interface %q is not a beanstack instance device", iface.Attrs().Name)
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithAdapterKey(adapterKey))
	if err != nil {
		return nil, fmt.Errorf("getting network adapter: %w", err)
	}

	switch {
	case adapter.GetVMID() != nil:
		return adapter.GetVMID(), nil

	case adapter.GetMicroVMID() != nil:
		return adapter.GetMicroVMID(), nil

	case adapter.GetContainerID() != nil:
		return adapter.GetContainerID(), nil

	default:
		return nil, fmt.Errorf("adapter %s belongs to no instance", adapter.GetAdapterKey())
	}
}
