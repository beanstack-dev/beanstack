package commands

import (
	"beanstack/internal/storagemanager/models"
	"fmt"

	"connectrpc.com/connect"
)

func volumeServiceError(call string, err error) error {
	if connect.CodeOf(err) == connect.CodeUnavailable {
		return fmt.Errorf("%w: calling %s: %w", models.ErrVolumeServiceUnavailable, call, err)
	}

	return fmt.Errorf("calling %s: %w", call, err)
}
