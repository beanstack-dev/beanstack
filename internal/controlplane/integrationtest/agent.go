//go:build integration

package integrationtest

import (
	"beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type StartedInstance struct {
	Kind       models.InstanceKind
	InstanceID uuid.UUID
}

type Agent struct {
	managementconnect.UnimplementedVmServiceHandler

	server   *http.Server
	address  string
	mutex    sync.Mutex
	started  []StartedInstance
	startErr error
}

func startAgent() (*Agent, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening: %w", err)
	}

	agent := &Agent{address: listener.Addr().String()}

	mux := http.NewServeMux()
	mux.Handle(managementconnect.NewVmServiceHandler(agent))

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	agent.server = &http.Server{Handler: mux, Protocols: &protocols, ReadHeaderTimeout: time.Minute}

	go func() {
		_ = agent.server.Serve(listener)
	}()

	return agent, nil
}

func (a *Agent) StartVM(_ context.Context, request *connect.Request[management.StartVMRequest]) (*connect.Response[management.StartVMResponse], error) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	if a.startErr != nil {
		return nil, connect.NewError(connect.CodeInternal, a.startErr)
	}

	instanceID, err := uuid.Parse(request.Msg.GetVmId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	a.started = append(a.started, StartedInstance{Kind: models.InstanceKindVM, InstanceID: instanceID})

	return connect.NewResponse(&management.StartVMResponse{}), nil
}

func (a *Agent) RefuseToStart(err error) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.startErr = err
}

func (a *Agent) Started() []StartedInstance {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	return append([]StartedInstance(nil), a.started...)
}

func (a *Agent) connect() (*network.ConnectConn, error) {
	return network.NewConnectConn(a.address, nil)
}

func (a *Agent) close() error {
	return a.server.Close()
}
