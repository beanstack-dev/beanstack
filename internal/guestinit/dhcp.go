package guestinit

import (
	"beanstack/internal/dhcpclient"
	"beanstack/internal/guestinit/logging"
	"context"
	"errors"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/The127/go-clock"
)

const dhcpRequestTimeout = 10 * time.Second

const resolvConfPath = "/etc/resolv.conf"

func runDhcp(base *logging.Logger, clk clock.Service, interfaces []string) {
	log := base.Scoped("dhcp")

	if len(interfaces) == 0 {
		log.Errorf("no interfaces given")
		os.Exit(1)
	}

	err := dhcpclient.Run(context.Background(), log, clk, interfaces, dhcpRequestTimeout, newResolvConfWriter(log))
	if err != nil {
		log.Errorf("%v", err)
		os.Exit(1)
	}
}

type resolvConfWriter struct {
	log *logging.Logger

	mu          sync.Mutex
	byInterface map[string][]net.IP
}

func newResolvConfWriter(log *logging.Logger) *resolvConfWriter {
	return &resolvConfWriter{
		log:         log,
		byInterface: make(map[string][]net.IP),
	}
}

func (w *resolvConfWriter) SetNameservers(interfaceName string, addresses []net.IP) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if sameNameservers(w.byInterface[interfaceName], addresses) {
		return
	}

	w.byInterface[interfaceName] = addresses
	w.write()
}

func (w *resolvConfWriter) write() {
	lines := readOtherLines(w.log, resolvConfPath)

	seen := make(map[string]bool)

	for _, interfaceName := range slices.Sorted(maps.Keys(w.byInterface)) {
		for _, address := range w.byInterface[interfaceName] {
			if seen[address.String()] {
				continue
			}

			seen[address.String()] = true
			lines = append(lines, "nameserver "+address.String())
		}
	}

	err := os.Remove(resolvConfPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		w.log.Errorf("removing %s: %v", resolvConfPath, err)
		return
	}

	err = os.WriteFile(resolvConfPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	if err != nil {
		w.log.Errorf("writing %s: %v", resolvConfPath, err)
		return
	}

	w.log.Infof("wrote %d nameserver(s) to %s", len(seen), resolvConfPath)
}

func readOtherLines(log *logging.Logger, path string) []string {
	content, err := os.ReadFile(path) //nolint:gosec // The path is the fixed resolv.conf path.
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Warnf("reading %s: %v", path, err)
		}

		return nil
	}

	var kept []string

	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == "nameserver" {
			continue
		}

		if strings.TrimSpace(line) == "" {
			continue
		}

		kept = append(kept, line)
	}

	return kept
}

func sameNameservers(a []net.IP, b []net.IP) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}

	return true
}
