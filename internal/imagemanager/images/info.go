package images

import (
	"beanstack/internal/utils/files"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"time"
)

type Info struct {
	Version    string    `json:"version"`
	SourceType string    `json:"sourceType"`
	SourceRef  string    `json:"sourceRef"`
	CreatedAt  time.Time `json:"createdAt"`
}

func IsCompleted(artifactPath string) (bool, error) {
	exists, err := files.Exists(path.Join(artifactPath, "completed.json"))
	if err != nil {
		return false, fmt.Errorf("checking if completed marker exists: %w", err)
	}

	return exists, nil
}

func MarkCompleted(artifactPath string, source Source) error {
	completedPath := path.Join(artifactPath, "completed.json")
	tmpPath := completedPath + ".tmp"

	info := Info{
		Version:    "1",
		SourceType: source.GetSourceType(),
		SourceRef:  source.GetRef(),
		CreatedAt:  time.Now(),
	}

	jsonBytes, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("marshaling info: %w", err)
	}

	err = os.WriteFile(tmpPath, jsonBytes, 0644)
	if err != nil {
		return fmt.Errorf("writing completed marker: %w", err)
	}

	err = os.Rename(tmpPath, completedPath)
	if err != nil {
		return fmt.Errorf("renaming completed marker: %w", err)
	}

	err = os.Remove(tmpPath)
	if err != nil {
		return fmt.Errorf("removing temp file: %w", err)
	}

	return nil
}
