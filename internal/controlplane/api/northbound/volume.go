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

			return pointer.To(nodeId), nil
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
