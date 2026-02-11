package api

import (
	"beanstack/api/supervisor"
)

type SupervisorServiceServer struct {
	supervisor.UnimplementedSupervisorServiceServer
}

func NewSupervisorServiceServer() *SupervisorServiceServer {
	return &SupervisorServiceServer{}
}
