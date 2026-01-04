package manager

import (
	"errors"
	"fmt"
	"path"

	"github.com/godbus/dbus/v5"
	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

func (o *manager) terminalServerUnitName(id uuid.UUID) string {
	return "beanstack-terminalserver-" + id.String() + ".service" // TODO: prefix from config
}

func (o *manager) StartTerminalServer(instanceId uuid.UUID) error {
	o.mu.RLock()
	d, ok := o.drivers[instanceId]
	o.mu.RUnlock()

	if !ok || d.GetState() != driver.Running {
		return errors.New("instance is not running")
	}

	unitName := o.terminalServerUnitName(instanceId)

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	sd := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1")

	var unitPath string

	err = sd.Call("org.freedesktop.systemd1.Manager.GetUnit", 0, unitName).Store(&unitPath)
	if err == nil {
		fmt.Printf("unit path: %s\n", unitPath)
		// unit is running already, send signal to it
		panic("todo")
	}

	var dbusErr dbus.Error
	if !errors.As(err, &dbusErr) || dbusErr.Name != "org.freedesktop.systemd1.NoSuchUnit" {
		return fmt.Errorf("getting unit: %w", err)
	}

	instanceSocketPath := path.Join(o.instanceStorageDirectory, instanceId.String(), driver.ConsoleSocketFileName)

	err = sd.Call("org.freedesktop.systemd1.Manager.StartTransientUnit", 0, unitName, "replace", []SdProperty{
		{
			Name:  "Description",
			Value: dbus.MakeVariant(fmt.Sprintf("Beanstack terminal server for instance %s", instanceId)),
		},
		{
			Name:  "Type",
			Value: dbus.MakeVariant("notify"),
		},
		{
			Name: "ExecStartEx",
			Value: dbus.MakeVariant([]SdExecEx{
				{
					Path: o.terminalServerExecutablePath,
					Args: []string{
						o.terminalServerExecutablePath,
						"--environment=DEVELOPMENT",
						fmt.Sprintf("--instance-id=%s", instanceId),
						"--agent-terminal-api=" + o.terminalServerAgentApi,
						"--terminal-socket-path=" + instanceSocketPath,
						"--idle-timeout=0",
					},
				},
			}),
		},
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
	}, []SdAuxiliaryService{}).Err
	if err != nil {
		return fmt.Errorf("starting systemd unit: %w", err)
	}

	return nil // TODO: maybe ask systemd for unit status to see if it successfully started?
}

type SdProperty struct {
	Name  string
	Value dbus.Variant
}

type SdExecEx struct {
	Path  string
	Args  []string // NOTE: includes arg 0
	Flags []string
}

type SdAuxiliaryService struct {
	Name       string
	Properties []SdProperty
}

type SdSocketListen struct {
	Type    string
	Address string
}
