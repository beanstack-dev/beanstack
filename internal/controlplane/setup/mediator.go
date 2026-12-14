package setup

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/queries"

	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

func Mediator(dc *ioc.DependencyCollection) {
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) mediatr.Mediator {
		m := mediatr.NewMediator()

		mediatr.RegisterHandler(m, commands.HandleCreatePool)
		mediatr.RegisterHandler(m, commands.HandleDeletePool)
		mediatr.RegisterHandler(m, queries.HandleListPools)
		mediatr.RegisterHandler(m, queries.HandleInspectPool)

		mediatr.RegisterHandler(m, commands.HandleCreateNetwork)
		mediatr.RegisterHandler(m, commands.HandleModifyNetwork)
		mediatr.RegisterHandler(m, commands.HandleDeleteNetwork)
		mediatr.RegisterHandler(m, queries.HandleListNetworks)
		mediatr.RegisterHandler(m, queries.HandleInspectNetwork)

		mediatr.RegisterHandler(m, commands.HandleCreateVip)
		mediatr.RegisterHandler(m, commands.HandleAttachVip)
		mediatr.RegisterHandler(m, commands.HandleDetachVip)
		mediatr.RegisterHandler(m, commands.HandleDeleteVip)
		mediatr.RegisterHandler(m, commands.HandleClaimVip)
		mediatr.RegisterHandler(m, queries.HandleListVips)
		mediatr.RegisterHandler(m, queries.HandleInspectVip)

		mediatr.RegisterHandler(m, commands.HandleCreateVolume)
		mediatr.RegisterHandler(m, commands.HandleDeleteVolume)
		mediatr.RegisterHandler(m, commands.HandleAttachVolume)
		mediatr.RegisterHandler(m, commands.HandleDetachVolume)
		mediatr.RegisterHandler(m, queries.HandleListVolumes)
		mediatr.RegisterHandler(m, queries.HandleInspectVolume)

		mediatr.RegisterHandler(m, commands.HandleCreateInstance)
		mediatr.RegisterHandler(m, commands.HandleStartInstance)
		mediatr.RegisterHandler(m, commands.HandleRestartInstance)
		mediatr.RegisterHandler(m, commands.HandleStopInstance)
		mediatr.RegisterHandler(m, commands.HandleDeleteInstance)
		mediatr.RegisterHandler(m, commands.HandleOpenSerialConsole)
		mediatr.RegisterHandler(m, queries.HandleInspectInstance)
		mediatr.RegisterHandler(m, queries.HandleGetInstanceStatus)
		mediatr.RegisterHandler(m, queries.HandleListInstances)
		mediatr.RegisterHandler(m, queries.HandleResolveInstanceName)

		mediatr.RegisterHandler(m, commands.HandleCreateImageFromUpload)
		mediatr.RegisterHandler(m, commands.HandleCreateImageFromURL)
		mediatr.RegisterHandler(m, commands.HandleDeleteImage)
		mediatr.RegisterHandler(m, queries.HandleListImages)

		mediatr.RegisterHandler(m, commands.HandleJoinWorkerNode)
		mediatr.RegisterHandler(m, commands.HandleNodeSQL)
		mediatr.RegisterHandler(m, commands.HandleControlPlaneSQL)
		mediatr.RegisterHandler(m, queries.HandleListWorkerNodes)
		mediatr.RegisterHandler(m, queries.HandleListNodePools)
		mediatr.RegisterHandler(m, queries.HandleNodeHealthCheck)

		mediatr.RegisterHandler(m, queries.HandleSubscribeEvents)

		return m
	})
}
