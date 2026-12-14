package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/shared/interceptors"
	"context"
	"encoding/hex"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

const defaultNodeJoinPort = int32(4549)

type ClusterServiceServer struct {
	northboundconnect.UnimplementedClusterServiceHandler
}

func NewClusterServiceServer() *ClusterServiceServer {
	return &ClusterServiceServer{}
}

func (s *ClusterServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *ClusterServiceServer) JoinWorkerNode(ctx context.Context, req *connect.Request[northbound.JoinWorkerNodeRequest]) (*connect.Response[northbound.JoinWorkerNodeResponse], error) {
	command, err := joinWorkerNodeCommandOf(req.Msg)
	if err != nil {
		return nil, err
	}

	_, err = mediatr.Send[commands.JoinWorkerNodeResult](ctx, s.mediator(ctx), command)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.JoinWorkerNodeResponse{}), nil
}

func (s *ClusterServiceServer) ListWorkerNodes(ctx context.Context, req *connect.Request[northbound.ListWorkerNodesRequest], stream *connect.ServerStream[northbound.ListWorkerNodesResponse]) error {
	result, err := mediatr.Send[queries.ListWorkerNodesResult](ctx, s.mediator(ctx), queries.ListWorkerNodesQuery{
		NodePool: req.Msg.GetNodePool(),
	})
	if err != nil {
		return err
	}

	for _, node := range result.Nodes {
		err = stream.Send(&northbound.ListWorkerNodesResponse{
			NodeHost: node.GetAddress(),
			NodePool: node.GetNodePool(),
			Resources: &types.MachineSpec{
				CpuCores:  node.GetCPUCount(),
				RamBytes:  node.GetRAMBytes(),
				DiskBytes: node.GetDiskBytes(),
			},
			Usage: &types.MachineSpec{
				CpuCores:  node.GetCPUCountReserved(),
				RamBytes:  node.GetRAMBytesReserved(),
				DiskBytes: node.GetDiskBytesReserved(),
			},
			Arch:      node.GetArch(),
			NodeId:    node.GetID().String(),
			MachineId: node.GetMachineID(),
		})
		if err != nil {
			return fmt.Errorf("sending node: %w", err)
		}
	}

	return nil
}

func (s *ClusterServiceServer) ListNodePools(ctx context.Context, _ *connect.Request[northbound.ListNodePoolsRequest], stream *connect.ServerStream[northbound.ListNodePoolsResponse]) error {
	result, err := mediatr.Send[queries.ListNodePoolsResult](ctx, s.mediator(ctx), queries.ListNodePoolsQuery{})
	if err != nil {
		return err
	}

	for _, nodePool := range result.NodePools {
		err = stream.Send(&northbound.ListNodePoolsResponse{
			Name: nodePool,
		})
		if err != nil {
			return fmt.Errorf("sending node pool: %w", err)
		}
	}

	return nil
}

func (s *ClusterServiceServer) NodeHealthCheck(ctx context.Context, req *connect.Request[northbound.NodeHealthCheckRequest]) (*connect.Response[northbound.NodeHealthCheckResponse], error) {
	result, err := mediatr.Send[queries.NodeHealthCheckResult](ctx, s.mediator(ctx), queries.NodeHealthCheckQuery{
		Node: req.Msg.GetNodeId(),
	})
	if err != nil {
		return nil, err
	}

	services := make(map[string]*northbound.ServiceHealthResponse, len(result.Health.Services))

	for service, check := range result.Health.Services {
		services[service] = &northbound.ServiceHealthResponse{
			Status: string(check.Status),
			Reason: check.Reason,
		}
	}

	return connect.NewResponse(&northbound.NodeHealthCheckResponse{
		Status:   string(result.Health.Status),
		Services: services,
	}), nil
}

func (s *ClusterServiceServer) NodeSQL(ctx context.Context, req *connect.Request[northbound.NodeSQLRequest]) (*connect.Response[northbound.NodeSQLResponse], error) {
	result, err := mediatr.Send[commands.NodeSQLResult](ctx, s.mediator(ctx), commands.NodeSQLCommand{
		Node:  req.Msg.GetNodeId(),
		Query: req.Msg.GetQuery().GetQuery(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.NodeSQLResponse{
		Result: result.Result,
	}), nil
}

func (s *ClusterServiceServer) ControlPlaneSQL(ctx context.Context, req *connect.Request[northbound.ControlPlaneSQLRequest]) (*connect.Response[northbound.ControlPlaneSQLResponse], error) {
	result, err := mediatr.Send[commands.ControlPlaneSQLResult](ctx, s.mediator(ctx), commands.ControlPlaneSQLCommand{
		Query: req.Msg.GetQuery().GetQuery(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.ControlPlaneSQLResponse{
		Result: result.Result,
	}), nil
}

func joinWorkerNodeCommandOf(req *northbound.JoinWorkerNodeRequest) (commands.JoinWorkerNodeCommand, error) {
	port := defaultNodeJoinPort
	if req.GetNodePort() != 0 {
		port = req.GetNodePort()
	}

	var fingerprint []byte

	if req.GetNodeFingerprint() != "" {
		decoded, err := hex.DecodeString(req.GetNodeFingerprint())
		if err != nil {
			return commands.JoinWorkerNodeCommand{}, fmt.Errorf("decoding node fingerprint: %w", err)
		}

		fingerprint = decoded
	}

	return commands.JoinWorkerNodeCommand{
		NodeHost:        req.GetNodeHost(),
		NodePort:        port,
		NodeFingerprint: fingerprint,
		NodePool:        req.GetNodePool(),
	}, nil
}
