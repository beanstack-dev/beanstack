package metadata

import (
	proto "beanstack/api/agent/metadata"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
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

	//TODO: somehow identify the instance
	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter())
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	return &proto.GetMetadataResponse{
		CloudInit: &types.CloudInitData{
			Meta:    instance.GetCloudInitMetaData(),
			Vendor:  instance.GetCloudInitVendorData(),
			User:    instance.GetCloudInitUserData(),
			Network: instance.GetCloudInitNetworkConfig(),
		},
	}, nil
}
