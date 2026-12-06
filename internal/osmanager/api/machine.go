package api

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/utils/lsblk"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	linuxproc "github.com/c9s/goprocinfo/linux"
	"github.com/vishvananda/netlink"
)

type MachineServiceServer struct {
	osmanagerconnect.UnimplementedMachineServiceHandler
}

func NewMachineServiceServer() *MachineServiceServer {
	return &MachineServiceServer{}
}

func (s *MachineServiceServer) GetDisks(context.Context, *connect.Request[osmanager.GetDisksRequest]) (*connect.Response[osmanager.GetDisksResponse], error) {
	devices, err := lsblk.ListAllDevices()
	if err != nil {
		return nil, fmt.Errorf("listing block devices: %w", err)
	}

	result := &osmanager.GetDisksResponse{}

	for _, device := range devices {
		result.Disks = append(result.Disks, mapDisk(device))
	}

	return connect.NewResponse(result), nil
}

func mapDisk(device lsblk.Device) *osmanager.Disk {
	var children []*osmanager.Disk

	for _, child := range device.Children {
		children = append(children, mapDisk(child))
	}

	return &osmanager.Disk{
		Id:         device.ID,
		Serial:     device.Serial,
		Name:       device.Name,
		FsType:     device.FSType,
		Type:       device.Type,
		SizeBytes:  device.Size,
		Rotational: device.Rota,
		Children:   children,
	}
}

func (s *MachineServiceServer) GetPartitionTable(_ context.Context, _ *connect.Request[osmanager.GetPartitionTableRequest]) (*connect.Response[osmanager.GetPartitionTableResponse], error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *MachineServiceServer) PartitionDisk(_ context.Context, _ *connect.Request[osmanager.PartitionDiskRequest]) (*connect.Response[osmanager.PartitionDiskResponse], error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *MachineServiceServer) GetCpus(_ context.Context, _ *connect.Request[osmanager.GetCpusRequest]) (*connect.Response[osmanager.GetCpusResponse], error) {
	cpuInfo, err := linuxproc.ReadCPUInfo("/proc/cpuinfo")
	if err != nil {
		return nil, fmt.Errorf("reading cpu info: %w", err)
	}

	type CPUCoreInfo struct {
		CoreID  int64
		Threads uint64
	}

	type CPUInfo struct {
		PhysicalID int64
		Model      string
		Cores      map[int64]*CPUCoreInfo
	}

	cpus := make(map[int64]CPUInfo)

	for _, processor := range cpuInfo.Processors {
		cpu, ok := cpus[processor.PhysicalId]
		if !ok {
			cpu = CPUInfo{
				PhysicalID: processor.PhysicalId,
				Model:      processor.ModelName,
				Cores:      make(map[int64]*CPUCoreInfo),
			}

			cpus[processor.PhysicalId] = cpu
		}

		core, ok := cpu.Cores[processor.CoreId]
		if !ok {
			core = &CPUCoreInfo{
				CoreID: processor.CoreId,
			}
			cpu.Cores[processor.CoreId] = core
		}

		core.Threads++
	}

	response := &osmanager.GetCpusResponse{}

	response.Cpus = make([]*osmanager.Cpu, 0, len(cpus))
	for _, cpu := range cpus {
		cpuResponse := &osmanager.Cpu{
			SocketId: uint32(cpu.PhysicalID), //nolint:gosec // Socket ids are small non-negative kernel numbers.
			Model:    cpu.Model,
		}

		for _, core := range cpu.Cores {
			cpuResponse.TotalCores++
			cpuResponse.TotalThreads += uint32(core.Threads) //nolint:gosec // Thread counts per core are small.
		}

		response.TotalThreads += cpuResponse.TotalThreads
		response.TotalCores += cpuResponse.TotalCores
		response.TotalCpus++

		response.Cpus = append(response.Cpus, cpuResponse)
	}

	return connect.NewResponse(response), nil
}

func (s *MachineServiceServer) GetMemory(context.Context, *connect.Request[osmanager.GetMemoryRequest]) (*connect.Response[osmanager.GetMemoryResponse], error) {
	totalMemInfo, err := linuxproc.ReadMemInfo("/proc/meminfo")
	if err != nil {
		return nil, fmt.Errorf("reading total memory info: %w", err)
	}

	numaNodes := make([]*osmanager.NumaNode, 0)

	dirEntries, err := os.ReadDir("/sys/devices/system/node")
	if err != nil {
		return nil, fmt.Errorf("reading /sys/devices/system/node dir entries: %w", err)
	}

	for _, entry := range dirEntries {
		if !entry.IsDir() {
			continue
		}

		if !strings.HasPrefix(entry.Name(), "node") {
			continue
		}

		numaNodeMemInfoPath := fmt.Sprintf("/sys/devices/system/node/%s/meminfo", entry.Name())
		numaCPUListPath := fmt.Sprintf("/sys/devices/system/node/%s/cpulist", entry.Name())

		numaMemInfo, err := os.ReadFile(numaNodeMemInfoPath) //nolint:gosec // The path is a sysfs file of an enumerated numa node.
		if err != nil {
			return nil, fmt.Errorf("reading numa node %s meminfo: %w", entry.Name(), err)
		}

		name := strings.TrimPrefix(entry.Name(), "node")

		id, err := strconv.Atoi(name)
		if err != nil {
			return nil, fmt.Errorf("parsing numa node id: %w", err)
		}

		numaNode := &osmanager.NumaNode{
			Id: uint32(id), //nolint:gosec // Numa node ids are small non-negative kernel numbers.
		}

		memTotalLabel := fmt.Sprintf("Node %d MemTotal:", id)

		scanner := bufio.NewScanner(bytes.NewReader(numaMemInfo))
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, memTotalLabel) {
				valueRaw := strings.TrimSpace(strings.Split(line, ":")[1])
				valueParts := strings.Split(valueRaw, " ")

				valueString := valueParts[0]

				value, err := strconv.ParseUint(valueString, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("parsing numa node total memory: %w", err)
				}

				valueUnit := valueParts[1]
				if valueUnit != "kB" {
					return nil, fmt.Errorf("unsupported numa node total memory unit: %s", valueUnit)
				}

				totalBytes := value * 1024
				numaNode.TotalBytes = totalBytes

				break
			}
		}

		cpuListBytes, err := os.ReadFile(numaCPUListPath) //nolint:gosec // The path is a sysfs file of an enumerated numa node.
		if err != nil {
			return nil, fmt.Errorf("reading numa node %s cpulist: %w", entry.Name(), err)
		}

		cpuList := strings.Split(strings.TrimSpace(string(cpuListBytes)), ",")
		for _, cpus := range cpuList {
			parts := strings.Split(cpus, "-")

			start, err := strconv.ParseUint(parts[0], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("parsing numa node cpulist start: %w", err)
			}

			end, err := strconv.ParseUint(parts[1], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("parsing numa node cpulist end: %w", err)
			}

			for i := start; i <= end; i++ {
				numaNode.Cpus = append(numaNode.Cpus, uint32(i)) //nolint:gosec // Cpu ids are small non-negative kernel numbers.
			}
		}

		numaNodes = append(numaNodes, numaNode)
	}

	return connect.NewResponse(&osmanager.GetMemoryResponse{
		TotalBytes: totalMemInfo.MemTotal * 1024,
		SwapBytes:  totalMemInfo.SwapTotal * 1024,
		NumaNodes:  numaNodes,
	}), nil
}

func (s *MachineServiceServer) GetNetworkInterfaces(context.Context, *connect.Request[osmanager.GetNetworkInterfacesRequest]) (*connect.Response[osmanager.GetNetworkInterfacesResponse], error) {
	links, err := netlink.LinkList()
	if err != nil {
		return nil, fmt.Errorf("listing network interfaces: %w", err)
	}

	response := &osmanager.GetNetworkInterfacesResponse{}

	for _, link := range links {
		attrs := link.Attrs()

		if attrs == nil {
			continue
		}

		addrList, err := netlink.AddrList(link, netlink.FAMILY_ALL)
		if err != nil {
			return nil, fmt.Errorf("listing interface addresses: %w", err)
		}

		addrs := make([]string, 0, len(addrList))
		for _, addr := range addrList {
			addrs = append(addrs, addr.IPNet.String())
		}

		response.Interfaces = append(response.Interfaces, &osmanager.NetworkInterface{
			Name:       attrs.Name,
			MacAddress: attrs.HardwareAddr.String(),
			Up:         attrs.OperState == netlink.OperUp,
			Addresses:  addrs,
			Type:       link.Type(),
			Mtu:        uint32(attrs.MTU), //nolint:gosec // Interface MTUs are at most 65535.
		})
	}

	return connect.NewResponse(response), nil
}

func (s *MachineServiceServer) GetDevices(_ context.Context, _ *connect.Request[osmanager.GetDevicesRequest]) (*connect.Response[osmanager.GetDevicesResponse], error) {
	result := &osmanager.GetDevicesResponse{}

	pcieDevices, err := s.getPcieDevices()
	if err != nil {
		return nil, fmt.Errorf("getting pcie devices: %w", err)
	}

	result.Devices = append(result.Devices, pcieDevices...)

	return connect.NewResponse(result), nil
}

func (s *MachineServiceServer) getPcieDevices() ([]*osmanager.Device, error) {
	result := make([]*osmanager.Device, 0)

	pciDeviceDirPath := "/sys/bus/pci/devices"

	dirEntries, err := os.ReadDir(pciDeviceDirPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s dir entries: %w", pciDeviceDirPath, err)
	}

	for _, dirEntry := range dirEntries {
		address := dirEntry.Name()

		vendorID, err := os.ReadFile(fmt.Sprintf("%s/%s/vendor", pciDeviceDirPath, address))
		if err != nil {
			return nil, fmt.Errorf("reading %s/vendor: %w", pciDeviceDirPath, err)
		}

		deviceID, err := os.ReadFile(fmt.Sprintf("%s/%s/device", pciDeviceDirPath, address))
		if err != nil {
			return nil, fmt.Errorf("reading %s/device: %w", pciDeviceDirPath, err)
		}

		classID, err := os.ReadFile(fmt.Sprintf("%s/%s/class", pciDeviceDirPath, address))
		if err != nil {
			return nil, fmt.Errorf("reading %s/class: %w", pciDeviceDirPath, err)
		}

		vendorIDStr := strings.TrimSpace(string(vendorID))
		deviceIDStr := strings.TrimSpace(string(deviceID))
		classIDStr := strings.TrimSpace(string(classID))

		device := &osmanager.Device{
			Device: &osmanager.Device_Pcie{
				Pcie: &osmanager.PcieDevice{
					Address:  address,
					VendorId: vendorIDStr,
					DeviceId: deviceIDStr,
					ClassId:  classIDStr,
				},
			},
		}

		result = append(result, device)
	}

	return result, nil
}
