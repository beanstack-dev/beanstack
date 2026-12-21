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
	"net/http"
	"net/http/httptest"
	"sync"

	"connectrpc.com/connect"
	"github.com/google/uuid"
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
	servers   []*httptest.Server
	addresses map[Manager]string

	mutex     sync.Mutex
	calls     []ManagerCall
	refusals  map[Manager]error
	terminals services.TerminalService

	containerMounts []*containermanager.VolumeMount
	microVMVolumes  []*microvmmanager.VolumeInfo
	createdVolumes  []*volumeservice.CreateVolumeRequest
	deletedVolumes  []*volumeservice.DeleteVolumeRequest
}

func StartManagers(terminals services.TerminalService) *Managers {
	managers := &Managers{
		addresses: map[Manager]string{},
		refusals:  map[Manager]error{},
		terminals: terminals,
	}

	handlers := map[Manager]network.ConnectHandler{
		ContainerManager: network.NewConnectHandler(containermanagerconnect.NewContainerServiceHandler(&containerManagerService{managers: managers})),
		MicroVMManager:   network.NewConnectHandler(microvmmanagerconnect.NewMicroVmServiceHandler(&microVMManagerService{managers: managers})),
		QemuManager:      network.NewConnectHandler(qemumanagerconnect.NewQemuServiceHandler(&qemuManagerService{managers: managers})),
		NetworkManager:   network.NewConnectHandler(networkmanagerconnect.NewNetworkServiceHandler(&networkManagerService{managers: managers})),
		StorageManager:   network.NewConnectHandler(storagemanagerconnect.NewStorageServiceHandler(&storageManagerService{managers: managers})),
		VolumeService:    network.NewConnectHandler(volumeserviceconnect.NewVolumeServiceHandler(&fakeVolumeService{managers: managers})),
	}

	for manager, handler := range handlers {
		server := newManagerServer(handler)

		managers.servers = append(managers.servers, server)
		managers.addresses[manager] = "tcp://" + server.Listener.Addr().String()
	}

	return managers
}

func newManagerServer(handler network.ConnectHandler) *httptest.Server {
	mux := http.NewServeMux()
	mux.Handle(handler.Path, handler.Handler)

	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	server := httptest.NewUnstartedServer(mux)
	server.Config.Protocols = &protocols
	server.Start()

	return server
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

func (m *Managers) Stop() {
	for _, server := range m.servers {
		server.Close()
	}
}

func (m *Managers) Calls() []ManagerCall {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	return append([]ManagerCall(nil), m.calls...)
}

func (m *Managers) ContainerMounts() []*containermanager.VolumeMount {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	return append([]*containermanager.VolumeMount(nil), m.containerMounts...)
}

func (m *Managers) MicroVMVolumes() []*microvmmanager.VolumeInfo {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	return append([]*microvmmanager.VolumeInfo(nil), m.microVMVolumes...)
}

func (m *Managers) recordMicroVMVolumes(volumes []*microvmmanager.VolumeInfo) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.microVMVolumes = append(m.microVMVolumes, volumes...)
}

func (m *Managers) CreatedVolumes() []*volumeservice.CreateVolumeRequest {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	return append([]*volumeservice.CreateVolumeRequest(nil), m.createdVolumes...)
}

func (m *Managers) DeletedVolumes() []*volumeservice.DeleteVolumeRequest {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	return append([]*volumeservice.DeleteVolumeRequest(nil), m.deletedVolumes...)
}

func (m *Managers) recordCreatedVolume(request *volumeservice.CreateVolumeRequest) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.createdVolumes = append(m.createdVolumes, request)
}

func (m *Managers) recordDeletedVolume(request *volumeservice.DeleteVolumeRequest) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.deletedVolumes = append(m.deletedVolumes, request)
}

func (m *Managers) recordContainerMounts(mounts []*containermanager.VolumeMount) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.containerMounts = append(m.containerMounts, mounts...)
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

func (m *Managers) startTerminal(id string) error {
	instanceID, err := uuid.Parse(id)
	if err != nil {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("parsing the instance id %q: %w", id, err))
	}

	m.terminals.NotifyTerminalReady(instanceID, ConsolePort)

	return nil
}

type containerManagerService struct {
	containermanagerconnect.UnimplementedContainerServiceHandler

	managers *Managers
}

func (s *containerManagerService) StartContainer(_ context.Context, req *connect.Request[containermanager.StartContainerRequest]) (*connect.Response[containermanager.StartContainerResponse], error) {
	s.managers.recordContainerMounts(req.Msg.GetMounts())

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
		err = s.managers.startTerminal(req.Msg.GetContainerId())
	}

	return connect.NewResponse(&containermanager.StartTerminalServerResponse{}), err
}

type microVMManagerService struct {
	microvmmanagerconnect.UnimplementedMicroVmServiceHandler

	managers *Managers
}

func (s *microVMManagerService) StartVM(_ context.Context, req *connect.Request[microvmmanager.StartVMRequest]) (*connect.Response[microvmmanager.StartVMResponse], error) {
	s.managers.recordMicroVMVolumes(req.Msg.GetVolumes())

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
		err = s.managers.startTerminal(req.Msg.GetVmId())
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
		err = s.managers.startTerminal(req.Msg.GetVmId())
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

type fakeVolumeService struct {
	volumeserviceconnect.UnimplementedVolumeServiceHandler

	managers *Managers
}

func (s *fakeVolumeService) CreateVolume(_ context.Context, req *connect.Request[volumeservice.CreateVolumeRequest]) (*connect.Response[volumeservice.CreateVolumeResponse], error) {
	s.managers.recordCreatedVolume(req.Msg)

	return connect.NewResponse(&volumeservice.CreateVolumeResponse{}), s.managers.answer(VolumeService, "CreateVolume", req.Msg.GetId())
}

func (s *fakeVolumeService) DeleteVolume(_ context.Context, req *connect.Request[volumeservice.DeleteVolumeRequest]) (*connect.Response[volumeservice.DeleteVolumeResponse], error) {
	s.managers.recordDeletedVolume(req.Msg)

	return connect.NewResponse(&volumeservice.DeleteVolumeResponse{}), s.managers.answer(VolumeService, "DeleteVolume", req.Msg.GetId())
}
