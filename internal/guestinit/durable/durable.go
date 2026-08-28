package durable

import (
	"fmt"
	"os"
	"path"
)

func WriteFile(filePath string, content []byte, mode os.FileMode) error {
	file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("opening %s: %w", filePath, err)
	}

	_, err = file.Write(content)
	if err != nil {
		file.Close()
		return fmt.Errorf("writing %s: %w", filePath, err)
	}

	err = file.Chmod(mode)
	if err != nil {
		file.Close()
		return fmt.Errorf("setting mode on %s: %w", filePath, err)
	}

	err = file.Sync()
	if err != nil {
		file.Close()
		return fmt.Errorf("syncing %s: %w", filePath, err)
	}

	err = file.Close()
	if err != nil {
		return fmt.Errorf("closing %s: %w", filePath, err)
	}

	return SyncDirectory(path.Dir(filePath))
}

func SyncDirectory(directory string) error {
	handle, err := os.Open(directory)
	if err != nil {
		return fmt.Errorf("opening %s: %w", directory, err)
	}
	defer handle.Close()

	err = handle.Sync()
	if err != nil {
		return fmt.Errorf("syncing %s: %w", directory, err)
	}

	return nil
}
