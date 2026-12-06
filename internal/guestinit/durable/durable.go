package durable

import (
	"errors"
	"fmt"
	"os"
	"path"
)

func WriteFile(filePath string, content []byte, mode os.FileMode) error {
	file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode) //nolint:gosec // Callers pass fixed provisioning paths.
	if err != nil {
		return fmt.Errorf("opening %s: %w", filePath, err)
	}

	_, err = file.Write(content)
	if err != nil {
		return errors.Join(fmt.Errorf("writing %s: %w", filePath, err), file.Close())
	}

	err = file.Chmod(mode)
	if err != nil {
		return errors.Join(fmt.Errorf("setting mode on %s: %w", filePath, err), file.Close())
	}

	err = file.Sync()
	if err != nil {
		return errors.Join(fmt.Errorf("syncing %s: %w", filePath, err), file.Close())
	}

	err = file.Close()
	if err != nil {
		return fmt.Errorf("closing %s: %w", filePath, err)
	}

	return SyncDirectory(path.Dir(filePath))
}

func SyncDirectory(directory string) error {
	handle, err := os.Open(directory) //nolint:gosec // Callers pass fixed provisioning paths.
	if err != nil {
		return fmt.Errorf("opening %s: %w", directory, err)
	}

	err = handle.Sync()
	if err != nil {
		return errors.Join(fmt.Errorf("syncing %s: %w", directory, err), handle.Close())
	}

	err = handle.Close()
	if err != nil {
		return fmt.Errorf("closing %s: %w", directory, err)
	}

	return nil
}
