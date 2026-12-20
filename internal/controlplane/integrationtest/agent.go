//go:build integration

package integrationtest

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/supervisor"
	"beanstack/api/supervisor/supervisorconnect"
	"beanstack/api/types"
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"

	"connectrpc.com/connect"
)

const (
	ConsolePort                 = 7001
	AgentMachineID              = "agent-machine"
	AgentCertificateFingerprint = "0a0b0c"
)

type AgentCall struct {
	Operation string
	Subject   string
	Volumes   []*types.VmVolumeInfo
}

type Agent struct {
	server *httptest.Server

	mutex               sync.Mutex
	calls               []AgentCall
	refusal             error
	sqlResult           *types.SqlResult
	bootstrapResponse   *supervisor.BootstrapBeanstackResponse
	confirmedBootstraps int
}

func newAgent() *Agent {
	instance := &Agent{
		sqlResult: &types.SqlResult{Result: &types.SqlResult_Success{Success: &types.SqlResultSuccess{}}},
		bootstrapResponse: &supervisor.BootstrapBeanstackResponse{
			NodeRootCertFingerprint: AgentCertificateFingerprint,
			MachineId:               AgentMachineID,
			Arch:                    "x86_64",
			MachineSpec:             &types.MachineSpec{CpuCores: 8, RamBytes: 16 << 30, DiskBytes: 200 << 30},
			MgmtPort:                4547,
			HealthPort:              4548,
		},
	}

	mux := http.NewServeMux()

	for _, mount := range []func() (string, http.Handler){
		func() (string, http.Handler) {
			return managementconnect.NewVmServiceHandler(&vmService{agent: instance})
		},
		func() (string, http.Handler) {
			return managementconnect.NewMicroVmServiceHandler(&microVMService{agent: instance})
		},
		func() (string, http.Handler) {
			return managementconnect.NewContainerServiceHandler(&containerService{agent: instance})
		},
		func() (string, http.Handler) {
			return managementconnect.NewNodeServiceHandler(&nodeService{agent: instance})
		},
		func() (string, http.Handler) {
			return supervisorconnect.NewBootstrapServiceHandler(&bootstrapService{agent: instance})
		},
	} {
		path, handler := mount()
		mux.Handle(path, handler)
	}

	instance.server = httptest.NewUnstartedServer(mux)
	instance.server.EnableHTTP2 = true
	instance.server.StartTLS()

	return instance
}

func (a *Agent) Port() int {
	return a.server.Listener.Addr().(*net.TCPAddr).Port
}

func (a *Agent) Stop() {
	a.server.Close()
}

func (a *Agent) Calls() []AgentCall {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	return append([]AgentCall(nil), a.calls...)
}

func (a *Agent) ConfirmedBootstraps() int {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	return a.confirmedBootstraps
}

func (a *Agent) Refuse(err error) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.refusal = err
}

func (a *Agent) AnswerSQLWith(result *types.SqlResult) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.sqlResult = result
}

func (a *Agent) record(operation string, subject string, volumes []*types.VmVolumeInfo) error {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.calls = append(a.calls, AgentCall{Operation: operation, Subject: subject, Volumes: volumes})

	if a.refusal != nil {
		return connect.NewError(connect.CodeInternal, a.refusal)
	}

	return nil
}

func (a *Agent) answerSQL() *types.SqlResult {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	return a.sqlResult
}

type vmService struct {
	managementconnect.UnimplementedVmServiceHandler

	agent *Agent
}

func (s *vmService) StartVM(_ context.Context, request *connect.Request[agent.StartVMRequest]) (*connect.Response[agent.StartVMResponse], error) {
	return connect.NewResponse(&agent.StartVMResponse{}), s.agent.record("vm.start", request.Msg.GetVmId(), request.Msg.GetVolumes())
}

func (s *vmService) StopVM(_ context.Context, request *connect.Request[agent.StopVMRequest]) (*connect.Response[agent.StopVMResponse], error) {
	return connect.NewResponse(&agent.StopVMResponse{}), s.agent.record("vm.stop", request.Msg.GetVmId(), nil)
}

func (s *vmService) RestartVM(_ context.Context, request *connect.Request[agent.RestartVMRequest]) (*connect.Response[agent.RestartVMResponse], error) {
	return connect.NewResponse(&agent.RestartVMResponse{}), s.agent.record("vm.restart", request.Msg.GetVmId(), nil)
}

func (s *vmService) DeleteVM(_ context.Context, request *connect.Request[agent.DeleteVMRequest]) (*connect.Response[agent.DeleteVMResponse], error) {
	return connect.NewResponse(&agent.DeleteVMResponse{}), s.agent.record("vm.delete", request.Msg.GetVmId(), nil)
}

func (s *vmService) OpenSerialConsole(_ context.Context, request *connect.Request[agent.OpenVmSerialConsoleRequest]) (*connect.Response[agent.OpenVmSerialConsoleResponse], error) {
	return connect.NewResponse(&agent.OpenVmSerialConsoleResponse{Port: ConsolePort}), s.agent.record("vm.console", request.Msg.GetInstanceId(), nil)
}

type microVMService struct {
	managementconnect.UnimplementedMicroVmServiceHandler

	agent *Agent
}

func (s *microVMService) StartMicroVM(_ context.Context, request *connect.Request[agent.StartMicroVMRequest]) (*connect.Response[agent.StartMicroVMResponse], error) {
	return connect.NewResponse(&agent.StartMicroVMResponse{}), s.agent.record("microvm.start", request.Msg.GetMicroVmId(), request.Msg.GetVolumes())
}

func (s *microVMService) StopMicroVM(_ context.Context, request *connect.Request[agent.StopMicroVMRequest]) (*connect.Response[agent.StopMicroVMResponse], error) {
	return connect.NewResponse(&agent.StopMicroVMResponse{}), s.agent.record("microvm.stop", request.Msg.GetMicroVmId(), nil)
}

func (s *microVMService) RestartMicroVM(_ context.Context, request *connect.Request[agent.RestartMicroVMRequest]) (*connect.Response[agent.RestartMicroVMResponse], error) {
	return connect.NewResponse(&agent.RestartMicroVMResponse{}), s.agent.record("microvm.restart", request.Msg.GetMicroVmId(), nil)
}

func (s *microVMService) DeleteMicroVM(_ context.Context, request *connect.Request[agent.DeleteMicroVMRequest]) (*connect.Response[agent.DeleteMicroVMResponse], error) {
	return connect.NewResponse(&agent.DeleteMicroVMResponse{}), s.agent.record("microvm.delete", request.Msg.GetMicroVmId(), nil)
}

func (s *microVMService) OpenSerialConsole(_ context.Context, request *connect.Request[agent.OpenMicrovmSerialConsoleRequest]) (*connect.Response[agent.OpenMicrovmSerialConsoleResponse], error) {
	return connect.NewResponse(&agent.OpenMicrovmSerialConsoleResponse{Port: ConsolePort}), s.agent.record("microvm.console", request.Msg.GetInstanceId(), nil)
}

type containerService struct {
	managementconnect.UnimplementedContainerServiceHandler

	agent *Agent
}

func (s *containerService) StartContainer(_ context.Context, request *connect.Request[agent.StartContainerRequest]) (*connect.Response[agent.StartContainerResponse], error) {
	return connect.NewResponse(&agent.StartContainerResponse{}), s.agent.record("container.start", request.Msg.GetContainerId(), request.Msg.GetVolumes())
}

func (s *containerService) StopContainer(_ context.Context, request *connect.Request[agent.StopContainerRequest]) (*connect.Response[agent.StopContainerResponse], error) {
	return connect.NewResponse(&agent.StopContainerResponse{}), s.agent.record("container.stop", request.Msg.GetContainerId(), nil)
}

func (s *containerService) RestartContainer(_ context.Context, request *connect.Request[agent.RestartContainerRequest]) (*connect.Response[agent.RestartContainerResponse], error) {
	return connect.NewResponse(&agent.RestartContainerResponse{}), s.agent.record("container.restart", request.Msg.GetContainerId(), nil)
}

func (s *containerService) DeleteContainer(_ context.Context, request *connect.Request[agent.DeleteContainerRequest]) (*connect.Response[agent.DeleteContainerResponse], error) {
	return connect.NewResponse(&agent.DeleteContainerResponse{}), s.agent.record("container.delete", request.Msg.GetContainerId(), nil)
}

func (s *containerService) OpenSerialConsole(_ context.Context, request *connect.Request[agent.OpenContainerConsoleRequest]) (*connect.Response[agent.OpenContainerConsoleResponse], error) {
	return connect.NewResponse(&agent.OpenContainerConsoleResponse{Port: ConsolePort}), s.agent.record("container.console", request.Msg.GetInstanceId(), nil)
}

type nodeService struct {
	managementconnect.UnimplementedNodeServiceHandler

	agent *Agent
}

func (s *nodeService) ExecSQL(_ context.Context, request *connect.Request[agent.ExecSQLRequest]) (*connect.Response[agent.ExecSQLResponse], error) {
	err := s.agent.record("node.sql", request.Msg.GetQuery().GetQuery(), nil)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&agent.ExecSQLResponse{Result: s.agent.answerSQL()}), nil
}

type bootstrapService struct {
	supervisorconnect.UnimplementedBootstrapServiceHandler

	agent *Agent
}

func (s *bootstrapService) BootstrapBeanstack(_ context.Context, request *connect.Request[supervisor.BootstrapBeanstackRequest]) (*connect.Response[supervisor.BootstrapBeanstackResponse], error) {
	err := s.agent.record("bootstrap.join", request.Msg.GetControlPlaneAddress(), nil)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(s.agent.bootstrapResponse), nil
}

func (s *bootstrapService) ConfirmBootstrap(_ context.Context, _ *connect.Request[supervisor.ConfirmBootstrapRequest]) (*connect.Response[supervisor.ConfirmBootstrapResponse], error) {
	s.agent.mutex.Lock()
	defer s.agent.mutex.Unlock()

	s.agent.confirmedBootstraps++

	return connect.NewResponse(&supervisor.ConfirmBootstrapResponse{}), nil
}

type TLSProvider struct {
	roots *x509.CertPool

	mutex        sync.Mutex
	fingerprints [][]byte
	unverified   int
}

func newTLSProvider() *TLSProvider {
	return &TLSProvider{roots: x509.NewCertPool()}
}

func (p *TLSProvider) trust(certificate *x509.Certificate) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	p.roots.AddCert(certificate)
}

func (p *TLSProvider) FingerprintsUsed() [][]byte {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	return append([][]byte(nil), p.fingerprints...)
}

func (p *TLSProvider) UnverifiedUsed() int {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	return p.unverified
}

func (p *TLSProvider) clientConfig() *tls.Config {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	return &tls.Config{RootCAs: p.roots, ServerName: "example.com", MinVersion: tls.VersionTLS13}
}

func (p *TLSProvider) ServerConfig() *tls.Config {
	return nil
}

func (p *TLSProvider) ClientConfig(_ string) *tls.Config {
	return p.clientConfig()
}

func (p *TLSProvider) ClientConfigWithFingerprint(_ string, fingerprint []byte) *tls.Config {
	p.mutex.Lock()
	p.fingerprints = append(p.fingerprints, fingerprint)
	p.mutex.Unlock()

	return p.clientConfig()
}

func (p *TLSProvider) ClientConfigWithoutVerify(_ string) *tls.Config {
	p.mutex.Lock()
	p.unverified++
	p.mutex.Unlock()

	return p.clientConfig()
}

func (p *TLSProvider) ReloadCertificateAndKey() error {
	return nil
}

func (p *TLSProvider) GetRootCertificateFingerprint() []byte {
	return []byte{0xc0, 0x17}
}
