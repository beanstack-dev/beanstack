package manager

import (
	"context"
	"errors"
	"fmt"
	"path"

	sd "github.com/coreos/go-systemd/v22/dbus"
	"github.com/godbus/dbus/v5"
	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

func (m *manager) terminalServerUnitName(id uuid.UUID) string {
	return "beanstack-terminalserver-" + id.String() + ".service" // TODO: prefix from config
}

type ExecStartEx struct {
	Path  string
	Args  []string
	Flags []string
}

func (m *manager) StartTerminalServer(instanceId uuid.UUID) error {
	m.mu.RLock()
	d, ok := m.drivers[instanceId]
	m.mu.RUnlock()

	if !ok || d.GetStatus() != driver.Running {
		return errors.New("instance is not running")
	}

	unitName := m.terminalServerUnitName(instanceId)
	instanceSocketPath := path.Join(m.instanceRuntimeDirectory, instanceId.String(), string(driver.ConsoleSocketFileName))

	ctx := context.TODO()

	conn, err := sd.NewSystemConnectionContext(ctx)
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}

	resultCh := make(chan string)
	var dbusErr dbus.Error

	_, err = conn.ReloadUnitContext(ctx, unitName, "replace", resultCh)
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.systemd1.NoSuchUnit" {
		// the unit does not exist, so we can just create it
	} else if err != nil {
		return fmt.Errorf("reloading terminalserver unit: %w", err)
	}

	if err == nil {
		result := <-resultCh
		if result == "done" {
			return nil
		} else if result != "invalid" {
			return fmt.Errorf("unexpected result %q from terminalserver unit reload", result)
		}

		err := conn.ResetFailedUnitContext(ctx, unitName)
		if err != nil {
			return fmt.Errorf("removing failed terminalserver unit: %w", err)
		}
	}

	_, err = conn.StartTransientUnitContext(ctx, unitName, "replace", []sd.Property{
		sd.PropDescription(fmt.Sprintf("Beanstack terminal server for instance %s", instanceId)),
		sd.PropType("notify-reload"),
		sd.PropExecStart([]string{
			m.terminalServerExecutablePath,
			"--environment=DEVELOPMENT",
			fmt.Sprintf("--instance-id=%s", instanceId),
			"--agent-terminal-api=" + m.terminalServerAgentApi,
			"--terminal-socket-path=" + instanceSocketPath,
			"--idle-timeout=0",
		}, false),
		{
			Name:  "DynamicUser",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "Restart",
			Value: dbus.MakeVariant("no"),
		},
		{
			Name:  "PrivateIPC",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "PrivateTmp",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "PrivateDevices",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "ProtectSystem",
			Value: dbus.MakeVariant("strict"),
		},
		{
			Name:  "ProtectHome",
			Value: dbus.MakeVariant("yes"),
		},
		{
			Name:  "ProtectHostname",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "ProtectClock",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "ProtectKernelTunables",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "ProtectKernelModules",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "ProtectKernelLogs",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "ProtectControlGroups",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "RestrictRealtime",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "ReadWritePaths",
			Value: dbus.MakeVariant([]string{instanceSocketPath}),
		},
	}, resultCh)
	if err != nil {
		return fmt.Errorf("starting terminalserver unit: %w", err)
	}

	result := <-resultCh
	if result == "failed" {
		return fmt.Errorf("terminalserver unit failed before ready")
	} else if result != "done" {
		return fmt.Errorf("unexpected result %q from terminalserver unit start", result)
	}

	return nil

}

func (m *manager) StopTerminalServer(instanceId uuid.UUID) error {
	unitName := m.terminalServerUnitName(instanceId)

	ctx := context.TODO()

	conn, err := sd.NewSystemConnectionContext(ctx)
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}

	resultCh := make(chan string)
	var dbusErr dbus.Error

	_, err = conn.StopUnitContext(ctx, unitName, "replace", resultCh)
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.systemd1.NoSuchUnit" {
		// the unit does not exist, so we can just return here
		return nil
	} else if err != nil {
		return fmt.Errorf("stopping terminalserver unit: %w", err)
	}

	result := <-resultCh
	if result == "failed" {
		return fmt.Errorf("terminalserver unit failed to stop")
	} else if result != "done" {
		return fmt.Errorf("unexpected result %q from terminalserver unit start", result)
	}

	err = conn.ResetFailedUnitContext(ctx, unitName)
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.systemd1.NoSuchUnit" {
		// the unit does not exist, so we can just return here
		return nil
	} else if err != nil {
		return fmt.Errorf("resetting failed unit context: %w", err)
	}

	return nil
}
