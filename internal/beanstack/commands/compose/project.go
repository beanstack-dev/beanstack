package compose

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"sort"
	"strings"
)

const defaultNetworkKey = "default"

type Project struct {
	Name string
	File *File
}

func NewProject(name string, filePath string, file *File) (*Project, error) {
	if name == "" {
		name = file.Name
	}

	if name == "" {
		absolute, err := filepath.Abs(filePath)
		if err != nil {
			return nil, fmt.Errorf("resolving compose file path: %w", err)
		}

		name = filepath.Base(filepath.Dir(absolute))
	}

	name = strings.ToLower(name)
	if !validProjectName(name) {
		return nil, fmt.Errorf("project name %q must consist of lowercase letters, digits and hyphens (set one with --project)", name)
	}

	return &Project{Name: name, File: file}, nil
}

func validProjectName(name string) bool {
	if name == "" || len(name) > 40 {
		return false
	}

	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9':
		case c == '-':
			if i == 0 || i == len(name)-1 {
				return false
			}
		default:
			return false
		}
	}

	return true
}

func (p *Project) InstanceName(service string) string {
	return p.Name + "-" + service
}

func (p *Project) NetworkName(key string) (string, bool, error) {
	if key == defaultNetworkKey {
		if resource, ok := p.File.Networks[key]; ok && resource.External {
			return resource.Name, true, nil
		}

		return p.Name + "-default", false, nil
	}

	resource, ok := p.File.Networks[key]
	if !ok {
		return "", false, fmt.Errorf("network %q is not declared in the networks section", key)
	}

	if resource.External {
		return resource.Name, true, nil
	}

	return p.Name + "-" + key, false, nil
}

func (p *Project) VolumeName(key string) (string, bool, error) {
	resource, ok := p.File.Volumes[key]
	if !ok {
		return "", false, fmt.Errorf("volume %q is not declared in the volumes section", key)
	}

	if resource.External {
		return resource.Name, true, nil
	}

	return p.Name + "-" + key, false, nil
}

func (p *Project) ServiceNetworkKeys(service Service) []string {
	if len(service.Networks) == 0 {
		return []string{defaultNetworkKey}
	}

	return service.Networks
}

func (p *Project) NetworkKeysInUse() []string {
	seen := map[string]bool{}

	var keys []string

	for _, service := range p.File.Services {
		for _, key := range p.ServiceNetworkKeys(service) {
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}

	sort.Strings(keys)

	return keys
}

func (p *Project) ServiceOrder() ([]string, error) {
	names := make([]string, 0, len(p.File.Services))
	for name := range p.File.Services {
		names = append(names, name)
	}

	sort.Strings(names)

	var order []string

	state := map[string]int{}

	var visit func(name string) error

	visit = func(name string) error {
		switch state[name] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("depends_on cycle involving service %q", name)
		}

		service, ok := p.File.Services[name]
		if !ok {
			return fmt.Errorf("depends_on references unknown service %q", name)
		}

		state[name] = 1

		dependencies := append([]string{}, service.DependsOn...)
		sort.Strings(dependencies)

		for _, dependency := range dependencies {
			err := visit(dependency)
			if err != nil {
				return err
			}
		}

		state[name] = 2
		order = append(order, name)

		return nil
	}

	for _, name := range names {
		err := visit(name)
		if err != nil {
			return nil, err
		}
	}

	return order, nil
}

const addressPool = "10.128.0.0/16"

func nextFreeSubnet(used []string) (string, error) {
	pool := netip.MustParsePrefix(addressPool)

	usedPrefixes := make([]netip.Prefix, 0, len(used))
	for _, subnet := range used {
		if subnet == "" {
			continue
		}

		prefix, err := netip.ParsePrefix(subnet)
		if err != nil {
			continue
		}

		usedPrefixes = append(usedPrefixes, prefix.Masked())
	}

	base := pool.Addr().As4()
	for third := 0; third < 256; third++ {
		candidate := netip.PrefixFrom(netip.AddrFrom4([4]byte{base[0], base[1], byte(third), 0}), 24)

		free := true

		for _, prefix := range usedPrefixes {
			if candidate.Overlaps(prefix) {
				free = false
				break
			}
		}

		if free {
			return candidate.String(), nil
		}
	}

	return "", fmt.Errorf("no free /24 left in the %s address pool", addressPool)
}
