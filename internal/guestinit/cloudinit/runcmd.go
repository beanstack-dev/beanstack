package cloudinit

import (
	"beanstack/internal/guestinit/durable"
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/seed"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/vishvananda/netlink"
	"gopkg.in/yaml.v3"
)

const (
	runCmdMarkerPath = "/var/lib/beanstack/runcmd-instance"
	runCmdShell      = "/bin/sh"
	runCmdScriptPath = "/var/lib/beanstack/runcmd"

	addressWaitTimeout  = 60 * time.Second
	addressWaitInterval = time.Second
)

type instanceMetadata struct {
	InstanceId    string `yaml:"instance-id"`
	LocalHostname string `yaml:"local-hostname"`
}

func readInstanceId(s *seed.Seed) (string, error) {
	raw, err := s.ReadFile("meta-data")
	if err != nil {
		return "", err
	}

	metadata := &instanceMetadata{}

	err = yaml.Unmarshal([]byte(raw), metadata)
	if err != nil {
		return "", fmt.Errorf("parsing meta-data: %w", err)
	}

	if metadata.InstanceId == "" {
		return "", fmt.Errorf("meta-data carries no instance-id")
	}

	return metadata.InstanceId, nil
}

func RunCommands(base *logging.Logger, s *seed.Seed, commands []string) {
	log := base.Scoped("runcmd")

	if len(commands) == 0 {
		return
	}

	instanceId, err := readInstanceId(s)
	if err != nil {
		log.Warnf("%v, cannot run once per instance", err)
		return
	}

	done, err := alreadyRan(instanceId)
	if err != nil {
		log.Errorf("%v", err)
		return
	}

	if done {
		log.Infof("already ran for this instance, skipping %d command(s)", len(commands))
		return
	}

	waitForAddress(log)

	err = runScript(log, commands)
	if err != nil {
		log.Errorf("%v", err)
	}

	err = markRan(instanceId)
	if err != nil {
		log.Errorf("%v", err)
		return
	}

	log.Infof("done")
}

func alreadyRan(instanceId string) (bool, error) {
	raw, err := os.ReadFile(runCmdMarkerPath)
	if os.IsNotExist(err) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("reading %s: %w", runCmdMarkerPath, err)
	}

	return strings.TrimSpace(string(raw)) == instanceId, nil
}

func markRan(instanceId string) error {
	err := os.MkdirAll(path.Dir(runCmdMarkerPath), 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path.Dir(runCmdMarkerPath), err)
	}

	return durable.WriteFile(runCmdMarkerPath, []byte(instanceId+"\n"), 0o644)
}

func runScript(log *logging.Logger, commands []string) error {
	err := os.MkdirAll(path.Dir(runCmdScriptPath), 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path.Dir(runCmdScriptPath), err)
	}

	script := "#!" + runCmdShell + "\n" + strings.Join(commands, "\n") + "\n"

	err = os.WriteFile(runCmdScriptPath, []byte(script), 0o700) //nolint:gosec // The script is executed, and 0700 is owner-only.
	if err != nil {
		return fmt.Errorf("writing %s: %w", runCmdScriptPath, err)
	}

	log.Infof("running %d command(s)", len(commands))

	process := exec.Command(runCmdShell, runCmdScriptPath)
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr

	err = process.Run()
	if err != nil {
		return fmt.Errorf("script exited with an error: %w", err)
	}

	return nil
}

func waitForAddress(log *logging.Logger) {
	deadline := time.Now().Add(addressWaitTimeout)

	for time.Now().Before(deadline) {
		if hasRoutableAddress() {
			return
		}

		time.Sleep(addressWaitInterval)
	}

	log.Warnf("no address after %s, running anyway", addressWaitTimeout)
}

func hasRoutableAddress() bool {
	links, err := netlink.LinkList()
	if err != nil {
		return false
	}

	for _, link := range links {
		if link.Attrs().Flags&net.FlagLoopback != 0 {
			continue
		}

		addresses, err := netlink.AddrList(link, netlink.FAMILY_V4)
		if err != nil {
			continue
		}

		if len(addresses) > 0 {
			return true
		}
	}

	return false
}
