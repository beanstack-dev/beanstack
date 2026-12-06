package services

import (
	"sync"

	"github.com/google/uuid"
)

type WaitForTerminalReadyResponse struct {
	Port int
}

type TerminalService interface {
	NotifyTerminalReady(instanceID uuid.UUID, port int)
	WaitForTerminalReady(instanceID uuid.UUID) chan WaitForTerminalReadyResponse
}

type terminalService struct {
	mu       sync.Mutex
	channels map[uuid.UUID][]chan WaitForTerminalReadyResponse
}

func NewTerminalService() TerminalService {
	return &terminalService{
		channels: make(map[uuid.UUID][]chan WaitForTerminalReadyResponse),
	}
}

func (t *terminalService) NotifyTerminalReady(instanceID uuid.UUID, port int) {
	t.mu.Lock()

	channels, ok := t.channels[instanceID]
	if !ok {
		t.mu.Unlock()
		return
	}

	delete(t.channels, instanceID)
	t.mu.Unlock()

	for _, ch := range channels {
		ch <- WaitForTerminalReadyResponse{
			Port: port,
		}

		close(ch)
	}
}

func (t *terminalService) WaitForTerminalReady(instanceID uuid.UUID) chan WaitForTerminalReadyResponse {
	// make a buffered channel, so we don't potentially hang in NotifyTerminalReady if consumers are slow
	channel := make(chan WaitForTerminalReadyResponse, 1)

	t.mu.Lock()
	defer t.mu.Unlock()

	if _, ok := t.channels[instanceID]; !ok {
		t.channels[instanceID] = make([]chan WaitForTerminalReadyResponse, 0)
	}

	t.channels[instanceID] = append(t.channels[instanceID], channel)

	return channel
}
