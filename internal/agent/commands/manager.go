package commands

import (
	"beanstack/internal/agent/models"
	"fmt"

	"connectrpc.com/connect"
)

func managerError(call string, err error) error {
	if connect.CodeOf(err) == connect.CodeUnavailable {
		return fmt.Errorf("%w: calling %s: %w", models.ErrManagerUnavailable, call, err)
	}

	return fmt.Errorf("calling %s: %w", call, err)
}
