package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type NodeServiceServer struct {
	proto.UnimplementedNodeServiceServer
}

func NewNodeServiceServer() *NodeServiceServer {
	return &NodeServiceServer{}
}

func (s *NodeServiceServer) ListInstanceStates(ctx context.Context, req *proto.ListInstanceStatesRequest) (*proto.ListInstanceStatesResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	response := &proto.ListInstanceStatesResponse{}

	vms, err := dbContext.Vms().List(ctx, repositories.NewVmFilter())
	if err != nil {
		return nil, fmt.Errorf("listing vms: %w", err)
	}

	for _, vm := range vms {
		state, err := mapVmState(vm.GetState())
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &proto.InstanceStateEntry{
			InstanceId: vm.GetId().String(),
			State:      state,
		})
	}

	microVms, err := dbContext.MicroVms().List(ctx, repositories.NewMicroVmFilter())
	if err != nil {
		return nil, fmt.Errorf("listing microvms: %w", err)
	}

	for _, microVm := range microVms {
		state, err := mapMicroVmState(microVm.GetState())
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &proto.InstanceStateEntry{
			InstanceId: microVm.GetId().String(),
			State:      state,
		})
	}

	containers, err := dbContext.Containers().List(ctx, repositories.NewContainerFilter())
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}

	for _, container := range containers {
		state, err := mapContainerState(container.GetState())
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &proto.InstanceStateEntry{
			InstanceId: container.GetId().String(),
			State:      state,
		})
	}

	return response, nil
}

func (s *NodeServiceServer) ExecSql(ctx context.Context, req *proto.ExecSqlRequest) (*proto.ExecSqlResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	rows, err := dbFactory.GetDatabase().QueryRaw(ctx, req.Query.Query)
	if err != nil {
		return makeErrorResponse(err), nil
	}
	defer logging.CloseAndLog(ctx, rows, "query rows")

	response := &types.SqlResultSuccess{}

	columns, err := rows.Columns()
	if err != nil {
		return makeErrorResponse(err), nil
	}

	response.Columns = columns

	for rows.Next() {
		values := make([]interface{}, len(columns))

		scanArgs := make([]interface{}, len(values))
		for i := range values {
			scanArgs[i] = &values[i]
		}

		err = rows.Scan(scanArgs...)
		if err != nil {
			return makeErrorResponse(err), nil
		}

		stringValues := make([]string, len(values))
		for i, v := range values {
			stringValues[i] = stringify(v)
		}

		response.Rows = append(response.Rows, &types.SqlRow{
			Row: stringValues,
		})
	}

	return &proto.ExecSqlResponse{
		Result: &types.SqlResult{
			Result: &types.SqlResult_Success{
				Success: response,
			},
		},
	}, nil
}

func stringify(v interface{}) string {
	if v == nil {
		return "NULL"
	}

	switch t := v.(type) {
	case []byte:
		return string(t)
	default:
		return fmt.Sprint(t)
	}
}

func makeErrorResponse(err error) *proto.ExecSqlResponse {
	return &proto.ExecSqlResponse{
		Result: &types.SqlResult{
			Result: &types.SqlResult_Error{
				Error: &types.SqlResultError{
					Message: err.Error(),
				},
			},
		},
	}
}
