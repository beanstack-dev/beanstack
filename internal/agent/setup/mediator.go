package setup

import (
	"beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/queries"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/mediatr"
)

type Dependencies struct {
	DBFactory   db.Factory
	EventFanout fanout.Fanout[*types.Event]
}

func Mediator(dependencies Dependencies) mediatr.Mediator {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, commands.NewExecSQLHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewListInstanceStatesHandler(dependencies.DBFactory).Handle)
	mediatr.RegisterHandler(m, queries.NewSubscribeEventsHandler(dependencies.EventFanout).Handle)

	return m
}
