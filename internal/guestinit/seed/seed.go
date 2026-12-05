package seed

import (
	"fmt"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	mountPoint = "/run/beanstack-seed"
	markerFile = "meta-data"
	fsType     = "ext4"
)

type Seed struct {
	Device string
}

func Mount() (*Seed, error) {
	err := os.MkdirAll(mountPoint, 0o755)
	if err != nil {
		return nil, fmt.Errorf("creating %s: %w", mountPoint, err)
	}

	candidates, err := findCandidates()
	if err != nil {
		return nil, err
	}

	for _, device := range candidates {
		err = unix.Mount(device, mountPoint, fsType, unix.MS_RDONLY, "")
		if err != nil {
			continue
		}

		_, err = os.Stat(path.Join(mountPoint, markerFile))
		if err == nil {
			return &Seed{Device: device}, nil
		}

		err = unix.Unmount(mountPoint, unix.MNT_DETACH)
		if err != nil {
			return nil, fmt.Errorf("unmounting %s after probing %s: %w", mountPoint, device, err)
		}
	}

	return nil, fmt.Errorf("no cloud-init seed found on %v", candidates)
}

func findCandidates() ([]string, error) {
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

func (s *Seed) ReadFile(name string) (string, error) {
	raw, err := os.ReadFile(path.Join(mountPoint, name)) //nolint:gosec // Callers pass the fixed seed file names.
	if os.IsNotExist(err) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("reading %s from seed: %w", name, err)
	}

	return string(raw), nil
}
