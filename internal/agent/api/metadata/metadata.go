package metadata

import (
	proto "beanstack/api/agent/metadata"
	"beanstack/api/agent/metadata/metadataconnect"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/queries"
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

//goland:noinspection GoNameStartsWithPackageName
type MetadataServiceServer struct {
	metadataconnect.UnimplementedMetadataServiceHandler
	mediator mediatr.Mediator
}

func NewMetadataServiceServer(mediator mediatr.Mediator) *MetadataServiceServer {
	return &MetadataServiceServer{mediator: mediator}
}

func (s *MetadataServiceServer) GetMetadata(ctx context.Context, req *connect.Request[proto.GetMetadataRequest]) (*connect.Response[proto.GetMetadataResponse], error) {
	result, err := mediatr.Send[queries.GetInstanceMetadataResult](ctx, s.mediator, queries.GetInstanceMetadataQuery{
		InterfaceIndex: req.Msg.GetInterfaceIndex(),
		SerialNumber:   req.Msg.GetSerialNumber(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.GetMetadataResponse{
		CloudInit: result.CloudInit,
	}), nil
}

func (s *MetadataServiceServer) ResolveInstance(ctx context.Context, req *connect.Request[proto.ResolveInstanceRequest]) (*connect.Response[proto.ResolveInstanceResponse], error) {
	result, err := mediatr.Send[queries.ResolveInstanceResult](ctx, s.mediator, queries.ResolveInstanceQuery{
		InterfaceIndex: req.Msg.GetInterfaceIndex(),
		SerialNumber:   req.Msg.GetSerialNumber(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.ResolveInstanceResponse{
		InstanceId: result.InstanceID.String(),
	}), nil
}

func (s *MetadataServiceServer) ClaimVip(ctx context.Context, req *connect.Request[proto.ClaimVipRequest]) (*connect.Response[proto.ClaimVipResponse], error) {
	result, err := mediatr.Send[commands.ClaimVipResult](ctx, s.mediator, commands.ClaimVipCommand{
		InterfaceIndex: req.Msg.GetInterfaceIndex(),
		SerialNumber:   req.Msg.GetSerialNumber(),
		Identifier:     req.Msg.GetIdentifier(),
	})
	if errors.Is(err, commands.ErrInstanceIdentityNotVerified) {
		return nil, connect.NewError(connect.CodePermissionDenied, commands.ErrInstanceIdentityNotVerified)
	}

	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.ClaimVipResponse{
		Taken:   result.Taken,
		Address: result.Address,
	}), nil
}
