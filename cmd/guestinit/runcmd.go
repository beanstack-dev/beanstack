package main

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"net"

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
	InstanceId string `yaml:"instance-id"`
}

func readInstanceId() (string, error) {
	raw, err := readSeedFile("meta-data")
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

func runCommands(commands []string) {
	if len(commands) == 0 {
		return
	}

	instanceId, err := readInstanceId()
	if err != nil {
		logf("runcmd: %v, cannot run once per instance", err)
		return
	}

	done, err := alreadyRan(instanceId)
	if err != nil {
		logf("runcmd: %v", err)
		return
	}

	if done {
		logf("runcmd: already ran for this instance, skipping %d command(s)", len(commands))
		return
	}

	waitForAddress()

	err = runScript(commands)
	if err != nil {
		logf("runcmd: %v", err)
	}

	err = markRan(instanceId)
	if err != nil {
		logf("runcmd: %v", err)
		return
	}

	logf("runcmd: done")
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

	err = os.WriteFile(runCmdMarkerPath, []byte(instanceId+"\n"), 0o644)
	if err != nil {
		return fmt.Errorf("writing %s: %w", runCmdMarkerPath, err)
	}

	return nil
}

func runScript(commands []string) error {
	err := os.MkdirAll(path.Dir(runCmdScriptPath), 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path.Dir(runCmdScriptPath), err)
	}

	script := "#!" + runCmdShell + "\n" + strings.Join(commands, "\n") + "\n"

	err = os.WriteFile(runCmdScriptPath, []byte(script), 0o700)
	if err != nil {
		return fmt.Errorf("writing %s: %w", runCmdScriptPath, err)
	}

	logf("runcmd: running %d command(s)", len(commands))

	process := exec.Command(runCmdShell, runCmdScriptPath)
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr

	err = process.Run()
	if err != nil {
		return fmt.Errorf("script exited with an error: %w", err)
	}

	return nil
}

func waitForAddress() {
	deadline := time.Now().Add(addressWaitTimeout)

	for time.Now().Before(deadline) {
		if hasRoutableAddress() {
			return
		}

		time.Sleep(addressWaitInterval)
	}

	logf("runcmd: no address after %s, running anyway", addressWaitTimeout)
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
