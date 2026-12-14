package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/pointer"
	"context"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type VolumeServiceServer struct {
	northboundconnect.UnimplementedVolumeServiceHandler
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func (s *VolumeServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *connect.Request[northbound.CreateVolumeRequest]) (*connect.Response[northbound.CreateVolumeResponse], error) {
	command, err := createVolumeCommandOf(req.Msg)
	if err != nil {
		return nil, err
	}

	result, err := mediatr.Send[commands.CreateVolumeResult](ctx, s.mediator(ctx), command)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.CreateVolumeResponse{
		Id: result.ID.String(),
	}), nil
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *connect.Request[northbound.DeleteVolumeRequest]) (*connect.Response[northbound.DeleteVolumeResponse], error) {
	_, err := mediatr.Send[commands.DeleteVolumeResult](ctx, s.mediator(ctx), commands.DeleteVolumeCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DeleteVolumeResponse{}), nil
}

func (s *VolumeServiceServer) AttachVolume(ctx context.Context, req *connect.Request[northbound.AttachVolumeRequest]) (*connect.Response[northbound.AttachVolumeResponse], error) {
	_, err := mediatr.Send[commands.AttachVolumeResult](ctx, s.mediator(ctx), commands.AttachVolumeCommand{
		Volume:      req.Msg.GetVolume(),
		Instance:    req.Msg.GetInstance(),
		Destination: req.Msg.GetDestination(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.AttachVolumeResponse{}), nil
}

func (s *VolumeServiceServer) DetachVolume(ctx context.Context, req *connect.Request[northbound.DetachVolumeRequest]) (*connect.Response[northbound.DetachVolumeResponse], error) {
	_, err := mediatr.Send[commands.DetachVolumeResult](ctx, s.mediator(ctx), commands.DetachVolumeCommand{
		Volume: req.Msg.GetVolume(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DetachVolumeResponse{}), nil
}

func (s *VolumeServiceServer) ListVolumes(ctx context.Context, _ *connect.Request[northbound.ListVolumesRequest], stream *connect.ServerStream[northbound.ListVolumesResponse]) error {
	result, err := mediatr.Send[queries.ListVolumesResult](ctx, s.mediator(ctx), queries.ListVolumesQuery{})
	if err != nil {
		return err
	}

	for _, volume := range result.Volumes {
		resp, err := listVolumesResponseOf(volume)
		if err != nil {
			return err
		}

		err = stream.Send(resp)
		if err != nil {
			return fmt.Errorf("sending volume: %w", err)
		}
	}

	return nil
}

func (s *VolumeServiceServer) InspectVolume(ctx context.Context, req *connect.Request[northbound.InspectVolumeRequest]) (*connect.Response[northbound.InspectVolumeResponse], error) {
	result, err := mediatr.Send[queries.InspectVolumeResult](ctx, s.mediator(ctx), queries.InspectVolumeQuery{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	resp, err := inspectVolumeResponseOf(result.Volume)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(resp), nil
}

func createVolumeCommandOf(req *northbound.CreateVolumeRequest) (commands.CreateVolumeCommand, error) {
	id, name, err := ParseIDAndName(req.GetId(), req.GetName())
	if err != nil {
		return commands.CreateVolumeCommand{}, fmt.Errorf("parsing id and name: %w", err)
	}

	content, err := volumeContentOf(req.GetContent())
	if err != nil {
		return commands.CreateVolumeCommand{}, err
	}

	serial := req.GetSerial()
	if serial == "" {
		serial = deriveVolumeSerial(id)
	}

	return commands.CreateVolumeCommand{
		ID:        id,
		Name:      name,
		Serial:    serial,
		Pool:      req.GetPool(),
		Node:      req.GetNode(),
		SizeBytes: req.GetSizeBytes(),
		Content:   content,
	}, nil
}

func deriveVolumeSerial(id uuid.UUID) string {
	return strings.ReplaceAll(id.String(), "-", "")[:20]
}

func listVolumesResponseOf(volume queries.Volume) (*northbound.ListVolumesResponse, error) {
	content, err := volumeContentProtoOf(volume.Volume.GetContent())
	if err != nil {
		return nil, err
	}

	status, err := volumeStatusProtoOf(volume.Volume.GetStatus())
	if err != nil {
		return nil, err
	}

	return &northbound.ListVolumesResponse{
		Id:               volume.Volume.GetID().String(),
		Name:             volume.Volume.GetName(),
		Pool:             volume.Pool.GetName(),
		SizeBytes:        volume.Volume.GetSizeBytes(),
		Content:          content,
		Status:           status,
		StatusError:      volume.Volume.GetStatusError(),
		AttachedInstance: volume.AttachedInstanceName,
	}, nil
}

func inspectVolumeResponseOf(volume queries.Volume) (*northbound.InspectVolumeResponse, error) {
	content, err := volumeContentProtoOf(volume.Volume.GetContent())
	if err != nil {
		return nil, err
	}

	status, err := volumeStatusProtoOf(volume.Volume.GetStatus())
	if err != nil {
		return nil, err
	}

	resp := &northbound.InspectVolumeResponse{
		Id:               volume.Volume.GetID().String(),
		Name:             volume.Volume.GetName(),
		Serial:           volume.Volume.GetSerial(),
		PoolId:           volume.Pool.GetID().String(),
		Pool:             volume.Pool.GetName(),
		SizeBytes:        volume.Volume.GetSizeBytes(),
		Content:          content,
		Status:           status,
		StatusError:      volume.Volume.GetStatusError(),
		AttachedInstance: volume.AttachedInstanceName,
		Destination:      volume.Volume.GetDestination(),
	}

	if volume.Volume.GetNodeID() != nil {
		resp.NodeId = pointer.To(volume.Volume.GetNodeID().String())
	}

	if volume.Volume.GetAttachedInstanceID() != nil {
		resp.AttachedInstanceId = pointer.To(volume.Volume.GetAttachedInstanceID().String())
	}

	return resp, nil
}

func volumeContentOf(content types.VolumeContent) (repositories.VolumeContent, error) {
	switch content {
	case types.VolumeContent_VOLUME_CONTENT_BLOCK:
		return repositories.VolumeContentBlock, nil

	case types.VolumeContent_VOLUME_CONTENT_FILESYSTEM:
		return repositories.VolumeContentFilesystem, nil

	default:
		return "", fmt.Errorf("unknown volume content: %s", content)
	}
}

func volumeContentProtoOf(content repositories.VolumeContent) (types.VolumeContent, error) {
	switch content {
	case repositories.VolumeContentBlock:
		return types.VolumeContent_VOLUME_CONTENT_BLOCK, nil

	case repositories.VolumeContentFilesystem:
		return types.VolumeContent_VOLUME_CONTENT_FILESYSTEM, nil

	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

func volumeStatusProtoOf(status repositories.VolumeStatus) (types.VolumeStatus, error) {
	switch status {
	case repositories.VolumeStatusPending:
		return types.VolumeStatus_VOLUME_STATUS_PENDING, nil

	case repositories.VolumeStatusReady:
		return types.VolumeStatus_VOLUME_STATUS_READY, nil

	case repositories.VolumeStatusDeleting:
		return types.VolumeStatus_VOLUME_STATUS_DELETING, nil

	default:
		return 0, fmt.Errorf("unknown volume status: %s", status)
	}
}
