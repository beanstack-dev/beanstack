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

	return m
}
