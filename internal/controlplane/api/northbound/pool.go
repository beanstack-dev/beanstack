package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type PoolServiceServer struct {
	northbound.UnimplementedPoolServiceServer
}

func NewPoolServiceServer() *PoolServiceServer {
	return &PoolServiceServer{}
}

func (s *PoolServiceServer) CreatePool(ctx context.Context, req *northbound.CreatePoolRequest) (*northbound.CreatePoolResponse, error) {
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
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("pool_id", id))

	details, err := buildPoolDetails(name, req)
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
	r.ReconcilePool(pool.GetId())

	return &northbound.CreatePoolResponse{
		Id: pool.GetId().String(),
	}, nil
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

func (s *PoolServiceServer) DeletePool(ctx context.Context, req *northbound.DeletePoolRequest) (*northbound.DeletePoolResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	id, err := identifierCache.PoolId(ctx, req.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting pool id: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("pool_id", id))

	pool, err := dbContext.Pools().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("pool not found: %w", err)
	}

	hasVolumes, err := dbContext.Volumes().Any(ctx, repositories.NewVolumeFilter().WithPoolId(pool.GetId()))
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
	r.ReconcilePool(pool.GetId())

	return &northbound.DeletePoolResponse{}, nil
}
