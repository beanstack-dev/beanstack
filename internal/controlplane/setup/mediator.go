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

	poolCommands := commands.NewPoolHandlers(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup)
	poolQueries := queries.NewPoolHandlers(dependencies.DBFactory, dependencies.IdentifierLookup)
	networkCommands := commands.NewNetworkHandlers(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup)
	networkQueries := queries.NewNetworkHandlers(dependencies.DBFactory, dependencies.IdentifierLookup)
	vipCommands := commands.NewVipHandlers(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup)
	vipQueries := queries.NewVipHandlers(dependencies.DBFactory, dependencies.IdentifierLookup)
	volumeCommands := commands.NewVolumeHandlers(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup)
	volumeQueries := queries.NewVolumeHandlers(dependencies.DBFactory, dependencies.IdentifierLookup)
	instanceCommands := commands.NewInstanceHandlers(dependencies.DBFactory, dependencies.Reconciler, dependencies.IdentifierLookup, dependencies.TLSConfigProvider)
	instanceQueries := queries.NewInstanceHandlers(dependencies.DBFactory, dependencies.IdentifierLookup)
	imageCommands := commands.NewImageHandlers(dependencies.DBFactory, dependencies.ImageStorage)
	imageQueries := queries.NewImageHandlers(dependencies.DBFactory)
	clusterCommands := commands.NewClusterHandlers(dependencies.DBFactory, dependencies.TLSConfigProvider, dependencies.Southbound)
	clusterQueries := queries.NewClusterHandlers(dependencies.DBFactory)
	eventQueries := queries.NewEventHandlers(dependencies.EventFanout)

	mediatr.RegisterHandler(m, poolCommands.HandleCreatePool)
	mediatr.RegisterHandler(m, poolCommands.HandleDeletePool)
	mediatr.RegisterHandler(m, poolQueries.HandleListPools)
	mediatr.RegisterHandler(m, poolQueries.HandleInspectPool)
	mediatr.RegisterHandler(m, networkCommands.HandleCreateNetwork)
	mediatr.RegisterHandler(m, networkCommands.HandleModifyNetwork)
	mediatr.RegisterHandler(m, networkCommands.HandleDeleteNetwork)
	mediatr.RegisterHandler(m, networkQueries.HandleListNetworks)
	mediatr.RegisterHandler(m, networkQueries.HandleInspectNetwork)
	mediatr.RegisterHandler(m, vipCommands.HandleCreateVip)
	mediatr.RegisterHandler(m, vipCommands.HandleAttachVip)
	mediatr.RegisterHandler(m, vipCommands.HandleDetachVip)
	mediatr.RegisterHandler(m, vipCommands.HandleDeleteVip)
	mediatr.RegisterHandler(m, vipCommands.HandleClaimVip)
	mediatr.RegisterHandler(m, vipQueries.HandleListVips)
	mediatr.RegisterHandler(m, vipQueries.HandleInspectVip)
	mediatr.RegisterHandler(m, volumeCommands.HandleCreateVolume)
	mediatr.RegisterHandler(m, volumeCommands.HandleDeleteVolume)
	mediatr.RegisterHandler(m, volumeCommands.HandleAttachVolume)
	mediatr.RegisterHandler(m, volumeCommands.HandleDetachVolume)
	mediatr.RegisterHandler(m, volumeQueries.HandleListVolumes)
	mediatr.RegisterHandler(m, volumeQueries.HandleInspectVolume)
	mediatr.RegisterHandler(m, instanceCommands.HandleCreateInstance)
	mediatr.RegisterHandler(m, instanceCommands.HandleStartInstance)
	mediatr.RegisterHandler(m, instanceCommands.HandleRestartInstance)
	mediatr.RegisterHandler(m, instanceCommands.HandleStopInstance)
	mediatr.RegisterHandler(m, instanceCommands.HandleDeleteInstance)
	mediatr.RegisterHandler(m, instanceCommands.HandleOpenSerialConsole)
	mediatr.RegisterHandler(m, instanceQueries.HandleInspectInstance)
	mediatr.RegisterHandler(m, instanceQueries.HandleGetInstanceStatus)
	mediatr.RegisterHandler(m, instanceQueries.HandleListInstances)
	mediatr.RegisterHandler(m, instanceQueries.HandleResolveInstanceName)
	mediatr.RegisterHandler(m, imageCommands.HandleCreateImageFromUpload)
	mediatr.RegisterHandler(m, imageCommands.HandleCreateImageFromURL)
	mediatr.RegisterHandler(m, imageCommands.HandleDeleteImage)
	mediatr.RegisterHandler(m, imageQueries.HandleListImages)
	mediatr.RegisterHandler(m, clusterCommands.HandleJoinWorkerNode)
	mediatr.RegisterHandler(m, clusterCommands.HandleNodeSQL)
	mediatr.RegisterHandler(m, clusterCommands.HandleControlPlaneSQL)
	mediatr.RegisterHandler(m, clusterQueries.HandleListWorkerNodes)
	mediatr.RegisterHandler(m, clusterQueries.HandleListNodePools)
	mediatr.RegisterHandler(m, clusterQueries.HandleNodeHealthCheck)
	mediatr.RegisterHandler(m, eventQueries.HandleSubscribeEvents)

	return m
}
