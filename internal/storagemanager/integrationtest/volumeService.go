//go:build integration

package integrationtest

import (
	"beanstack/api/volumeservice"
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/storagemanager/services"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"

	"connectrpc.com/connect"
)

const VolumePath = "/volumes/realized"

type VolumeService struct {
	volumeserviceconnect.UnimplementedVolumeServiceHandler

	server *httptest.Server

	mutex    sync.Mutex
	refusal  error
	requests []*volumeservice.GetVolumeRequest
}

func StartVolumeService() *VolumeService {
	volumeService := &VolumeService{}

	mux := http.NewServeMux()
	mux.Handle(volumeserviceconnect.NewVolumeServiceHandler(volumeService))

	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	volumeService.server = httptest.NewUnstartedServer(mux)
	volumeService.server.Config.Protocols = &protocols
	volumeService.server.Start()

	return volumeService
}

func (s *VolumeService) Endpoints() services.Endpoints {
	return services.Endpoints{VolumeServiceAPI: "tcp://" + s.server.Listener.Addr().String()}
}

func (s *VolumeService) Stop() {
	s.server.Close()
}

func (s *VolumeService) Refuse(refusal error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.refusal = refusal
}

func (s *VolumeService) RequestedVolumes() []*volumeservice.GetVolumeRequest {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	return append([]*volumeservice.GetVolumeRequest(nil), s.requests...)
}

func (s *VolumeService) GetVolume(_ context.Context, req *connect.Request[volumeservice.GetVolumeRequest]) (*connect.Response[volumeservice.GetVolumeResponse], error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.requests = append(s.requests, req.Msg)

	return connect.NewResponse(&volumeservice.GetVolumeResponse{Path: VolumePath}), s.refusal
}
