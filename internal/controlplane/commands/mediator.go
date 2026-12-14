package commands

import (
	"github.com/The127/mediatr"
)

func NewMediator() mediatr.Mediator {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, handleCreatePool)
	mediatr.RegisterHandler(m, handleDeletePool)
	mediatr.RegisterHandler(m, handleListPools)
	mediatr.RegisterHandler(m, handleInspectPool)

	mediatr.RegisterHandler(m, handleCreateNetwork)
	mediatr.RegisterHandler(m, handleModifyNetwork)
	mediatr.RegisterHandler(m, handleDeleteNetwork)
	mediatr.RegisterHandler(m, handleListNetworks)
	mediatr.RegisterHandler(m, handleInspectNetwork)

	mediatr.RegisterHandler(m, handleCreateVip)
	mediatr.RegisterHandler(m, handleAttachVip)
	mediatr.RegisterHandler(m, handleDetachVip)
	mediatr.RegisterHandler(m, handleDeleteVip)
	mediatr.RegisterHandler(m, handleListVips)
	mediatr.RegisterHandler(m, handleInspectVip)

	mediatr.RegisterHandler(m, handleCreateVolume)
	mediatr.RegisterHandler(m, handleDeleteVolume)
	mediatr.RegisterHandler(m, handleAttachVolume)
	mediatr.RegisterHandler(m, handleDetachVolume)
	mediatr.RegisterHandler(m, handleListVolumes)
	mediatr.RegisterHandler(m, handleInspectVolume)

	mediatr.RegisterHandler(m, handleCreateInstance)
	mediatr.RegisterHandler(m, handleInspectInstance)
	mediatr.RegisterHandler(m, handleGetInstanceStatus)
	mediatr.RegisterHandler(m, handleStartInstance)
	mediatr.RegisterHandler(m, handleRestartInstance)
	mediatr.RegisterHandler(m, handleStopInstance)
	mediatr.RegisterHandler(m, handleListInstances)
	mediatr.RegisterHandler(m, handleDeleteInstance)
	mediatr.RegisterHandler(m, handleOpenSerialConsole)

	mediatr.RegisterHandler(m, handleListImages)
	mediatr.RegisterHandler(m, handleDeleteImage)

	mediatr.RegisterHandler(m, handleJoinWorkerNode)
	mediatr.RegisterHandler(m, handleListWorkerNodes)
	mediatr.RegisterHandler(m, handleListNodePools)
	mediatr.RegisterHandler(m, handleNodeHealthCheck)
	mediatr.RegisterHandler(m, handleNodeSQL)
	mediatr.RegisterHandler(m, handleControlPlaneSQL)

	return m
}
