package setup

import (
	"beanstack/internal/volumeservice/commands"
	"beanstack/internal/volumeservice/queries"

	"github.com/The127/mediatr"
)

type Dependencies struct {
	VolumeStorageDirectory string
}

func Mediator(dependencies Dependencies) mediatr.Mediator {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, commands.NewCreateVolumeHandler(dependencies.VolumeStorageDirectory).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteVolumeHandler(dependencies.VolumeStorageDirectory).Handle)
	mediatr.RegisterHandler(m, queries.NewGetVolumeHandler(dependencies.VolumeStorageDirectory).Handle)

	return m
}
