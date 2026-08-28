package main

import (
	"fmt"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	seedMountPoint = "/run/beanstack-seed"
	seedMarkerFile = "meta-data"
	seedFsType     = "iso9660"
)

func mountSeed() (string, error) {
	err := os.MkdirAll(seedMountPoint, 0o755)
	if err != nil {
		return "", fmt.Errorf("creating %s: %w", seedMountPoint, err)
	}

	candidates, err := seedCandidates()
	if err != nil {
		return "", err
	}

	for _, device := range candidates {
		err = unix.Mount(device, seedMountPoint, seedFsType, unix.MS_RDONLY, "")
		if err != nil {
			continue
		}

		_, err = os.Stat(path.Join(seedMountPoint, seedMarkerFile))
		if err == nil {
			return device, nil
		}

		unix.Unmount(seedMountPoint, unix.MNT_DETACH)
	}

	return "", fmt.Errorf("no cloud-init seed found on %v", candidates)
}

func seedCandidates() ([]string, error) {
	entries, err := os.ReadDir("/dev")
	if err != nil {
		return nil, fmt.Errorf("reading /dev: %w", err)
	}

	candidates := make([]string, 0)

	for _, entry := range entries {
		name := entry.Name()
		if len(name) != 3 || !strings.HasPrefix(name, "vd") {
			continue
		}

		if name == "vda" {
			continue
		}

		candidates = append(candidates, "/dev/"+name)
	}

	return candidates, nil
}

func readSeedFile(name string) (string, error) {
	raw, err := os.ReadFile(path.Join(seedMountPoint, name))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading %s from seed: %w", name, err)
	}

	return string(raw), nil
}
