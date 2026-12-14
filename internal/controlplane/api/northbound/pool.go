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
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type PoolServiceServer struct {
	northboundconnect.UnimplementedPoolServiceHandler
}

func NewPoolServiceServer() *PoolServiceServer {
	return &PoolServiceServer{}
}

func (s *PoolServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *PoolServiceServer) CreatePool(ctx context.Context, req *connect.Request[northbound.CreatePoolRequest]) (*connect.Response[northbound.CreatePoolResponse], error) {
	command, err := createPoolCommandOf(req.Msg)
	if err != nil {
		return nil, err
	}

	result, err := mediatr.Send[commands.CreatePoolResult](ctx, s.mediator(ctx), command)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.CreatePoolResponse{
		Id: result.ID.String(),
	}), nil
}

func (s *PoolServiceServer) DeletePool(ctx context.Context, req *connect.Request[northbound.DeletePoolRequest]) (*connect.Response[northbound.DeletePoolResponse], error) {
	_, err := mediatr.Send[commands.DeletePoolResult](ctx, s.mediator(ctx), commands.DeletePoolCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DeletePoolResponse{}), nil
}

func (s *PoolServiceServer) ListPools(ctx context.Context, _ *connect.Request[northbound.ListPoolsRequest], stream *connect.ServerStream[northbound.ListPoolsResponse]) error {
	result, err := mediatr.Send[queries.ListPoolsResult](ctx, s.mediator(ctx), queries.ListPoolsQuery{})
	if err != nil {
		return err
	}

	for _, pool := range result.Pools {
		resp, err := listPoolsResponseOf(pool)
		if err != nil {
			return err
		}

		err = stream.Send(resp)
		if err != nil {
			return fmt.Errorf("sending pool: %w", err)
		}
	}

	return nil
}

func (s *PoolServiceServer) InspectPool(ctx context.Context, req *connect.Request[northbound.InspectPoolRequest]) (*connect.Response[northbound.InspectPoolResponse], error) {
	result, err := mediatr.Send[queries.InspectPoolResult](ctx, s.mediator(ctx), queries.InspectPoolQuery{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	resp, err := inspectPoolResponseOf(result.Pool)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(resp), nil
}

func createPoolCommandOf(req *northbound.CreatePoolRequest) (commands.CreatePoolCommand, error) {
	id, name, err := ParseIDAndName(req.GetId(), req.GetName())
	if err != nil {
		return commands.CreatePoolCommand{}, fmt.Errorf("parsing id and name: %w", err)
	}

	details, err := poolDetailsOf(name, req)
	if err != nil {
		return commands.CreatePoolCommand{}, err
	}

	return commands.CreatePoolCommand{
		ID:      id,
		Name:    name,
		Details: details,
	}, nil
}

func poolDetailsOf(name string, req *northbound.CreatePoolRequest) (repositories.PoolDetails, error) {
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

func listPoolsResponseOf(pool *repositories.Pool) (*northbound.ListPoolsResponse, error) {
	poolScope, err := poolScopeProtoOf(pool.GetScope())
	if err != nil {
		return nil, err
	}

	status, err := poolStatusProtoOf(pool.GetStatus())
	if err != nil {
		return nil, err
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
		return nil, fmt.Errorf("unknown pool details type for pool %s", pool.GetID())
	}

	return resp, nil
}

func inspectPoolResponseOf(pool *repositories.Pool) (*northbound.InspectPoolResponse, error) {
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

	return resp, nil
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
