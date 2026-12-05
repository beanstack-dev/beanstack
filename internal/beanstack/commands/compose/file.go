package compose

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type File struct {
	Name     string
	Services map[string]Service
	Networks map[string]TopLevelResource
	Volumes  map[string]TopLevelResource
}

type Service struct {
	Image       string
	Command     []string
	Entrypoint  []string
	Environment map[string]string
	Networks    []string
	Volumes     []ServiceVolume
	DependsOn   []string
	Cpus        uint32
	Memory      string
}

type ServiceVolume struct {
	Volume      string
	Destination string
}

type TopLevelResource struct {
	External bool
	Name     string
}

type warner func(format string, args ...any)

func Parse(warn warner, raw []byte) (*File, error) {
	var top map[string]yaml.Node

	err := yaml.Unmarshal(raw, &top)
	if err != nil {
		return nil, fmt.Errorf("parsing compose file: %w", err)
	}

	file := &File{
		Services: map[string]Service{},
		Networks: map[string]TopLevelResource{},
		Volumes:  map[string]TopLevelResource{},
	}

	for key, node := range top {
		switch {
		case key == "name":
			err = node.Decode(&file.Name)
			if err != nil {
				return nil, fmt.Errorf("parsing name: %w", err)
			}

		case key == "services":
			err = parseServices(warn, &node, file)
			if err != nil {
				return nil, err
			}

		case key == "networks":
			file.Networks, err = parseTopLevelResources(warn, &node, "networks")
			if err != nil {
				return nil, err
			}

		case key == "volumes":
			file.Volumes, err = parseTopLevelResources(warn, &node, "volumes")
			if err != nil {
				return nil, err
			}

		case key == "version":
			warn("the version key is obsolete and was ignored")

		case strings.HasPrefix(key, "x-"):

		default:
			warn("%q is not supported by beanstack compose and was ignored", key)
		}
	}

	if len(file.Services) == 0 {
		return nil, fmt.Errorf("the compose file declares no services")
	}

	return file, nil
}

func parseServices(warn warner, node *yaml.Node, file *File) error {
	var services map[string]map[string]yaml.Node

	err := node.Decode(&services)
	if err != nil {
		return fmt.Errorf("parsing services: %w", err)
	}

	for name, keys := range services {
		service, err := parseService(warn, name, keys)
		if err != nil {
			return err
		}

		file.Services[name] = service
	}

	return nil
}

func parseService(warn warner, name string, keys map[string]yaml.Node) (Service, error) {
	service := Service{}

	for key, node := range keys {
		var err error

		switch {
		case key == "image":
			err = node.Decode(&service.Image)

		case key == "command":
			service.Command, err = stringOrList(&node)

		case key == "entrypoint":
			service.Entrypoint, err = stringOrList(&node)

		case key == "environment":
			service.Environment, err = mapOrKeyValueList(&node)

		case key == "networks":
			service.Networks, err = networkList(warn, name, &node)

		case key == "volumes":
			service.Volumes, err = serviceVolumes(warn, name, &node)

		case key == "depends_on":
			service.DependsOn, err = dependsOn(warn, name, &node)

		case key == "deploy":
			service.Cpus, service.Memory, err = deployResources(warn, name, &node)

		case strings.HasPrefix(key, "x-"):

		default:
			warn("services.%s.%s is not supported by beanstack compose and was ignored", name, key)
		}

		if err != nil {
			return service, fmt.Errorf("services.%s.%s: %w", name, key, err)
		}
	}

	if service.Image == "" {
		return service, fmt.Errorf("services.%s: image is required", name)
	}

	return service, nil
}

func stringOrList(node *yaml.Node) ([]string, error) {
	if node.Kind == yaml.ScalarNode {
		var value string

		err := node.Decode(&value)
		if err != nil {
			return nil, err
		}

		if strings.ContainsAny(value, `"'`) {
			return nil, fmt.Errorf("string form with quotes is not supported, use the list form")
		}

		return strings.Fields(value), nil
	}

	var values []string

	err := node.Decode(&values)
	if err != nil {
		return nil, err
	}

	return values, nil
}

func mapOrKeyValueList(node *yaml.Node) (map[string]string, error) {
	if node.Kind == yaml.MappingNode {
		var values map[string]string

		err := node.Decode(&values)
		if err != nil {
			return nil, err
		}

		return values, nil
	}

	var entries []string

	err := node.Decode(&entries)
	if err != nil {
		return nil, err
	}

	values := make(map[string]string, len(entries))
	for _, entry := range entries {
		key, value, found := strings.Cut(entry, "=")
		if !found {
			return nil, fmt.Errorf("entry %q must have the form KEY=VALUE", entry)
		}

		values[key] = value
	}

	return values, nil
}

func networkList(warn warner, service string, node *yaml.Node) ([]string, error) {
	if node.Kind == yaml.MappingNode {
		var entries map[string]yaml.Node

		err := node.Decode(&entries)
		if err != nil {
			return nil, err
		}

		warn("services.%s.networks: per-network options are not supported, only the network names were used", service)

		names := make([]string, 0, len(entries))
		for name := range entries {
			names = append(names, name)
		}

		return names, nil
	}

	var names []string

	err := node.Decode(&names)
	if err != nil {
		return nil, err
	}

	return names, nil
}

func serviceVolumes(warn warner, service string, node *yaml.Node) ([]ServiceVolume, error) {
	var entries []string

	err := node.Decode(&entries)
	if err != nil {
		return nil, fmt.Errorf("only the short volume syntax (volume:path) is supported: %w", err)
	}

	volumes := make([]ServiceVolume, 0, len(entries))
	for _, entry := range entries {
		parts := strings.Split(entry, ":")
		if len(parts) < 2 {
			return nil, fmt.Errorf("entry %q must have the form volume:path", entry)
		}

		if len(parts) > 2 {
			warn("services.%s.volumes: mount options on %q are not supported and were ignored", service, entry)
		}

		if strings.HasPrefix(parts[0], "/") || strings.HasPrefix(parts[0], ".") || strings.HasPrefix(parts[0], "~") {
			return nil, fmt.Errorf("entry %q is a bind mount, only named volumes are supported", entry)
		}

		volumes = append(volumes, ServiceVolume{Volume: parts[0], Destination: parts[1]})
	}

	return volumes, nil
}

func dependsOn(warn warner, service string, node *yaml.Node) ([]string, error) {
	if node.Kind == yaml.MappingNode {
		var entries map[string]struct {
			Condition string `yaml:"condition"`
		}

		err := node.Decode(&entries)
		if err != nil {
			return nil, err
		}

		names := make([]string, 0, len(entries))
		for name, entry := range entries {
			if entry.Condition != "" && entry.Condition != "service_started" {
				warn("services.%s.depends_on.%s: condition %q is not supported, only start order is honoured", service, name, entry.Condition)
			}

			names = append(names, name)
		}

		return names, nil
	}

	var names []string

	err := node.Decode(&names)
	if err != nil {
		return nil, err
	}

	return names, nil
}

func deployResources(warn warner, service string, node *yaml.Node) (uint32, string, error) {
	var deploy map[string]yaml.Node

	err := node.Decode(&deploy)
	if err != nil {
		return 0, "", err
	}

	var (
		cpus   uint32
		memory string
	)

	for key, value := range deploy {
		if key != "resources" {
			warn("services.%s.deploy.%s is not supported and was ignored", service, key)
			continue
		}

		var resources map[string]yaml.Node

		err = value.Decode(&resources)
		if err != nil {
			return 0, "", err
		}

		for resourceKey, resourceValue := range resources {
			if resourceKey != "limits" {
				warn("services.%s.deploy.resources.%s is not supported and was ignored", service, resourceKey)
				continue
			}

			var limits struct {
				Cpus   string `yaml:"cpus"`
				Memory string `yaml:"memory"`
			}

			err = resourceValue.Decode(&limits)
			if err != nil {
				return 0, "", err
			}

			if limits.Cpus != "" {
				parsed, err := strconv.ParseFloat(limits.Cpus, 64)
				if err != nil {
					return 0, "", fmt.Errorf("parsing cpus %q: %w", limits.Cpus, err)
				}

				cpus = uint32(math.Ceil(parsed))
			}

			memory = limits.Memory
		}
	}

	return cpus, memory, nil
}

func parseTopLevelResources(warn warner, node *yaml.Node, what string) (map[string]TopLevelResource, error) {
	var entries map[string]map[string]yaml.Node

	err := node.Decode(&entries)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", what, err)
	}

	resources := make(map[string]TopLevelResource, len(entries))
	for name, keys := range entries {
		resource := TopLevelResource{}

		for key, value := range keys {
			switch {
			case key == "external":
				err = value.Decode(&resource.External)

			case key == "name":
				err = value.Decode(&resource.Name)

			case strings.HasPrefix(key, "x-"):

			default:
				warn("%s.%s.%s is not supported by beanstack compose and was ignored", what, name, key)
			}

			if err != nil {
				return nil, fmt.Errorf("parsing %s.%s.%s: %w", what, name, key, err)
			}
		}

		if resource.Name == "" && resource.External {
			resource.Name = name
		}

		resources[name] = resource
	}

	return resources, nil
}
