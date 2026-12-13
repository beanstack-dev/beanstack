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

	return m
}
