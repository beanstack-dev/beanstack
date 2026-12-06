package metadata

import (
	proto "beanstack/api/agent/metadata"
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

func (s *MetadataServiceServer) ClaimVip(ctx context.Context, req *connect.Request[proto.ClaimVipRequest]) (*connect.Response[proto.ClaimVipResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := resolveInstance(ctx, dbContext, req.Msg.GetInterfaceIndex())
	if err != nil {
		logging.FromContext(ctx).Infof("refusing claim on interface %d: %s", req.Msg.GetInterfaceIndex(), err)
		return nil, status.Error(codes.PermissionDenied, "instance identity verification failed")
	}

	err = verifySerialNumber(req.Msg.GetSerialNumber(), instance)
	if err != nil {
		logging.FromContext(ctx).Infof("refusing claim by instance %s: %s", instance.id, err)
		return nil, status.Error(codes.PermissionDenied, "instance identity verification failed")
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instance.id, "vip", req.Msg.GetIdentifier()))

	nodeConfig := ioc.GetDependency[node.Config](scope)
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	target, err := network.DialTargetForURL(nodeConfig.ControlPlaneAddress)
	if err != nil {
		return nil, fmt.Errorf("parsing control plane address: %w", err)
	}

	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(""))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating control plane grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := southbound.NewInstanceServiceClient(conn)

	claimed, err := client.ClaimVip(ctx, &southbound.ClaimVipRequest{
		RequestingInstanceId: instance.id.String(),
		Identifier:           req.Msg.GetIdentifier(),
	})
	if err != nil {
		logging.FromContext(ctx).Infof("claiming vip via control plane: %s", err)
		return nil, err
	}

	return connect.NewResponse(&proto.ClaimVipResponse{
		Taken:   claimed.GetTaken(),
		Address: claimed.GetAddress(),
	}), nil
}
