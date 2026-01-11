package manager

import "github.com/google/uuid"

type ReconcileContainerRequest struct {
	Id uuid.UUID
}

func (m *manager) ScheduleContainer(container ReconcileContainerRequest) error {
	//TODO implement me
	panic("implement me")
}
