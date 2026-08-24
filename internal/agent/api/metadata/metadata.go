package metadata

import (
	proto "beanstack/api/agent/metadata"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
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

	instance, err := resolveInstance(ctx, dbContext, req.GetInterfaceIndex())
	if err != nil {
		return nil, err
	}

	if err := verifySerialNumber(req.GetSerialNumber(), instance); err != nil {
		return nil, err
	}

	if instance.cloudInit == nil {
		return nil, fmt.Errorf("instance %s has no cloud-init data", instance.id)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", instance.id))

	return &proto.GetMetadataResponse{
		CloudInit: instance.cloudInit,
	}, nil
}

func (s *MetadataServiceServer) ResolveInstance(ctx context.Context, req *proto.ResolveInstanceRequest) (*proto.ResolveInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := resolveInstance(ctx, dbContext, req.GetInterfaceIndex())
	if err != nil {
		return nil, err
	}

	if err := verifySerialNumber(req.GetSerialNumber(), instance); err != nil {
		return nil, err
	}

	return &proto.ResolveInstanceResponse{
		InstanceId: instance.id.String(),
	}, nil
}

func verifySerialNumber(presented string, instance *resolvedInstance) error {
	if presented == "" || presented != instance.serialNumber {
		return fmt.Errorf("instance identity verification failed")
	}

	return nil
}
