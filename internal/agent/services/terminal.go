package services

import (
	"sync"

	"github.com/google/uuid"
)

type WaitForTerminalReadyResponse struct {
}

type TerminalService interface {
	NotifyTerminalReady(instanceId uuid.UUID)
	WaitForTerminalReady(instanceId uuid.UUID) (WaitForTerminalReadyResponse, error)
}

type terminalService struct {
	mu       sync.Mutex
	channels map[uuid.UUID]chan struct{}
}

func NewTerminalService() TerminalService {
	return &terminalService{
		channels: make(map[uuid.UUID]chan struct{}),
	}
}

func (t *terminalService) NotifyTerminalReady(instanceId uuid.UUID) {
	t.mu.Lock()
	defer t.mu.Unlock()

	channel, ok := t.channels[instanceId]
	if ok {
		close(channel)
		delete(t.channels, instanceId)
	}
}

func (t *terminalService) getOrCreateChannel(instanceId uuid.UUID) chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()

	channel, ok := t.channels[instanceId]
	if !ok {
		channel = make(chan struct{})
		t.channels[instanceId] = channel
	}

	return channel
}

func (t *terminalService) WaitForTerminalReady(instanceId uuid.UUID) (WaitForTerminalReadyResponse, error) {
	channel := t.getOrCreateChannel(instanceId)
	<-channel // wait for channel to be closed
	return WaitForTerminalReadyResponse{}, nil
}
