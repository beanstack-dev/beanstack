package cloudinit

import (
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/seed"
	"fmt"
	"net"
	"os"
	"path"
	"strings"

	"github.com/vishvananda/netlink"
	"gopkg.in/yaml.v3"
)

const (
	supportedNetworkConfigVersion = 2
	resolvConfPath                = "/etc/resolv.conf"
	defaultRouteKeyword           = "default"
)

var honouredNetworkKeys = map[string]bool{
	"version":   true,
	"ethernets": true,
}

type networkConfig struct {
	Version   int                        `yaml:"version"`
	Ethernets map[string]networkEthernet `yaml:"ethernets"`
}

type networkEthernet struct {
	Match       *networkMatch       `yaml:"match"`
	Dhcp4       *bool               `yaml:"dhcp4"`
	Addresses   []string            `yaml:"addresses"`
	Routes      []networkRoute      `yaml:"routes"`
	Nameservers *networkNameservers `yaml:"nameservers"`
}

type networkMatch struct {
	Name string `yaml:"name"`
}

type networkRoute struct {
	To  string `yaml:"to"`
	Via string `yaml:"via"`
}

type networkNameservers struct {
	Addresses []string `yaml:"addresses"`
	Search    []string `yaml:"search"`
}

func ConfigureNetwork(base *logging.Logger, s *seed.Seed, interfaces []string) []string {
	log := base.Scoped("network")

	raw, err := s.ReadFile("network-config")
	if err != nil {
		log.Errorf("%v", err)
		return interfaces
	}

	if raw == "" {
		return interfaces
	}

	config, err := parseNetworkConfig(log, raw)
	if err != nil {
		log.Errorf("%v", err)
		return interfaces
	}

	return applyNetworkConfig(log, config, interfaces)
}

func parseNetworkConfig(log *logging.Logger, raw string) (*networkConfig, error) {
	var present map[string]any

	err := yaml.Unmarshal([]byte(raw), &present)
	if err != nil {
		return nil, fmt.Errorf("parsing network-config: %w", err)
	}

	for key := range present {
		if honouredNetworkKeys[key] {
			continue
		}

		log.Warnf("network-config key %q is not supported by beanstack-init and was ignored", key)
	}

	config := &networkConfig{}

	err = yaml.Unmarshal([]byte(raw), config)
	if err != nil {
		return nil, fmt.Errorf("parsing network-config: %w", err)
	}

	if config.Version != supportedNetworkConfigVersion {
		return nil, fmt.Errorf("network-config version %d is not supported, want %d", config.Version, supportedNetworkConfigVersion)
	}

	return config, nil
}

func applyNetworkConfig(log *logging.Logger, config *networkConfig, interfaces []string) []string {
	disabled := make(map[string]bool)

	for id, ethernet := range config.Ethernets {
		name, ok := matchInterface(id, ethernet, interfaces)
		if !ok {
			log.Warnf("no interface matches %q", id)
			continue
		}

		err := configureAddresses(log, name, ethernet.Addresses)
		if err != nil {
			log.Errorf("%v", err)
		}

		err = configureRoutes(log, name, ethernet.Routes)
		if err != nil {
			log.Errorf("%v", err)
		}

		applyNameservers(log, ethernet.Nameservers)

		if ethernet.Dhcp4 != nil && !*ethernet.Dhcp4 {
			disabled[name] = true
		}
	}

	remaining := make([]string, 0, len(interfaces))
	for _, name := range interfaces {
		if disabled[name] {
			log.Infof("%s has dhcp4: false, not starting dhcp on it", name)
			continue
		}

		remaining = append(remaining, name)
	}

	return remaining
}

func matchInterface(id string, ethernet networkEthernet, interfaces []string) (string, bool) {
	pattern := id
	if ethernet.Match != nil && ethernet.Match.Name != "" {
		pattern = ethernet.Match.Name
	}

	for _, name := range interfaces {
		if name == pattern {
			return name, true
		}

		matched, err := path.Match(pattern, name)
		if err == nil && matched {
			return name, true
		}
	}

	return "", false
}

func configureAddresses(log *logging.Logger, name string, addresses []string) error {
	if len(addresses) == 0 {
		return nil
	}

	link, err := netlink.LinkByName(name)
	if err != nil {
		return fmt.Errorf("getting interface %s: %w", name, err)
	}

	for _, address := range addresses {
		parsed, err := netlink.ParseAddr(address)
		if err != nil {
			return fmt.Errorf("parsing address %q for %s: %w", address, name, err)
		}

		err = netlink.AddrReplace(link, parsed)
		if err != nil {
			return fmt.Errorf("adding %s to %s: %w", address, name, err)
		}

		log.Infof("configured %s on %s", address, name)
	}

	return nil
}

func configureRoutes(log *logging.Logger, name string, routes []networkRoute) error {
	if len(routes) == 0 {
		return nil
	}

	link, err := netlink.LinkByName(name)
	if err != nil {
		return fmt.Errorf("getting interface %s: %w", name, err)
	}

	for _, route := range routes {
		err = addRoute(link, route)
		if err != nil {
			return fmt.Errorf("routing %s on %s: %w", route.To, name, err)
		}

		log.Infof("routed %s via %s on %s", route.To, route.Via, name)
	}

	return nil
}

func addRoute(link netlink.Link, route networkRoute) error {
	gateway := net.ParseIP(route.Via)
	if gateway == nil {
		return fmt.Errorf("gateway %q is not an ip address", route.Via)
	}

	entry := &netlink.Route{
		LinkIndex: link.Attrs().Index,
		Gw:        gateway,
	}

	if route.To != defaultRouteKeyword {
		_, destination, err := net.ParseCIDR(route.To)
		if err != nil {
			return fmt.Errorf("parsing destination %q: %w", route.To, err)
		}

		entry.Dst = destination
	}

	err := netlink.RouteReplace(entry)
	if err != nil {
		return fmt.Errorf("adding route: %w", err)
	}

	return nil
}

func applyNameservers(log *logging.Logger, nameservers *networkNameservers) {
	if nameservers == nil || len(nameservers.Addresses) == 0 {
		return
	}

	lines := make([]string, 0, len(nameservers.Addresses)+1)

	if len(nameservers.Search) > 0 {
		lines = append(lines, "search "+strings.Join(nameservers.Search, " "))
	}

	for _, address := range nameservers.Addresses {
		lines = append(lines, "nameserver "+address)
	}

	err := os.WriteFile(resolvConfPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	if err != nil {
		log.Errorf("writing %s: %v", resolvConfPath, err)
		return
	}

	log.Infof("wrote %d nameserver(s) to %s", len(nameservers.Addresses), resolvConfPath)
}
