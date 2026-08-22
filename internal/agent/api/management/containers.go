package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/containermanager"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"context"
	"fmt"
	"time"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ContainerServiceServer struct {
	proto.UnimplementedContainerServiceServer
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) ReconcileContainer(ctx context.Context, req *proto.ReconcileContainerRequest) (*proto.ReconcileContainerResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containerId := uuid.MustParse(req.GetContainerId())
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", containerId))

	container, err := dbContext.Containers().FirstOrNil(ctx, repositories.NewContainerFilter().WithId(containerId))
	if err != nil {
		return nil, fmt.Errorf("getting container: %w", err)
	}

	if container == nil {
		err := s.createContainer(ctx, dbContext, req)
		if err != nil {
			return nil, fmt.Errorf("creating container: %w", err)
		}
	} else {
		var state types.ContainerState
		switch req.GetState() {
		case proto.ContainerState_ContainerStopped:
			state = types.ContainerStateStopped
		case proto.ContainerState_ContainerRunning:
			state = types.ContainerStateRunning
		default:
			return nil, fmt.Errorf("unknown container state: %s", req.GetState())
		}

		container.SetState(state)

		// TODO: sync networks etc

		dbContext.Containers().Update(container)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileContainer(containerId)

	return &proto.ReconcileContainerResponse{}, nil
}

func (s *ContainerServiceServer) createContainer(ctx context.Context, dbContext db.Context, req *proto.ReconcileContainerRequest) error {
	containerId := uuid.MustParse(req.GetContainerId())

	// TODO: networks
	// TODO: volumes

	var user *repositories.ContainerUser
	if req.GetUser() != nil {
		user = repositories.NewContainerUser(
			req.GetUser().GetGid(),
			req.GetUser().GetUid(),
		)
	}

	var process *repositories.ContainerProcess
	if req.GetProcess() != nil {
		var terminal *bool
		if req.GetProcess().GetTerminal() != nil {
			terminal = &req.GetProcess().GetTerminal().Value
		}

		var noNewPrivileges *bool
		if req.GetProcess().GetNoNewPrivileges() != nil {
			noNewPrivileges = &req.GetProcess().GetNoNewPrivileges().Value
		}

		process = repositories.NewContainerProcess(
			req.GetProcess().GetArgs(),
			req.GetProcess().GetCwd(),
			req.GetProcess().GetEnv(),
			terminal,
			noNewPrivileges,
		)
	}

	container := repositories.NewContainer(
		containerId,
		req.GetContainerSpec().GetCpuQuotaUs(),
		req.GetContainerSpec().GetCpuPeriodUs(),
		req.GetContainerSpec().GetMemoryLimitBytes(),
		req.GetReadonlyRoot(),
		req.GetImage(),
		"",
		[]uuid.UUID{},
		req.GetHostname(),
		user,
		process,
		types.ContainerStateRunning,
	)
	dbContext.Containers().Insert(container)

	return nil
}

func (s *ContainerServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenContainerConsoleRequest) (*proto.OpenContainerConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	instanceId := uuid.MustParse(req.GetInstanceId())
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceId)

	containerManagerConn, err := grpc.NewClient(config.C.ContainerManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating container manager grpc client: %w", err)
	}

	containerManager := containermanager.NewContainerServiceClient(containerManagerConn)

	_, err = containerManager.StartTerminalServer(ctx, &containermanager.StartTerminalServerRequest{
		ContainerId: req.GetInstanceId(),
	})
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return &proto.OpenContainerConsoleResponse{
			Port: int32(terminalResponse.Port),
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}
