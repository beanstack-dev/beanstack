package setup

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/tlsConfig"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/mediatr"
)

type Dependencies struct {
	DBFactory         db.Factory
	Reconciler        reconciler.Reconciler
	IdentifierLookup  services.IdentifierLookup
	ImageStorage      services.ImageStorage
	Southbound        services.Southbound
	TLSConfigProvider tlsConfig.Provider
	EventFanout       fanout.Fanout[*types.Event]
}

func Mediator(dependencies Dependencies) mediatr.Mediator {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, commands.NewCreatePoolHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewDeletePoolHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, queries.NewListPoolsHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewInspectPoolHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateNetworkHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewModifyNetworkHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteNetworkHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, queries.NewListNetworksHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewInspectNetworkHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateVipHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewAttachVipHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewDetachVipHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteVipHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewClaimVipHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, queries.NewListVipsHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewInspectVipHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateVolumeHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteVolumeHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewAttachVolumeHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewDetachVolumeHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, queries.NewListVolumesHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewInspectVolumeHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateInstanceHandler(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, commands.NewStartInstanceHandler(dependencies.DBFactory, dependencies.IdentifierLookup, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, commands.NewRestartInstanceHandler(dependencies.DBFactory, dependencies.IdentifierLookup, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, commands.NewStopInstanceHandler(dependencies.DBFactory, dependencies.IdentifierLookup, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteInstanceHandler(dependencies.DBFactory, dependencies.IdentifierLookup, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, commands.NewOpenSerialConsoleHandler(dependencies.DBFactory, dependencies.IdentifierLookup, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, queries.NewInspectInstanceHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, queries.NewGetInstanceStatusHandler(dependencies.DBFactory, dependencies.IdentifierLookup).Handle)
	mediatr.RegisterHandler(m, queries.NewListInstancesHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewResolveInstanceNameHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateImageFromUploadHandler(dependencies.DBFactory, dependencies.ImageStorage).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateImageFromURLHandler(dependencies.DBFactory, dependencies.ImageStorage).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteImageHandler(dependencies.DBFactory, dependencies.ImageStorage).Handle)
	mediatr.RegisterHandler(m, queries.NewListImagesHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewJoinWorkerNodeHandler(dependencies.DBFactory, dependencies.TLSConfigProvider, dependencies.Southbound).Handle)
	mediatr.RegisterHandler(m, commands.NewNodeSQLHandler(dependencies.DBFactory, dependencies.TLSConfigProvider).Handle)
	mediatr.RegisterHandler(m, commands.NewControlPlaneSQLHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewListWorkerNodesHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewListNodePoolsHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewNodeHealthCheckHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewSubscribeEventsHandler(dependencies.EventFanout).Handle)

	return m
}
