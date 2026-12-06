package metadata

import (
	proto "beanstack/api/agent/metadata"
	"beanstack/api/agent/metadata/metadataconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

//goland:noinspection GoNameStartsWithPackageName
type MetadataServiceServer struct {
	metadataconnect.UnimplementedMetadataServiceHandler
}

func NewMetadataServiceServer() *MetadataServiceServer {
	return &MetadataServiceServer{}
}

func (s *MetadataServiceServer) GetMetadata(ctx context.Context, req *connect.Request[proto.GetMetadataRequest]) (*connect.Response[proto.GetMetadataResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := resolveInstance(ctx, dbContext, req.Msg.GetInterfaceIndex())
	if err != nil {
		return nil, err
	}

	err = verifySerialNumber(req.Msg.GetSerialNumber(), instance)
	if err != nil {
		return nil, err
	}

	if instance.cloudInit == nil {
		return nil, fmt.Errorf("instance %s has no cloud-init data", instance.id)
	}

	return connect.NewResponse(&proto.GetMetadataResponse{
		CloudInit: instance.cloudInit,
	}), nil
}

func (s *MetadataServiceServer) ResolveInstance(ctx context.Context, req *connect.Request[proto.ResolveInstanceRequest]) (*connect.Response[proto.ResolveInstanceResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := resolveInstance(ctx, dbContext, req.Msg.GetInterfaceIndex())
	if err != nil {
		return nil, err
	}

	err = verifySerialNumber(req.Msg.GetSerialNumber(), instance)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.ResolveInstanceResponse{
		InstanceId: instance.id.String(),
	}), nil
}

func verifySerialNumber(presented string, instance *resolvedInstance) error {
	if presented == "" || presented != instance.serialNumber {
		return fmt.Errorf("instance identity verification failed")
	}

	return nil
}
