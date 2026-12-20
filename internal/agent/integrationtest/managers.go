//go:build integration

package integrationtest

import (
	"beanstack/api/containermanager"
	"beanstack/api/containermanager/containermanagerconnect"
	"beanstack/api/microvmmanager"
	"beanstack/api/microvmmanager/microvmmanagerconnect"
	"beanstack/api/networkmanager"
	"beanstack/api/networkmanager/networkmanagerconnect"
	"beanstack/api/qemumanager"
	"beanstack/api/qemumanager/qemumanagerconnect"
	"beanstack/api/storagemanager"
	"beanstack/api/storagemanager/storagemanagerconnect"
	"beanstack/api/volumeservice"
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/agent/services"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

const (
	stopTimeout      = 5 * time.Second
	stopPollInterval = 5 * time.Millisecond
)

const (
	ConsolePort    = 7001
	RealizedVolume = "/volumes/realized"
)

type Manager string

const (
	ContainerManager Manager = "container manager"
	MicroVMManager   Manager = "microvm manager"
	QemuManager      Manager = "qemu manager"
	NetworkManager   Manager = "network manager"
	StorageManager   Manager = "storage manager"
	VolumeService    Manager = "volume service"
)

type ManagerCall struct {
	Manager   Manager
	Operation string
	Subject   string
}

type Managers struct {
	stop context.CancelFunc

	addresses map[Manager]string

	mutex     sync.Mutex
	calls     []ManagerCall
	refusals  map[Manager]error
	terminals services.TerminalService
}

func StartManagers(terminals services.TerminalService) (*Managers, error) {
	ctx, stop := context.WithCancel(context.Background())

	managers := &Managers{
		stop:      stop,
		addresses: map[Manager]string{},
		refusals:  map[Manager]error{},
		terminals: terminals,
	}

	servers := map[Manager]network.ConnectHandler{
		ContainerManager: network.NewConnectHandler(containermanagerconnect.NewContainerServiceHandler(&containerManagerService{managers: managers})),
		MicroVMManager:   network.NewConnectHandler(microvmmanagerconnect.NewMicroVmServiceHandler(&microVMManagerService{managers: managers})),
		QemuManager:      network.NewConnectHandler(qemumanagerconnect.NewQemuServiceHandler(&qemuManagerService{managers: managers})),
		NetworkManager:   network.NewConnectHandler(networkmanagerconnect.NewNetworkServiceHandler(&networkManagerService{managers: managers})),
		StorageManager:   network.NewConnectHandler(storagemanagerconnect.NewStorageServiceHandler(&storageManagerService{managers: managers})),
		VolumeService:    network.NewConnectHandler(volumeserviceconnect.NewVolumeServiceHandler(&volumeServiceService{managers: managers})),
	}

	for manager, handler := range servers {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			stop()

			return nil, fmt.Errorf("listening for the %s: %w", manager, err)
		}

		managers.addresses[manager] = "tcp://" + listener.Addr().String()

		network.ConnectServe(ctx, string(manager), listener, handler)
	}

	return managers, nil
}

func (m *Managers) Endpoints() services.Endpoints {
	return services.Endpoints{
		ContainerManagerAPI: m.addresses[ContainerManager],
		MicroVMManagerAPI:   m.addresses[MicroVMManager],
		QemuManagerAPI:      m.addresses[QemuManager],
		NetworkManagerAPI:   m.addresses[NetworkManager],
		StorageManagerAPI:   m.addresses[StorageManager],
		VolumeServiceAPI:    m.addresses[VolumeService],
	}
}

func (m *Managers) Stop() error {
	m.stop()

	for manager, address := range m.addresses {
		err := waitUntilRefusingConnections(manager, address)
		if err != nil {
			return err
		}
	}

	return nil
}

func waitUntilRefusingConnections(manager Manager, address string) error {
	hostPort := strings.TrimPrefix(address, "tcp://")

	for range int(stopTimeout / stopPollInterval) {
		connection, err := net.DialTimeout("tcp", hostPort, time.Second)
		if err != nil {
			return nil
		}

		_ = connection.Close()

		time.Sleep(stopPollInterval)
	}

	return fmt.Errorf("the %s still accepts connections after %s", manager, stopTimeout)
}

func (m *Managers) Calls() []ManagerCall {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	return append([]ManagerCall(nil), m.calls...)
}

func (m *Managers) CallsOf(manager Manager) []ManagerCall {
	var calls []ManagerCall

	for _, call := range m.Calls() {
		if call.Manager == manager {
			calls = append(calls, call)
		}
	}

	return calls
}

func (m *Managers) Refuse(manager Manager, err error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.refusals[manager] = err
}

func (m *Managers) answer(manager Manager, operation string, subject string) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.calls = append(m.calls, ManagerCall{Manager: manager, Operation: operation, Subject: subject})

	return m.refusals[manager]
}

func (m *Managers) startTerminal(id string) {
	instanceID, err := uuid.Parse(id)
	if err != nil {
		return
	}

	m.terminals.NotifyTerminalReady(instanceID, ConsolePort)
}

type containerManagerService struct {
	containermanagerconnect.UnimplementedContainerServiceHandler

	managers *Managers
}

func (s *containerManagerService) StartContainer(_ context.Context, req *connect.Request[containermanager.StartContainerRequest]) (*connect.Response[containermanager.StartContainerResponse], error) {
	return connect.NewResponse(&containermanager.StartContainerResponse{}), s.managers.answer(ContainerManager, "StartContainer", req.Msg.GetId())
}

func (s *containerManagerService) StopContainer(_ context.Context, req *connect.Request[containermanager.StopContainerRequest]) (*connect.Response[containermanager.StopContainerResponse], error) {
	return connect.NewResponse(&containermanager.StopContainerResponse{}), s.managers.answer(ContainerManager, "StopContainer", req.Msg.GetId())
}

func (s *containerManagerService) RestartContainer(_ context.Context, req *connect.Request[containermanager.RestartContainerRequest]) (*connect.Response[containermanager.RestartContainerResponse], error) {
	return connect.NewResponse(&containermanager.RestartContainerResponse{}), s.managers.answer(ContainerManager, "RestartContainer", req.Msg.GetId())
}

func (s *containerManagerService) DeleteContainer(_ context.Context, req *connect.Request[containermanager.DeleteContainerRequest]) (*connect.Response[containermanager.DeleteContainerResponse], error) {
	return connect.NewResponse(&containermanager.DeleteContainerResponse{}), s.managers.answer(ContainerManager, "DeleteContainer", req.Msg.GetId())
}

func (s *containerManagerService) StartTerminalServer(_ context.Context, req *connect.Request[containermanager.StartTerminalServerRequest]) (*connect.Response[containermanager.StartTerminalServerResponse], error) {
	err := s.managers.answer(ContainerManager, "StartTerminalServer", req.Msg.GetContainerId())
	if err == nil {
		s.managers.startTerminal(req.Msg.GetContainerId())
	}

	return connect.NewResponse(&containermanager.StartTerminalServerResponse{}), err
}

type microVMManagerService struct {
	microvmmanagerconnect.UnimplementedMicroVmServiceHandler

	managers *Managers
}

func (s *microVMManagerService) StartVM(_ context.Context, req *connect.Request[microvmmanager.StartVMRequest]) (*connect.Response[microvmmanager.StartVMResponse], error) {
	return connect.NewResponse(&microvmmanager.StartVMResponse{}), s.managers.answer(MicroVMManager, "StartVM", req.Msg.GetId())
}

func (s *microVMManagerService) StopVM(_ context.Context, req *connect.Request[microvmmanager.StopVMRequest]) (*connect.Response[microvmmanager.StopVMResponse], error) {
	return connect.NewResponse(&microvmmanager.StopVMResponse{}), s.managers.answer(MicroVMManager, "StopVM", req.Msg.GetId())
}

func (s *microVMManagerService) RestartVM(_ context.Context, req *connect.Request[microvmmanager.RestartVMRequest]) (*connect.Response[microvmmanager.RestartVMResponse], error) {
	return connect.NewResponse(&microvmmanager.RestartVMResponse{}), s.managers.answer(MicroVMManager, "RestartVM", req.Msg.GetId())
}

func (s *microVMManagerService) DeleteVM(_ context.Context, req *connect.Request[microvmmanager.DeleteVMRequest]) (*connect.Response[microvmmanager.DeleteVMResponse], error) {
	return connect.NewResponse(&microvmmanager.DeleteVMResponse{}), s.managers.answer(MicroVMManager, "DeleteVM", req.Msg.GetId())
}

func (s *microVMManagerService) StartTerminalServer(_ context.Context, req *connect.Request[microvmmanager.StartTerminalServerRequest]) (*connect.Response[microvmmanager.StartTerminalServerResponse], error) {
	err := s.managers.answer(MicroVMManager, "StartTerminalServer", req.Msg.GetVmId())
	if err == nil {
		s.managers.startTerminal(req.Msg.GetVmId())
	}

	return connect.NewResponse(&microvmmanager.StartTerminalServerResponse{}), err
}

type qemuManagerService struct {
	qemumanagerconnect.UnimplementedQemuServiceHandler

	managers *Managers
}

func (s *qemuManagerService) StartVM(_ context.Context, req *connect.Request[qemumanager.StartVMRequest]) (*connect.Response[qemumanager.StartVMResponse], error) {
	return connect.NewResponse(&qemumanager.StartVMResponse{}), s.managers.answer(QemuManager, "StartVM", req.Msg.GetId())
}

func (s *qemuManagerService) StopVM(_ context.Context, req *connect.Request[qemumanager.StopVMRequest]) (*connect.Response[qemumanager.StopVMResponse], error) {
	return connect.NewResponse(&qemumanager.StopVMResponse{}), s.managers.answer(QemuManager, "StopVM", req.Msg.GetId())
}

func (s *qemuManagerService) RestartVM(_ context.Context, req *connect.Request[qemumanager.RestartVMRequest]) (*connect.Response[qemumanager.RestartVMResponse], error) {
	return connect.NewResponse(&qemumanager.RestartVMResponse{}), s.managers.answer(QemuManager, "RestartVM", req.Msg.GetId())
}

func (s *qemuManagerService) DeleteVM(_ context.Context, req *connect.Request[qemumanager.DeleteVMRequest]) (*connect.Response[qemumanager.DeleteVMResponse], error) {
	return connect.NewResponse(&qemumanager.DeleteVMResponse{}), s.managers.answer(QemuManager, "DeleteVM", req.Msg.GetId())
}

func (s *qemuManagerService) StartTerminalServer(_ context.Context, req *connect.Request[qemumanager.StartTerminalServerRequest]) (*connect.Response[qemumanager.StartTerminalServerResponse], error) {
	err := s.managers.answer(QemuManager, "StartTerminalServer", req.Msg.GetVmId())
	if err == nil {
		s.managers.startTerminal(req.Msg.GetVmId())
	}

	return connect.NewResponse(&qemumanager.StartTerminalServerResponse{}), err
}

type networkManagerService struct {
	networkmanagerconnect.UnimplementedNetworkServiceHandler

	managers *Managers
}

func (s *networkManagerService) RemoveAdapter(_ context.Context, req *connect.Request[networkmanager.RemoveAdapterRequest]) (*connect.Response[networkmanager.RemoveAdapterResponse], error) {
	return connect.NewResponse(&networkmanager.RemoveAdapterResponse{}), s.managers.answer(NetworkManager, "RemoveAdapter", req.Msg.GetAdapterKey())
}

func (s *networkManagerService) DetachInstanceAdapters(_ context.Context, req *connect.Request[networkmanager.DetachInstanceAdaptersRequest]) (*connect.Response[networkmanager.DetachInstanceAdaptersResponse], error) {
	return connect.NewResponse(&networkmanager.DetachInstanceAdaptersResponse{}), s.managers.answer(NetworkManager, "DetachInstanceAdapters", req.Msg.GetInstanceId())
}

type storageManagerService struct {
	storagemanagerconnect.UnimplementedStorageServiceHandler

	managers *Managers
}

func (s *storageManagerService) RealizeVolume(_ context.Context, req *connect.Request[storagemanager.RealizeVolumeRequest]) (*connect.Response[storagemanager.RealizeVolumeResponse], error) {
	return connect.NewResponse(&storagemanager.RealizeVolumeResponse{Path: RealizedVolume}), s.managers.answer(StorageManager, "RealizeVolume", req.Msg.GetVolumeId())
}

type volumeServiceService struct {
	volumeserviceconnect.UnimplementedVolumeServiceHandler

	managers *Managers
}

func (s *volumeServiceService) CreateVolume(_ context.Context, req *connect.Request[volumeservice.CreateVolumeRequest]) (*connect.Response[volumeservice.CreateVolumeResponse], error) {
	return connect.NewResponse(&volumeservice.CreateVolumeResponse{}), s.managers.answer(VolumeService, "CreateVolume", req.Msg.GetId())
}

func (s *volumeServiceService) DeleteVolume(_ context.Context, req *connect.Request[volumeservice.DeleteVolumeRequest]) (*connect.Response[volumeservice.DeleteVolumeResponse], error) {
	return connect.NewResponse(&volumeservice.DeleteVolumeResponse{}), s.managers.answer(VolumeService, "DeleteVolume", req.Msg.GetId())
}
