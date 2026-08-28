package driver

import (
	"fmt"
	"os"
	"strings"

	"github.com/kdomanski/iso9660"
)

const cloudInitVolumeLabel = "cidata"

type seedFile struct {
	name    string
	content string
	always  bool
}

type CloudInit struct {
	Meta    string
	Vendor  string
	User    string
	Network string
}

func (c CloudInit) isEmpty() bool {
	return c.Meta == "" && c.Vendor == "" && c.User == "" && c.Network == ""
}

func (c CloudInit) writeSeed(path string) error {
	writer, err := iso9660.NewWriter()
	if err != nil {
		return fmt.Errorf("creating iso writer: %w", err)
	}
	defer writer.Cleanup()

	files := []seedFile{
		{name: "meta-data", content: c.Meta, always: true},
		{name: "user-data", content: c.User, always: true},
		{name: "vendor-data", content: c.Vendor},
		{name: "network-config", content: c.Network},
	}

	for _, file := range files {
		if file.content == "" && !file.always {
			continue
		}

		err = writer.AddFile(strings.NewReader(file.content), file.name)
		if err != nil {
			return fmt.Errorf("adding %s: %w", file.name, err)
		}
	}

	seedFile, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path, err)
	}
	defer seedFile.Close()

	err = writer.WriteTo(seedFile, cloudInitVolumeLabel)
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	return nil
}
