package setup

import (
	"beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/queries"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/go-clock"
	"github.com/The127/mediatr"
)

type Dependencies struct {
	DBFactory         db.Factory
	Reconciler        reconciler.Reconciler
	EventFanout       fanout.Fanout[*types.Event]
	Endpoints         services.Endpoints
	Clock             clock.Service
	TerminalService   services.TerminalService
	NodeConfig        node.Config
	TLSConfigProvider tlsConfig.Provider
}

func Mediator(dependencies Dependencies) mediatr.Mediator {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, commands.NewExecSQLHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewUpdateNetworkHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewUpdateAdapterHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateVolumeHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteVolumeHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateVMHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewStartVMHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewStopVMHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewRestartVMHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteVMHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.EventFanout, dependencies.Clock, dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewOpenVMSerialConsoleHandler(dependencies.TerminalService, dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateMicroVMHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewStartMicroVMHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewStopMicroVMHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewRestartMicroVMHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteMicroVMHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.EventFanout, dependencies.Clock, dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewOpenMicroVMSerialConsoleHandler(dependencies.TerminalService, dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, queries.NewGetMicroVMHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateContainerHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewStartContainerHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewStopContainerHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewRestartContainerHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteContainerHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.EventFanout, dependencies.Clock, dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewOpenContainerSerialConsoleHandler(dependencies.TerminalService, dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, queries.NewGetContainerHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewGetVMHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyAboutContainerManagerRestartHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyContainerStartedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyContainerStoppedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyContainerRestartedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyAboutMicroVMManagerRestartHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyMicroVMStartedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyMicroVMStoppedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyMicroVMRestartedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyAboutQemuManagerRestartHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyVMStartedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyVMStoppedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyVMRestartedHandler(dependencies.DBFactory, dependencies.EventFanout).Handle)
	mediatr.RegisterHandler(m, commands.NewNotifyTerminalServerStartedHandler(dependencies.TerminalService).Handle)
	mediatr.RegisterHandler(m, queries.NewResolveLeaseHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewResolveLease6Handler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewResolveRouter6Handler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewListRouters6Handler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewResolveNameHandler(dependencies.DBFactory, dependencies.NodeConfig, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, queries.NewGetMetadataHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewResolveInstanceHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewClaimVipHandler(dependencies.DBFactory, dependencies.NodeConfig, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, queries.NewListInstanceStatesHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewSubscribeEventsHandler(dependencies.EventFanout).Handle)

	return m
}
