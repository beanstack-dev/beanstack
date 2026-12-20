package setup

import (
	"beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/queries"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/services"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/mediatr"
)

type Dependencies struct {
	DBFactory   db.Factory
	Reconciler  reconciler.Reconciler
	EventFanout fanout.Fanout[*types.Event]
	Endpoints   services.Endpoints
}

func Mediator(dependencies Dependencies) mediatr.Mediator {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, commands.NewExecSQLHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewUpdateNetworkHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, commands.NewUpdateAdapterHandler(dependencies.DBFactory, dependencies.Reconciler).Handle)
	mediatr.RegisterHandler(m, commands.NewCreateVolumeHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, commands.NewDeleteVolumeHandler(dependencies.Endpoints).Handle)
	mediatr.RegisterHandler(m, queries.NewListInstanceStatesHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewSubscribeEventsHandler(dependencies.EventFanout).Handle)

	return m
}
