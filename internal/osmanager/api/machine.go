package api

import (
	"beanstack/api/osmanager"
	"context"
	"fmt"

	linuxproc "github.com/c9s/goprocinfo/linux"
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
	cpuInfo, err := linuxproc.ReadCPUInfo("/proc/cpuinfo")
	if err != nil {
		return nil, fmt.Errorf("reading cpu info: %w", err)
	}

	type CpuCoreInfo struct {
		CoreId  int64
		Threads uint64
	}

	type CpuInfo struct {
		PhysicalId int64
		Model      string
		Cores      map[int64]*CpuCoreInfo
	}

	cpus := make(map[int64]CpuInfo)

	for _, processor := range cpuInfo.Processors {
		cpu, ok := cpus[processor.PhysicalId]
		if !ok {
			cpu = CpuInfo{
				PhysicalId: processor.PhysicalId,
				Model:      processor.ModelName,
				Cores:      make(map[int64]*CpuCoreInfo),
			}

			cpus[processor.PhysicalId] = cpu
		}

		core, ok := cpu.Cores[processor.CoreId]
		if !ok {
			core = &CpuCoreInfo{
				CoreId: processor.CoreId,
			}
			cpu.Cores[processor.CoreId] = core
		}

		core.Threads += 1
	}

	response := &osmanager.GetCpusResponse{}

	response.Cpus = make([]*osmanager.Cpu, 0, len(cpus))
	for _, cpu := range cpus {
		cpuResponse := &osmanager.Cpu{
			SocketId: uint32(cpu.PhysicalId),
			Model:    cpu.Model,
		}

		for _, core := range cpu.Cores {
			cpuResponse.TotalCores += 1
			cpuResponse.TotalThreads += uint32(core.Threads)
		}

		response.TotalThreads += cpuResponse.TotalThreads
		response.TotalCores += cpuResponse.TotalCores
		response.TotalCpus += 1

		response.Cpus = append(response.Cpus, cpuResponse)
	}

	return response, nil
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
