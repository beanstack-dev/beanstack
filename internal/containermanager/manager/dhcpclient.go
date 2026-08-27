package manager

import (
	rpcTypes "beanstack/api/types"
	"beanstack/internal/shared/netdev"
	"beanstack/oci/runtime"
	"context"
	"errors"
	"fmt"
	"time"

	sd "github.com/coreos/go-systemd/v22/dbus"
	"github.com/godbus/dbus/v5"
	"github.com/google/uuid"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"
)

const dhcpClientCapabilities = uint64(1)<<uint(unix.CAP_NET_ADMIN) | uint64(1)<<uint(unix.CAP_NET_RAW)

const dhcpClientRestartDelay = 2 * time.Second

func (m *manager) dhcpClientUnitName(id uuid.UUID) string {
	return "beanstack-dhcpclient-" + id.String() + ".service" // TODO: prefix from config
}

func interfaceNamesFor(cfg ContainerConfig) []string {
	names := make([]string, 0, len(cfg.Networks))
	for index := range cfg.Networks {
		names = append(names, netdev.InstanceInterfaceName(index))
	}

	return names
}

func dhcpInterfaceNamesFor(cfg ContainerConfig) []string {
	names := make([]string, 0, len(cfg.Networks))
	for index, adapter := range cfg.Networks {
		if adapter.IpamMode != rpcTypes.IpamMode_IpamUnmanaged {
			continue
		}

		names = append(names, netdev.InstanceInterfaceName(index))
	}

	return names
}

func (m *manager) ensureDhcpClient(ociRuntime runtime.Runtime, id uuid.UUID, cfg ContainerConfig) error {
	interfaceNames := dhcpInterfaceNamesFor(cfg)
	if len(interfaceNames) == 0 {
		return nil
	}

	active, err := m.dhcpClientIsActive(id)
	if err != nil {
		return err
	}

	if active {
		return nil
	}

	state, err := ociRuntime.State(id.String())
	if err != nil {
		return fmt.Errorf("getting container state: %w", err)
	}

	if state.Status != specs.StateCreated && state.Status != specs.StateRunning {
		return nil
	}

	return m.startDhcpClient(id, state.Pid, interfaceNames)
}

func (m *manager) dhcpClientIsActive(id uuid.UUID) (bool, error) {
	unitName := m.dhcpClientUnitName(id)

	ctx := context.TODO()

	conn, err := sd.NewSystemConnectionContext(ctx)
	if err != nil {
		return false, fmt.Errorf("connecting to dbus: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	statuses, err := conn.ListUnitsByNamesContext(ctx, []string{unitName})
	if err != nil {
		return false, fmt.Errorf("listing dhcpclient unit: %w", err)
	}

	for _, status := range statuses {
		if status.Name != unitName {
			continue
		}

		return status.ActiveState == "active" || status.ActiveState == "activating", nil
	}

	return false, nil
}

func (m *manager) startDhcpClient(id uuid.UUID, pid int, interfaceNames []string) error {
	unitName := m.dhcpClientUnitName(id)

	ctx := context.TODO()

	conn, err := sd.NewSystemConnectionContext(ctx)
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	var dbusErr dbus.Error

	err = conn.ResetFailedUnitContext(ctx, unitName)
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.systemd1.NoSuchUnit" {
		// the unit does not exist, so there is nothing to reset
	} else if err != nil {
		return fmt.Errorf("resetting failed dhcpclient unit: %w", err)
	}

	resultCh := make(chan string)

	_, err = conn.StartTransientUnitContext(ctx, unitName, "replace", []sd.Property{
		sd.PropDescription(fmt.Sprintf("Beanstack dhcp client for instance %s", id)),
		sd.PropType("exec"),
		sd.PropExecStart(append([]string{m.dhcpClientExecutablePath}, interfaceArgs(interfaceNames)...), false),
		{
			Name:  "NetworkNamespacePath",
			Value: dbus.MakeVariant(fmt.Sprintf("/proc/%d/ns/net", pid)),
		},
		{
			Name:  "Restart",
			Value: dbus.MakeVariant("always"),
		},
		{
			Name:  "RestartUSec",
			Value: dbus.MakeVariant(uint64(dhcpClientRestartDelay.Microseconds())),
		},
		{
			Name:  "CapabilityBoundingSet",
			Value: dbus.MakeVariant(dhcpClientCapabilities),
		},
		{
			Name:  "AmbientCapabilities",
			Value: dbus.MakeVariant(dhcpClientCapabilities),
		},
		{
			Name:  "NoNewPrivileges",
			Value: dbus.MakeVariant(true),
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
	}, resultCh)
	if err != nil {
		return fmt.Errorf("starting dhcpclient unit: %w", err)
	}

	result := <-resultCh
	if result == "failed" {
		return fmt.Errorf("dhcpclient unit failed before ready")
	} else if result != "done" {
		return fmt.Errorf("unexpected result %q from dhcpclient unit start", result)
	}

	return nil
}

func (m *manager) stopDhcpClient(id uuid.UUID) error {
	unitName := m.dhcpClientUnitName(id)

	ctx := context.TODO()

	conn, err := sd.NewSystemConnectionContext(ctx)
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	resultCh := make(chan string)
	var dbusErr dbus.Error

	_, err = conn.StopUnitContext(ctx, unitName, "replace", resultCh)
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.systemd1.NoSuchUnit" {
		// the unit does not exist, so we can just return here
		return nil
	} else if err != nil {
		return fmt.Errorf("stopping dhcpclient unit: %w", err)
	}

	result := <-resultCh
	if result == "failed" {
		return fmt.Errorf("dhcpclient unit failed to stop")
	} else if result != "done" {
		return fmt.Errorf("unexpected result %q from dhcpclient unit stop", result)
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

func interfaceArgs(interfaceNames []string) []string {
	args := make([]string, 0, len(interfaceNames))
	for _, interfaceName := range interfaceNames {
		args = append(args, "--interface="+interfaceName)
	}

	return args
}
