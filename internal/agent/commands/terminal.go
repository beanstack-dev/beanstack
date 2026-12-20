package commands

import (
	"beanstack/internal/agent/services"
	"context"

	"github.com/google/uuid"
)

type NotifyTerminalServerStartedCommand struct {
	InstanceID uuid.UUID
	Port       int
}

type NotifyTerminalServerStartedResult struct{}

type NotifyTerminalServerStartedHandler struct {
	terminalService services.TerminalService
}

func NewNotifyTerminalServerStartedHandler(terminalService services.TerminalService) *NotifyTerminalServerStartedHandler {
	return &NotifyTerminalServerStartedHandler{
		terminalService: terminalService,
	}
}

func (h *NotifyTerminalServerStartedHandler) Handle(_ context.Context, command NotifyTerminalServerStartedCommand) (NotifyTerminalServerStartedResult, error) {
	h.terminalService.NotifyTerminalReady(command.InstanceID, command.Port)

	return NotifyTerminalServerStartedResult{}, nil
}
