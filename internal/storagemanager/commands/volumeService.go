package commands

import (
	"beanstack/internal/storagemanager/models"
	"fmt"

	"connectrpc.com/connect"
)

func volumeServiceError(call string, err error) error {
	switch connect.CodeOf(err) {
	case connect.CodeUnavailable:
		return fmt.Errorf("%w: calling %s: %w", models.ErrVolumeServiceUnavailable, call, err)

	case connect.CodeNotFound:
		return fmt.Errorf("%w: calling %s: %w", models.ErrVolumeNotFound, call, err)

	default:
		return fmt.Errorf("calling %s: %w", call, err)
	}
}
