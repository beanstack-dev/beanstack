package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"errors"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type VipServiceServer struct {
	northboundconnect.UnimplementedVipServiceHandler
}

func NewVipServiceServer() *VipServiceServer {
	return &VipServiceServer{}
}

func (s *VipServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *VipServiceServer) CreateVip(ctx context.Context, req *connect.Request[northbound.CreateVipRequest]) (*connect.Response[northbound.CreateVipResponse], error) {
	result, err := mediatr.Send[commands.CreateVipResult](ctx, s.mediator(ctx), commands.CreateVipCommand{
		Name:    req.Msg.GetName(),
		Network: req.Msg.GetNetwork(),
		Address: req.Msg.GetAddress(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.CreateVipResponse{
		Id:      result.ID.String(),
		Address: result.Address,
	}), nil
}

func (s *VipServiceServer) AttachVip(ctx context.Context, req *connect.Request[northbound.AttachVipRequest]) (*connect.Response[northbound.AttachVipResponse], error) {
	result, err := mediatr.Send[commands.AttachVipResult](ctx, s.mediator(ctx), commands.AttachVipCommand{
		Identifier: req.Msg.GetIdentifier(),
		Network:    req.Msg.GetNetwork(),
		Instance:   req.Msg.GetInstance(),
		Take:       req.Msg.GetTake(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.AttachVipResponse{
		Taken: result.Taken,
	}), nil
}

func (s *VipServiceServer) DetachVip(ctx context.Context, req *connect.Request[northbound.DetachVipRequest]) (*connect.Response[northbound.DetachVipResponse], error) {
	_, err := mediatr.Send[commands.DetachVipResult](ctx, s.mediator(ctx), commands.DetachVipCommand{
		Identifier: req.Msg.GetIdentifier(),
		Instance:   req.Msg.GetInstance(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DetachVipResponse{}), nil
}

func (s *VipServiceServer) DeleteVip(ctx context.Context, req *connect.Request[northbound.DeleteVipRequest]) (*connect.Response[northbound.DeleteVipResponse], error) {
	_, err := mediatr.Send[commands.DeleteVipResult](ctx, s.mediator(ctx), commands.DeleteVipCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DeleteVipResponse{}), nil
}

func (s *VipServiceServer) ListVips(ctx context.Context, _ *connect.Request[northbound.ListVipsRequest], stream *connect.ServerStream[northbound.ListVipsResponse]) error {
	result, err := mediatr.Send[queries.ListVipsResult](ctx, s.mediator(ctx), queries.ListVipsQuery{})
	if err != nil {
		return err
	}

	for _, vip := range result.Vips {
		err = stream.Send(listVipsResponseOf(vip))
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("sending vip: %w", err)
		}
	}

	return nil
}

func (s *VipServiceServer) InspectVip(ctx context.Context, req *connect.Request[northbound.InspectVipRequest]) (*connect.Response[northbound.InspectVipResponse], error) {
	result, err := mediatr.Send[queries.InspectVipResult](ctx, s.mediator(ctx), queries.InspectVipQuery{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(inspectVipResponseOf(result.Vip)), nil
}

func listVipsResponseOf(vip queries.Vip) *northbound.ListVipsResponse {
	return &northbound.ListVipsResponse{
		Id:               vip.IPAddress.GetID().String(),
		Name:             vipNameOf(vip.IPAddress),
		NetworkId:        vipNetworkIDOf(vip.IPAddress),
		Address:          vip.IPAddress.GetAddress(),
		Status:           vipStatusOf(vip.IPAddress),
		StatusError:      vip.IPAddress.GetStatusError(),
		HolderInstanceId: vipHolderInstanceIDOf(vip),
	}
}

func inspectVipResponseOf(vip queries.Vip) *northbound.InspectVipResponse {
	return &northbound.InspectVipResponse{
		Id:               vip.IPAddress.GetID().String(),
		Name:             vipNameOf(vip.IPAddress),
		NetworkId:        vipNetworkIDOf(vip.IPAddress),
		Address:          vip.IPAddress.GetAddress(),
		Status:           vipStatusOf(vip.IPAddress),
		StatusError:      vip.IPAddress.GetStatusError(),
		HolderInstanceId: vipHolderInstanceIDOf(vip),
	}
}

func vipNameOf(vip *repositories.IPAddress) string {
	if vip.GetName() == nil {
		return ""
	}

	return *vip.GetName()
}

func vipNetworkIDOf(vip *repositories.IPAddress) string {
	if vip.GetNetworkID() == nil {
		return ""
	}

	return vip.GetNetworkID().String()
}

func vipHolderInstanceIDOf(vip queries.Vip) string {
	if vip.HolderInstanceID == nil {
		return ""
	}

	return vip.HolderInstanceID.String()
}

func vipStatusOf(vip *repositories.IPAddress) types.VipStatus {
	desired := vip.GetDesiredNetworkAdapterID()
	current := vip.GetNetworkAdapterID()

	if desired == nil && current == nil {
		return types.VipStatus_VIP_STATUS_READY
	}

	if desired != nil && current != nil && *desired == *current {
		return types.VipStatus_VIP_STATUS_READY
	}

	return types.VipStatus_VIP_STATUS_PENDING
}
