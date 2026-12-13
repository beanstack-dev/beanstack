package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type VolumeServiceServer struct {
	northboundconnect.UnimplementedVolumeServiceHandler
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *connect.Request[northbound.CreateVolumeRequest]) (*connect.Response[northbound.CreateVolumeResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	id, name, err := ParseIDAndName(req.Msg.GetId(), req.Msg.GetName())
	if err != nil {
		return nil, fmt.Errorf("parsing id and name: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", id))

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	poolID, err := identifierCache.PoolID(ctx, req.Msg.GetPool())
	if err != nil {
		return nil, fmt.Errorf("getting pool id: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, poolID)
	if err != nil {
		return nil, fmt.Errorf("pool not found: %w", err)
	}

	if pool.GetStatus() != repositories.PoolStatusReady {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("pool %q is not ready", pool.GetName()))
	}

	content, err := volumeContentOf(req.Msg.GetContent())
	if err != nil {
		return nil, err
	}

	nodeID, err := resolveVolumeNode(ctx, dbContext, identifierCache, pool, req.Msg.GetNode())
	if err != nil {
		return nil, err
	}

	serial := req.Msg.GetSerial()
	if serial == "" {
		serial = deriveVolumeSerial(id)
	}

	volume := repositories.NewVolume(
		id,
		name,
		serial,
		pool.GetID(),
		nodeID, req.Msg.
			GetSizeBytes(), content,
	)
	dbContext.Volumes().Insert(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVolume(ctx, volume.GetID())

	return connect.NewResponse(&northbound.CreateVolumeResponse{
		Id: volume.GetID().String(),
	}), nil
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

func resolveVolumeNode(
	ctx context.Context,
	dbContext db.Context,
	identifierCache services.IdentifierLookup,
	pool *repositories.Pool,
	nodeIdentifier string,
) (*uuid.UUID, error) {
	switch pool.GetScope() {
	case repositories.PoolScopeDistributed:
		if nodeIdentifier != "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("a node is only valid for volumes in node-local pools, pool %q is distributed", pool.GetName()))
		}

		return nil, nil

	case repositories.PoolScopeNodeLocal:
		if nodeIdentifier != "" {
			nodeID, err := identifierCache.NodeID(ctx, nodeIdentifier)
			if err != nil {
				return nil, fmt.Errorf("getting node id: %w", err)
			}

			return pointer.To(nodeID), nil
		}

		nodes, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
		if err != nil {
			return nil, fmt.Errorf("listing nodes: %w", err)
		}

		switch len(nodes) {
		case 0:
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has no node to place a node-local volume on"))

		case 1:
			return pointer.To(nodes[0].GetID()), nil

		default:
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has more than one node, a volume in a node-local pool needs a node"))
		}

	default:
		return nil, fmt.Errorf("unknown pool scope: %s", pool.GetScope())
	}
}

func deriveVolumeSerial(id uuid.UUID) string {
	return strings.ReplaceAll(id.String(), "-", "")[:20]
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

func buildVMVolumeInfos(ctx context.Context, dbContext db.Context, instanceID uuid.UUID) ([]*types.VmVolumeInfo, error) {
	volumes, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter().WithAttachedInstanceID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("listing attached volumes: %w", err)
	}

	volumeInfos := make([]*types.VmVolumeInfo, 0, len(volumes))
	for _, volume := range volumes {
		content, err := volumeContentProtoOf(volume.GetContent())
		if err != nil {
			return nil, err
		}

		pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
		if err != nil {
			return nil, fmt.Errorf("getting pool of volume %s: %w", volume.GetID(), err)
		}

		volumeInfo := &types.VmVolumeInfo{
			VolumeId:    volume.GetID().String(),
			PoolId:      pool.GetID().String(),
			Serial:      volume.GetSerial(),
			Content:     content,
			Destination: pointer.DerefOrZero(volume.GetDestination()),
		}

		switch pool.GetDriver() {
		case repositories.PoolDriverLocal:
			volumeInfo.Driver = &types.VmVolumeInfo_Local{Local: &types.LocalVolumeDriver{}}

		case repositories.PoolDriverCeph:
			return nil, connect.NewError(connect.CodeUnimplemented, errors.New("the ceph volume driver is not implemented yet"))

		default:
			return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
		}

		volumeInfos = append(volumeInfos, volumeInfo)
	}

	return volumeInfos, nil
}

func (s *VolumeServiceServer) AttachVolume(ctx context.Context, req *connect.Request[northbound.AttachVolumeRequest]) (*connect.Response[northbound.AttachVolumeResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	volumeID, err := identifierCache.VolumeID(ctx, req.Msg.GetVolume())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.GetInstance())
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID).With("instance_id", instanceID))

	volume, err := dbContext.Volumes().Find(ctx, volumeID)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetStatus() != repositories.VolumeStatusReady {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("volume %q is not ready", volume.GetName()))
	}

	if volume.GetAttachedInstanceID() != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("volume %q is already attached", volume.GetName()))
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	if instance.GetDesiredState() != repositories.InstanceStateStopped {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("volumes can only be attached while the instance's desired state is stopped"))
	}

	err = checkAttachCompatibility(ctx, dbContext, volume, instance, req.Msg.GetDestination())
	if err != nil {
		return nil, err
	}

	volume.SetAttachedInstanceID(pointer.To(instanceID))

	if req.Msg.GetDestination() != "" {
		volume.SetDestination(pointer.To(req.Msg.GetDestination()))
	}

	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&northbound.AttachVolumeResponse{}), nil
}

func checkAttachCompatibility(
	ctx context.Context,
	dbContext db.Context,
	volume *repositories.Volume,
	instance *repositories.Instance,
	destination string,
) error {
	switch volume.GetContent() {
	case repositories.VolumeContentBlock:
		if instance.GetKind() == repositories.InstanceKindContainer {
			return fmt.Errorf("a block volume cannot be attached to a container, use a filesystem volume")
		}

		if destination != "" {
			return fmt.Errorf("a destination is only valid for filesystem volumes attached to containers")
		}

	case repositories.VolumeContentFilesystem:
		if instance.GetKind() != repositories.InstanceKindContainer {
			return fmt.Errorf("a filesystem volume can only be attached to a container, use a block volume")
		}

		if destination == "" {
			return fmt.Errorf("a destination is required when attaching a filesystem volume to a container")
		}

	default:
		return fmt.Errorf("unknown volume content: %s", volume.GetContent())
	}

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
	if err != nil {
		return fmt.Errorf("getting pool: %w", err)
	}

	switch pool.GetScope() {
	case repositories.PoolScopeDistributed:
		return nil

	case repositories.PoolScopeNodeLocal:
		if volume.GetNodeID() == nil {
			return fmt.Errorf("volume %q is in a nodelocal pool but has no node", volume.GetName())
		}

		if *volume.GetNodeID() != instance.GetNodeID() {
			return fmt.Errorf("volume %q lives on a different node than the instance", volume.GetName())
		}

		return nil

	default:
		return fmt.Errorf("unknown pool scope: %s", pool.GetScope())
	}
}

func (s *VolumeServiceServer) DetachVolume(ctx context.Context, req *connect.Request[northbound.DetachVolumeRequest]) (*connect.Response[northbound.DetachVolumeResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	volumeID, err := identifierCache.VolumeID(ctx, req.Msg.GetVolume())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID))

	volume, err := dbContext.Volumes().Find(ctx, volumeID)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetAttachedInstanceID() == nil {
		return connect.NewResponse(&northbound.DetachVolumeResponse{}), nil
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(*volume.GetAttachedInstanceID()))
	if err != nil {
		return nil, fmt.Errorf("getting attached instance: %w", err)
	}

	if instance.GetDesiredState() != repositories.InstanceStateStopped {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("volumes can only be detached while the instance's desired state is stopped"))
	}

	volume.SetAttachedInstanceID(nil)
	volume.SetDestination(nil)
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&northbound.DetachVolumeResponse{}), nil
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *connect.Request[northbound.DeleteVolumeRequest]) (*connect.Response[northbound.DeleteVolumeResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.VolumeID(ctx, req.Msg.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", id))

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetAttachedInstanceID() != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("volume %q is attached, detach it first", volume.GetName()))
	}

	volume.SetStatus(repositories.VolumeStatusDeleting)
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVolume(ctx, volume.GetID())

	return connect.NewResponse(&northbound.DeleteVolumeResponse{}), nil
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

func attachedInstanceName(ctx context.Context, dbContext db.Context, volume *repositories.Volume) (*string, error) {
	if volume.GetAttachedInstanceID() == nil {
		return nil, nil
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(*volume.GetAttachedInstanceID()))
	if err != nil {
		return nil, fmt.Errorf("getting attached instance of volume %s: %w", volume.GetID(), err)
	}

	return pointer.To(instance.GetName()), nil
}

func (s *VolumeServiceServer) ListVolumes(ctx context.Context, _ *connect.Request[northbound.ListVolumesRequest], stream *connect.ServerStream[northbound.ListVolumesResponse]) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	volumes, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter())
	if err != nil {
		return fmt.Errorf("getting volumes: %w", err)
	}

	pools, err := dbContext.Pools().List(ctx, repositories.NewPoolFilter())
	if err != nil {
		return fmt.Errorf("getting pools: %w", err)
	}

	poolNames := make(map[uuid.UUID]string, len(pools))
	for _, pool := range pools {
		poolNames[pool.GetID()] = pool.GetName()
	}

	for _, volume := range volumes {
		content, err := volumeContentProtoOf(volume.GetContent())
		if err != nil {
			return err
		}

		status, err := volumeStatusProtoOf(volume.GetStatus())
		if err != nil {
			return err
		}

		poolName, ok := poolNames[volume.GetPoolID()]
		if !ok {
			return fmt.Errorf("pool %s of volume %s not found", volume.GetPoolID(), volume.GetID())
		}

		instanceName, err := attachedInstanceName(ctx, dbContext, volume)
		if err != nil {
			return err
		}

		resp := &northbound.ListVolumesResponse{
			Id:               volume.GetID().String(),
			Name:             volume.GetName(),
			Pool:             poolName,
			SizeBytes:        volume.GetSizeBytes(),
			Content:          content,
			Status:           status,
			StatusError:      volume.GetStatusError(),
			AttachedInstance: instanceName,
		}

		err = stream.Send(resp)
		if err != nil {
			return fmt.Errorf("sending volume: %w", err)
		}
	}

	return nil
}

func (s *VolumeServiceServer) InspectVolume(ctx context.Context, req *connect.Request[northbound.InspectVolumeRequest]) (*connect.Response[northbound.InspectVolumeResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.VolumeID(ctx, req.Msg.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
	if err != nil {
		return nil, fmt.Errorf("getting pool of volume %s: %w", volume.GetID(), err)
	}

	content, err := volumeContentProtoOf(volume.GetContent())
	if err != nil {
		return nil, err
	}

	status, err := volumeStatusProtoOf(volume.GetStatus())
	if err != nil {
		return nil, err
	}

	instanceName, err := attachedInstanceName(ctx, dbContext, volume)
	if err != nil {
		return nil, err
	}

	resp := &northbound.InspectVolumeResponse{
		Id:               volume.GetID().String(),
		Name:             volume.GetName(),
		Serial:           volume.GetSerial(),
		PoolId:           pool.GetID().String(),
		Pool:             pool.GetName(),
		SizeBytes:        volume.GetSizeBytes(),
		Content:          content,
		Status:           status,
		StatusError:      volume.GetStatusError(),
		AttachedInstance: instanceName,
		Destination:      volume.GetDestination(),
	}

	if volume.GetNodeID() != nil {
		resp.NodeId = pointer.To(volume.GetNodeID().String())
	}

	if volume.GetAttachedInstanceID() != nil {
		resp.AttachedInstanceId = pointer.To(volume.GetAttachedInstanceID().String())
	}

	return connect.NewResponse(resp), nil
}
