package metadata

import (
	proto "beanstack/api/agent/metadata"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/vishvananda/netlink"
)

//goland:noinspection GoNameStartsWithPackageName
type MetadataServiceServer struct {
	proto.UnimplementedMetadataServiceServer
}

func NewMetadataServiceServer() *MetadataServiceServer {
	return &MetadataServiceServer{}
}

func (s *MetadataServiceServer) GetMetadata(ctx context.Context, req *proto.GetMetadataRequest) (*proto.GetMetadataResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	iface, err := netlink.LinkByIndex(int(req.GetInterfaceIndex()))
	if err != nil {
		return nil, fmt.Errorf("querying network interface: %w", err)
	}

	ifaceName := iface.Attrs().Name

	networkAdapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithAdapterName(ifaceName))
	if err != nil {
		return nil, fmt.Errorf("getting ")
	}

	vm, err := dbContext.Vms().First(ctx, repositories.NewVmFilter().WithId(*networkAdapter.GetVmId()))
	if err != nil {
		return nil, fmt.Errorf("getting vm: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vm.GetId()))

	return &proto.GetMetadataResponse{
		CloudInit: &types.CloudInitData{
			Meta:    vm.GetCloudInitMetaData(),
			Vendor:  vm.GetCloudInitVendorData(),
			User:    vm.GetCloudInitUserData(),
			Network: vm.GetCloudInitNetworkConfig(),
		},
	}, nil
}
