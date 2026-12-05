package driver

import (
	"beanstack/internal/shared/logging"
	"fmt"
	"os"
	"path"
)

const (
	ociConfigFileName = "beanstack-oci-config"

	cloudInitVolumeLabel = "cidata"
	cloudInitSeedSize    = "1M"
)

type CloudInit struct {
	Meta    string
	Vendor  string
	User    string
	Network string
}

type seedFile struct {
	name    string
	content string
	always  bool
}

func (c CloudInit) isEmpty() bool {
	return c.Meta == "" && c.Vendor == "" && c.User == "" && c.Network == ""
}

func (c CloudInit) writeSeed(seedPath string, imageMetadata string) error {
	stagingPath := seedPath + ".contents"

	err := os.RemoveAll(stagingPath)
	if err != nil {
		return fmt.Errorf("clearing %s: %w", stagingPath, err)
	}

	err = os.MkdirAll(stagingPath, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", stagingPath, err)
	}

	defer func() {
		err := os.RemoveAll(stagingPath)
		if err != nil {
			logging.Logger.Warnf("removing %s: %s", stagingPath, err)
		}
	}()

	files := []seedFile{
		{name: "meta-data", content: c.Meta, always: true},
		{name: "user-data", content: c.User, always: true},
		{name: "vendor-data", content: c.Vendor},
		{name: "network-config", content: c.Network},
		{name: ociConfigFileName, content: imageMetadata},
	}

	for _, file := range files {
		if file.content == "" && !file.always {
			continue
		}

		err = os.WriteFile(path.Join(stagingPath, file.name), []byte(file.content), 0o644)
		if err != nil {
			return fmt.Errorf("writing %s: %w", file.name, err)
		}
	}

	err = os.RemoveAll(seedPath)
	if err != nil {
		return fmt.Errorf("clearing %s: %w", seedPath, err)
	}

	err = runCmd("truncate", "-s", cloudInitSeedSize, seedPath)
	if err != nil {
		return fmt.Errorf("creating seed image: %w", err)
	}

	err = runCmd("mkfs.ext4", "-q", "-F", "-L", cloudInitVolumeLabel, "-d", stagingPath, seedPath)
	if err != nil {
		return fmt.Errorf("formatting seed image: %w", err)
	}

	return nil
}
