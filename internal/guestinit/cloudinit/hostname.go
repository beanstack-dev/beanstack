package cloudinit

import (
	"beanstack/internal/guestinit/durable"
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/seed"
	"fmt"
	"strings"
	"syscall"

	"gopkg.in/yaml.v3"
)

const hostnamePath = "/etc/hostname"

func applyHostname(log *logging.Logger, s *seed.Seed, config *Config) {
	name := config.Hostname
	if name == "" {
		name = config.Fqdn
	}

	if name == "" {
		localHostname, err := readLocalHostname(s)
		if err != nil {
			log.Errorf("%v", err)
			return
		}

		name = localHostname
	}

	if name == "" {
		return
	}

	short, _, _ := strings.Cut(name, ".")

	err := syscall.Sethostname([]byte(short))
	if err != nil {
		log.Errorf("setting hostname to %s: %v", short, err)
		return
	}

	err = durable.WriteFile(hostnamePath, []byte(short+"\n"), 0o644)
	if err != nil {
		log.Errorf("writing %s: %v", hostnamePath, err)
		return
	}

	log.Infof("set hostname to %s", short)
}

func readLocalHostname(s *seed.Seed) (string, error) {
	raw, err := s.ReadFile("meta-data")
	if err != nil {
		return "", err
	}

	metadata := &instanceMetadata{}

	err = yaml.Unmarshal([]byte(raw), metadata)
	if err != nil {
		return "", fmt.Errorf("parsing meta-data: %w", err)
	}

	return metadata.LocalHostname, nil
}
