package manager

import "github.com/google/uuid"

type ReconcileMicroVmRequest struct {
	Id uuid.UUID
}

func (m *manager) ScheduleMicroVm(microVm ReconcileMicroVmRequest) error {
	panic("implement me")
}
