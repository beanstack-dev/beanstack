package api

import (
	"beanstack/api/osmanager"
	"context"
)

type MachineServiceServer struct {
	osmanager.UnimplementedMachineServiceServer
}

func NewMachineServiceServer() *MachineServiceServer {
	return &MachineServiceServer{}
}

func (s *MachineServiceServer) GetDisks(context.Context, *osmanager.GetDisksRequest) (*osmanager.GetDisksResponse, error) {
	return &osmanager.GetDisksResponse{}, nil
}

func (s *MachineServiceServer) GetCpus(context.Context, *osmanager.GetCpusRequest) (*osmanager.GetCpusResponse, error) {
	return &osmanager.GetCpusResponse{}, nil
}

func (s *MachineServiceServer) GetMemory(context.Context, *osmanager.GetMemoryRequest) (*osmanager.GetMemoryResponse, error) {
	return &osmanager.GetMemoryResponse{}, nil
}

func (s *MachineServiceServer) GetNetworkInterfaces(context.Context, *osmanager.GetNetworkInterfacesRequest) (*osmanager.GetNetworkInterfacesResponse, error) {
	return &osmanager.GetNetworkInterfacesResponse{}, nil
}

func (s *MachineServiceServer) GetDevices(context.Context, *osmanager.GetDevicesRequest) (*osmanager.GetDevicesResponse, error) {
	return &osmanager.GetDevicesResponse{}, nil
}
