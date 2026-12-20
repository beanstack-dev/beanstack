package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/queries"
	"context"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

type NodeServiceServer struct {
	managementconnect.UnimplementedNodeServiceHandler
	mediator mediatr.Mediator
}

func NewNodeServiceServer(mediator mediatr.Mediator) *NodeServiceServer {
	return &NodeServiceServer{mediator: mediator}
}

func (s *NodeServiceServer) ListInstanceStates(ctx context.Context, _ *connect.Request[proto.ListInstanceStatesRequest]) (*connect.Response[proto.ListInstanceStatesResponse], error) {
	result, err := mediatr.Send[queries.ListInstanceStatesResult](ctx, s.mediator, queries.ListInstanceStatesQuery{})
	if err != nil {
		return nil, err
	}

	response := &proto.ListInstanceStatesResponse{}

	for _, vm := range result.VMs {
		state, err := mapVMState(vm.GetState())
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &proto.InstanceStateEntry{
			InstanceId: vm.GetID().String(),
			State:      state,
		})
	}

	for _, microVM := range result.MicroVMs {
		state, err := mapMicroVMState(microVM.GetState())
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &proto.InstanceStateEntry{
			InstanceId: microVM.GetID().String(),
			State:      state,
		})
	}

	for _, container := range result.Containers {
		state, err := mapContainerState(container.GetState())
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &proto.InstanceStateEntry{
			InstanceId: container.GetID().String(),
			State:      state,
		})
	}

	return connect.NewResponse(response), nil
}

func (s *NodeServiceServer) ExecSQL(ctx context.Context, req *connect.Request[proto.ExecSQLRequest]) (*connect.Response[proto.ExecSQLResponse], error) {
	result, err := mediatr.Send[commands.ExecSQLResult](ctx, s.mediator, commands.ExecSQLCommand{
		Query: req.Msg.GetQuery().GetQuery(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.ExecSQLResponse{Result: result.Result}), nil
}
