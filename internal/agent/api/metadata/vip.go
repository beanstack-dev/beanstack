package metadata

import (
	proto "beanstack/api/agent/metadata"
	"beanstack/api/controlplane/southbound"
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
)

func (s *MetadataServiceServer) ClaimVip(ctx context.Context, req *connect.Request[proto.ClaimVipRequest]) (*connect.Response[proto.ClaimVipResponse], error) {
	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := resolveInstance(ctx, dbContext, req.Msg.GetInterfaceIndex())
	if err != nil {
		logging.FromContext(ctx).Infof("refusing claim on interface %d: %s", req.Msg.GetInterfaceIndex(), err)
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("instance identity verification failed"))
	}

	err = verifySerialNumber(req.Msg.GetSerialNumber(), instance)
	if err != nil {
		logging.FromContext(ctx).Infof("refusing claim by instance %s: %s", instance.id, err)
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("instance identity verification failed"))
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instance.id, "vip", req.Msg.GetIdentifier()))

	conn, err := network.NewConnectConn(s.nodeConfig.ControlPlaneAddress, s.tlsConfigProvider.ClientConfig(""))
	if err != nil {
		return nil, fmt.Errorf("creating control plane client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := southboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	claimed, err := client.ClaimVip(ctx, connect.NewRequest(&southbound.ClaimVipRequest{
		RequestingInstanceId: instance.id.String(),
		Identifier:           req.Msg.GetIdentifier(),
	}))
	if err != nil {
		logging.FromContext(ctx).Infof("claiming vip via control plane: %s", err)
		return nil, err
	}

	return connect.NewResponse(&proto.ClaimVipResponse{
		Taken:   claimed.Msg.GetTaken(),
		Address: claimed.Msg.GetAddress(),
	}), nil
}
