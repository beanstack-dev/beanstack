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
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

type PoolServiceServer struct {
	northboundconnect.UnimplementedPoolServiceHandler
}

func NewPoolServiceServer() *PoolServiceServer {
	return &PoolServiceServer{}
}

func (s *PoolServiceServer) CreatePool(ctx context.Context, req *connect.Request[northbound.CreatePoolRequest]) (*connect.Response[northbound.CreatePoolResponse], error) {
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

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("pool_id", id))

	details, err := buildPoolDetails(name, req.Msg)
	if err != nil {
		return nil, err
	}

	pool := repositories.NewPool(id, name, details)
	dbContext.Pools().Insert(pool)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcilePool(ctx, pool.GetID())

	return connect.NewResponse(&northbound.CreatePoolResponse{
		Id: pool.GetID().String(),
	}), nil
}

func buildPoolDetails(name string, req *northbound.CreatePoolRequest) (repositories.PoolDetails, error) {
	switch driver := req.GetDriver().(type) {
	case *northbound.CreatePoolRequest_Ceph:
		cephPool := driver.Ceph.GetPool()

		owned := cephPool == ""
		if owned {
			cephPool = name
		}

		return repositories.NewCephPoolDetails(cephPool, owned), nil

	case *northbound.CreatePoolRequest_Local:
		return repositories.NewLocalPoolDetails(), nil

	default:
		return nil, fmt.Errorf("unknown pool driver: %T", driver)
	}
}

func (s *PoolServiceServer) DeletePool(ctx context.Context, req *connect.Request[northbound.DeletePoolRequest]) (*connect.Response[northbound.DeletePoolResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.PoolID(ctx, req.Msg.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting pool id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("pool_id", id))

	pool, err := dbContext.Pools().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("pool not found: %w", err)
	}

	hasVolumes, err := dbContext.Volumes().Any(ctx, repositories.NewVolumeFilter().WithPoolID(pool.GetID()))
	if err != nil {
		return nil, fmt.Errorf("checking for volumes: %w", err)
	}

	if hasVolumes {
		return nil, fmt.Errorf("pool %q still has volumes, delete them first", pool.GetName())
	}

	pool.SetStatus(repositories.PoolStatusDeleting)
	dbContext.Pools().Update(pool)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcilePool(ctx, pool.GetID())

	return connect.NewResponse(&northbound.DeletePoolResponse{}), nil
}

func poolScopeProtoOf(scope repositories.PoolScope) (types.PoolScope, error) {
	switch scope {
	case repositories.PoolScopeDistributed:
		return types.PoolScope_POOL_SCOPE_DISTRIBUTED, nil

	case repositories.PoolScopeNodeLocal:
		return types.PoolScope_POOL_SCOPE_NODE_LOCAL, nil

	default:
		return 0, fmt.Errorf("unknown pool scope: %s", scope)
	}
}

func poolStatusProtoOf(status repositories.PoolStatus) (types.PoolStatus, error) {
	switch status {
	case repositories.PoolStatusPending:
		return types.PoolStatus_POOL_STATUS_PENDING, nil

	case repositories.PoolStatusReady:
		return types.PoolStatus_POOL_STATUS_READY, nil

	case repositories.PoolStatusDeleting:
		return types.PoolStatus_POOL_STATUS_DELETING, nil

	default:
		return 0, fmt.Errorf("unknown pool status: %s", status)
	}
}

func (s *PoolServiceServer) ListPools(ctx context.Context, _ *connect.Request[northbound.ListPoolsRequest], stream *connect.ServerStream[northbound.ListPoolsResponse]) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	pools, err := dbContext.Pools().List(ctx, repositories.NewPoolFilter())
	if err != nil {
		return fmt.Errorf("getting pools: %w", err)
	}

	for _, pool := range pools {
		poolScope, err := poolScopeProtoOf(pool.GetScope())
		if err != nil {
			return err
		}

		status, err := poolStatusProtoOf(pool.GetStatus())
		if err != nil {
			return err
		}

		resp := &northbound.ListPoolsResponse{
			Id:          pool.GetID().String(),
			Name:        pool.GetName(),
			Scope:       poolScope,
			Status:      status,
			StatusError: pool.GetStatusError(),
		}

		switch details := pool.GetDetails().(type) {
		case *repositories.CephPoolDetails:
			resp.Details = &northbound.ListPoolsResponse_Ceph{
				Ceph: &northbound.CephPoolDetails{
					Pool:  details.Pool,
					Owned: details.Owned,
				},
			}

		case *repositories.LocalPoolDetails:
			resp.Details = &northbound.ListPoolsResponse_Local{
				Local: &northbound.LocalPoolDetails{},
			}

		default:
			return fmt.Errorf("unknown pool details type for pool %s", pool.GetID())
		}

		err = stream.Send(resp)
		if err != nil {
			return fmt.Errorf("sending pool: %w", err)
		}
	}

	return nil
}

func (s *PoolServiceServer) InspectPool(ctx context.Context, req *connect.Request[northbound.InspectPoolRequest]) (*connect.Response[northbound.InspectPoolResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.PoolID(ctx, req.Msg.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting pool id: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("pool not found: %w", err)
	}

	poolScope, err := poolScopeProtoOf(pool.GetScope())
	if err != nil {
		return nil, err
	}

	status, err := poolStatusProtoOf(pool.GetStatus())
	if err != nil {
		return nil, err
	}

	resp := &northbound.InspectPoolResponse{
		Id:          pool.GetID().String(),
		Name:        pool.GetName(),
		Scope:       poolScope,
		Status:      status,
		StatusError: pool.GetStatusError(),
	}

	switch details := pool.GetDetails().(type) {
	case *repositories.CephPoolDetails:
		resp.Details = &northbound.InspectPoolResponse_Ceph{
			Ceph: &northbound.CephPoolDetails{
				Pool:  details.Pool,
				Owned: details.Owned,
			},
		}

	case *repositories.LocalPoolDetails:
		resp.Details = &northbound.InspectPoolResponse_Local{
			Local: &northbound.LocalPoolDetails{},
		}

	default:
		return nil, fmt.Errorf("unknown pool details type for pool %s", pool.GetID())
	}

	return connect.NewResponse(resp), nil
}
