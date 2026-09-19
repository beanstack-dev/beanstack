package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"fmt"
	"strings"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type VolumeServiceServer struct {
	northbound.UnimplementedVolumeServiceServer
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *northbound.CreateVolumeRequest) (*northbound.CreateVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	id, name, err := ParseIdAndName(req.GetId(), req.GetName())
	if err != nil {
		return nil, fmt.Errorf("parsing id and name: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", id))

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	poolId, err := identifierCache.PoolId(ctx, req.GetPool())
	if err != nil {
		return nil, fmt.Errorf("getting pool id: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, poolId)
	if err != nil {
		return nil, fmt.Errorf("pool not found: %w", err)
	}

	if pool.GetStatus() != repositories.PoolStatusReady {
		return nil, fmt.Errorf("pool %q is not ready (status: %s)", pool.GetName(), pool.GetStatus())
	}

	content, err := volumeContentOf(req.GetContent())
	if err != nil {
		return nil, err
	}

	nodeId, err := resolveVolumeNode(ctx, dbContext, identifierCache, pool, req.GetNode())
	if err != nil {
		return nil, err
	}

	serial := req.GetSerial()
	if serial == "" {
		serial = deriveVolumeSerial(id)
	}

	volume := repositories.NewVolume(
		id,
		name,
		serial,
		pool.GetId(),
		nodeId,
		req.GetSizeBytes(),
		content,
	)
	dbContext.Volumes().Insert(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVolume(volume.GetId())

	return &northbound.CreateVolumeResponse{
		Id: volume.GetId().String(),
	}, nil
}

func volumeContentOf(content types.VolumeContent) (repositories.VolumeContent, error) {
	switch content {
	case types.VolumeContent_VolumeContentBlock:
		return repositories.VolumeContentBlock, nil

	case types.VolumeContent_VolumeContentFilesystem:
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
			return nil, fmt.Errorf("a node is only valid for nodelocal pools, pool %q is distributed", pool.GetName())
		}

		return nil, nil

	case repositories.PoolScopeNodeLocal:
		if nodeIdentifier != "" {
			nodeId, err := identifierCache.NodeId(ctx, nodeIdentifier)
			if err != nil {
				return nil, fmt.Errorf("getting node id: %w", err)
			}

			node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(nodeId))
			if err != nil {
				return nil, fmt.Errorf("getting node: %w", err)
			}

			return pointer.To(node.GetId()), nil
		}

		nodes, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
		if err != nil {
			return nil, fmt.Errorf("listing nodes: %w", err)
		}

		if len(nodes) != 1 {
			return nil, fmt.Errorf("a node is required for volumes in nodelocal pools when the cluster has more than one node")
		}

		return pointer.To(nodes[0].GetId()), nil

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
		return types.VolumeContent_VolumeContentBlock, nil

	case repositories.VolumeContentFilesystem:
		return types.VolumeContent_VolumeContentFilesystem, nil

	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

func buildVmVolumeInfos(ctx context.Context, dbContext db.Context, instanceId uuid.UUID) ([]*types.VmVolumeInfo, error) {
	volumes, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter().WithAttachedInstanceId(instanceId))
	if err != nil {
		return nil, fmt.Errorf("listing attached volumes: %w", err)
	}

	volumeInfos := make([]*types.VmVolumeInfo, 0, len(volumes))
	for _, volume := range volumes {
		content, err := volumeContentProtoOf(volume.GetContent())
		if err != nil {
			return nil, err
		}

		pool, err := dbContext.Pools().Find(ctx, volume.GetPoolId())
		if err != nil {
			return nil, fmt.Errorf("getting pool of volume %s: %w", volume.GetId(), err)
		}

		volumeInfo := &types.VmVolumeInfo{
			VolumeId:    volume.GetId().String(),
			PoolId:      pool.GetId().String(),
			Serial:      volume.GetSerial(),
			Content:     content,
			Destination: pointer.DerefOrZero(volume.GetDestination()),
		}

		switch pool.GetDriver() {
		case repositories.PoolDriverLocal:
			volumeInfo.Driver = &types.VmVolumeInfo_Local{Local: &types.LocalVolumeDriver{}}

		case repositories.PoolDriverCeph:
			return nil, fmt.Errorf("the ceph volume driver is not implemented yet")

		default:
			return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
		}

		volumeInfos = append(volumeInfos, volumeInfo)
	}

	return volumeInfos, nil
}

func (s *VolumeServiceServer) AttachVolume(ctx context.Context, req *northbound.AttachVolumeRequest) (*northbound.AttachVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	volumeId, err := identifierCache.VolumeId(ctx, req.GetVolume())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	instanceId, err := identifierCache.InstanceId(ctx, req.GetInstance())
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeId).With("instance_id", instanceId))

	volume, err := dbContext.Volumes().Find(ctx, volumeId)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetStatus() != repositories.VolumeStatusReady {
		return nil, fmt.Errorf("volume %q is not ready (status: %s)", volume.GetName(), volume.GetStatus())
	}

	if volume.GetAttachedInstanceId() != nil {
		return nil, fmt.Errorf("volume %q is already attached", volume.GetName())
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(instanceId))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	if instance.GetDesiredState() != repositories.InstanceStateStopped {
		return nil, fmt.Errorf("volumes can only be attached while the instance's desired state is stopped")
	}

	err = checkAttachCompatibility(ctx, dbContext, volume, instance, req.GetDestination())
	if err != nil {
		return nil, err
	}

	volume.SetAttachedInstanceId(pointer.To(instanceId))
	if req.GetDestination() != "" {
		volume.SetDestination(pointer.To(req.GetDestination()))
	}
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.AttachVolumeResponse{}, nil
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

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolId())
	if err != nil {
		return fmt.Errorf("getting pool: %w", err)
	}

	switch pool.GetScope() {
	case repositories.PoolScopeDistributed:
		return nil

	case repositories.PoolScopeNodeLocal:
		if volume.GetNodeId() == nil {
			return fmt.Errorf("volume %q is in a nodelocal pool but has no node", volume.GetName())
		}

		if *volume.GetNodeId() != instance.GetNodeId() {
			return fmt.Errorf("volume %q lives on a different node than the instance", volume.GetName())
		}

		return nil

	default:
		return fmt.Errorf("unknown pool scope: %s", pool.GetScope())
	}
}

func (s *VolumeServiceServer) DetachVolume(ctx context.Context, req *northbound.DetachVolumeRequest) (*northbound.DetachVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	volumeId, err := identifierCache.VolumeId(ctx, req.GetVolume())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeId))

	volume, err := dbContext.Volumes().Find(ctx, volumeId)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetAttachedInstanceId() == nil {
		return &northbound.DetachVolumeResponse{}, nil
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(*volume.GetAttachedInstanceId()))
	if err != nil {
		return nil, fmt.Errorf("getting attached instance: %w", err)
	}

	if instance.GetDesiredState() != repositories.InstanceStateStopped {
		return nil, fmt.Errorf("volumes can only be detached while the instance's desired state is stopped")
	}

	volume.SetAttachedInstanceId(nil)
	volume.SetDestination(nil)
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.DetachVolumeResponse{}, nil
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *northbound.DeleteVolumeRequest) (*northbound.DeleteVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	id, err := identifierCache.VolumeId(ctx, req.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", id))

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetAttachedInstanceId() != nil {
		return nil, fmt.Errorf("volume %q is attached, detach it first", volume.GetName())
	}

	volume.SetStatus(repositories.VolumeStatusDeleting)
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVolume(volume.GetId())

	return &northbound.DeleteVolumeResponse{}, nil
}

func volumeStatusProtoOf(status repositories.VolumeStatus) (types.VolumeStatus, error) {
	switch status {
	case repositories.VolumeStatusPending:
		return types.VolumeStatus_VolumeStatusPending, nil

	case repositories.VolumeStatusReady:
		return types.VolumeStatus_VolumeStatusReady, nil

	case repositories.VolumeStatusDeleting:
		return types.VolumeStatus_VolumeStatusDeleting, nil

	default:
		return 0, fmt.Errorf("unknown volume status: %s", status)
	}
}

func attachedInstanceName(ctx context.Context, dbContext db.Context, volume *repositories.Volume) (*string, error) {
	if volume.GetAttachedInstanceId() == nil {
		return nil, nil
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(*volume.GetAttachedInstanceId()))
	if err != nil {
		return nil, fmt.Errorf("getting attached instance of volume %s: %w", volume.GetId(), err)
	}

	return pointer.To(instance.GetName()), nil
}

func (s *VolumeServiceServer) ListVolumes(_ *northbound.ListVolumesRequest, stream northbound.VolumeService_ListVolumesServer) error {
	ctx := stream.Context()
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
		poolNames[pool.GetId()] = pool.GetName()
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

		poolName, ok := poolNames[volume.GetPoolId()]
		if !ok {
			return fmt.Errorf("pool %s of volume %s not found", volume.GetPoolId(), volume.GetId())
		}

		instanceName, err := attachedInstanceName(ctx, dbContext, volume)
		if err != nil {
			return err
		}

		resp := &northbound.ListVolumesResponse{
			Id:               volume.GetId().String(),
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

func (s *VolumeServiceServer) InspectVolume(ctx context.Context, req *northbound.InspectVolumeRequest) (*northbound.InspectVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	id, err := identifierCache.VolumeId(ctx, req.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("volume not found: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("getting pool of volume %s: %w", volume.GetId(), err)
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
		Id:               volume.GetId().String(),
		Name:             volume.GetName(),
		Serial:           volume.GetSerial(),
		PoolId:           pool.GetId().String(),
		Pool:             pool.GetName(),
		SizeBytes:        volume.GetSizeBytes(),
		Content:          content,
		Status:           status,
		StatusError:      volume.GetStatusError(),
		AttachedInstance: instanceName,
		Destination:      volume.GetDestination(),
	}

	if volume.GetNodeId() != nil {
		resp.NodeId = pointer.To(volume.GetNodeId().String())
	}

	if volume.GetAttachedInstanceId() != nil {
		resp.AttachedInstanceId = pointer.To(volume.GetAttachedInstanceId().String())
	}

	return resp, nil
}
