package setup

import (
	"beanstack/internal/storagemanager/commands"
	"beanstack/internal/storagemanager/services"

	"github.com/The127/mediatr"
)

type Dependencies struct {
	Endpoints services.Endpoints
}

func Mediator(dependencies Dependencies) mediatr.Mediator {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, commands.NewRealizeVolumeHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewReleaseVolumeHandler().Handle)

	return m
}
