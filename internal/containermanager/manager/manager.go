package manager

import "beanstack/internal/containermanager/config"

type Manager interface {
	ScheduleContainer(container ReconcileContainerRequest) error
}

type manager struct {
}

var Instance Manager

func Init(config config.Config) error {
	Instance = &manager{}
	return nil
}
