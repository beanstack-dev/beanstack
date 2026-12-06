// Source - https://stackoverflow.com/a/79548602
// Posted by guettli, modified by community. See post 'Timeline' for change history
// Retrieved 2026-02-15, License - CC BY-SA 4.0

// Package lsblk provides a wrapper around the lsblk command to list block devices on Linux systems.
package lsblk

import (
	"encoding/json"
	"fmt"
	"os/exec"
)

// Device represents a block device as returned by the lsblk command.
type Device struct {
	ID         string   `json:"id-link,omitempty"`
	Serial     string   `json:"serial,omitempty"`
	Name       string   `json:"name,omitempty"`
	Type       string   `json:"type,omitempty"`
	Size       uint64   `json:"size,omitempty"`
	Rota       bool     `json:"rota,omitempty"`
	Readonly   bool     `json:"ro,omitempty"`
	Transport  string   `json:"tran,omitempty"`
	MountPoint string   `json:"mountpoint,omitempty"`
	Children   []Device `json:"children,omitempty"`
	FSType     string   `json:"fstype,omitempty"`
}

// ListAllDevices executes the lsblk command and returns a list of all block devices.
func ListAllDevices() ([]Device, error) {
	output, err := exec.Command("lsblk", "--json", "--paths", "--bytes", "--output", "NAME,TYPE,ROTA,RO,TRAN,MODEL,SERIAL,WWN,VENDOR,MOUNTPOINT,FSTYPE,SIZE,ID-LINK").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to execute lsblk: %w", err)
	}

	var devices []Device

	rawOut := make(map[string][]Device)

	err = json.Unmarshal(output, &rawOut)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal lsblk output: %w\n%s", err, string(output))
	}

	devices, ok := rawOut["blockdevices"]
	if !ok {
		return nil, fmt.Errorf("lsblk output does not contain blockdevices key: %s", string(output))
	}

	return devices, nil
}
