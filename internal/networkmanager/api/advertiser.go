package api

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	sd "github.com/coreos/go-systemd/v22/dbus"
	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const advertiserCapabilities = uint64(1) << uint(unix.CAP_NET_RAW)

const advertiserRestartDelay = 2 * time.Second

func advertiserUnitName(vlanId int) string {
	return fmt.Sprintf("beanstack-ra-%d.service", vlanId)
}

func (n *NetworkServiceServer) ensureAdvertiser(vlanId int, prefix netip.Prefix) error {
	active, err := n.advertiserIsActive(vlanId)
	if err != nil {
		return err
	}

	if active {
		return nil
	}

	return n.startAdvertiser(vlanId, prefix)
}

func (n *NetworkServiceServer) advertiserIsActive(vlanId int) (bool, error) {
	unitName := advertiserUnitName(vlanId)

	ctx := context.TODO()

	conn, err := sd.NewSystemConnectionContext(ctx)
	if err != nil {
		return false, fmt.Errorf("connecting to dbus: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	statuses, err := conn.ListUnitsByNamesContext(ctx, []string{unitName})
	if err != nil {
		return false, fmt.Errorf("listing router advertiser unit: %w", err)
	}

	for _, status := range statuses {
		if status.Name != unitName {
			continue
		}

		return status.ActiveState == "active" || status.ActiveState == "activating", nil
	}

	return false, nil
}

func (n *NetworkServiceServer) startAdvertiser(vlanId int, prefix netip.Prefix) error {
	unitName := advertiserUnitName(vlanId)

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
		return fmt.Errorf("resetting failed router advertiser unit: %w", err)
	}

	command := []string{
		n.opts.RouterAdvertiserExecutablePath,
		"--device=" + gatewayAdapterName(vlanId),
		"--prefix=" + prefix.String(),
	}

	resultCh := make(chan string)

	_, err = conn.StartTransientUnitContext(ctx, unitName, "replace", []sd.Property{
		sd.PropDescription(fmt.Sprintf("Beanstack router advertiser for vlan %d", vlanId)),
		sd.PropType("exec"),
		sd.PropExecStart(command, false),
		{
			Name:  "Restart",
			Value: dbus.MakeVariant("always"),
		},
		{
			Name:  "RestartUSec",
			Value: dbus.MakeVariant(uint64(advertiserRestartDelay.Microseconds())),
		},
		{
			Name:  "CapabilityBoundingSet",
			Value: dbus.MakeVariant(advertiserCapabilities),
		},
		{
			Name:  "AmbientCapabilities",
			Value: dbus.MakeVariant(advertiserCapabilities),
		},
		{
			Name:  "NoNewPrivileges",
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
		return fmt.Errorf("starting router advertiser unit: %w", err)
	}

	result := <-resultCh
	if result == "failed" {
		return fmt.Errorf("router advertiser unit failed before ready")
	} else if result != "done" {
		return fmt.Errorf("unexpected result %q from router advertiser unit start", result)
	}

	return nil
}

func (n *NetworkServiceServer) stopAdvertiser(vlanId int) error {
	unitName := advertiserUnitName(vlanId)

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
		return nil
	} else if err != nil {
		return fmt.Errorf("stopping router advertiser unit: %w", err)
	}

	result := <-resultCh
	if result == "failed" {
		return fmt.Errorf("router advertiser unit failed to stop")
	} else if result != "done" {
		return fmt.Errorf("unexpected result %q from router advertiser unit stop", result)
	}

	err = conn.ResetFailedUnitContext(ctx, unitName)
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.systemd1.NoSuchUnit" {
		return nil
	} else if err != nil {
		return fmt.Errorf("resetting failed unit context: %w", err)
	}

	return nil
}
