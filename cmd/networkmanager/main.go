package main

import (
	"beanstack/internal/networkmanager/api"
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

func main() {
	err := testStuff()
	panic(err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack network manager")

	err = config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	err = api.StartGrpc(ctx, config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	shutdown.Wait(cancel)
}

type SdProperty struct {
	Name  string
	Value dbus.Variant
}

type SdExecEx struct {
	Path  string
	Args  []string // NOTE: includes arg 0
	Flags []SdExecExFlag
}

type SdExecExFlag string

const (
	SdExecIgnoreFailure SdExecExFlag = "ignore-failure"
	SdExecPrivileged    SdExecExFlag = "privileged"
	SdExecNoSetuid      SdExecExFlag = "no-setuid"
	SdExecNoEnvExpand   SdExecExFlag = "no-env-expand"
	SdExecViaShell      SdExecExFlag = "via-shell"
)

type SdAux struct {
	Field1 string
	Field2 []SdProperty
}

func testStuff() error {
	vni := 10

	unitName := fmt.Sprintf("%s%d.service", "beanstack-bridge-agent-", vni)

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	sd := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1")

	var path string

	err = sd.Call("org.freedesktop.systemd1.Manager.GetUnit", 0, unitName).Store(&path)
	if err == nil {
		fmt.Printf("unit path: %s\n", path)
		// unit is running already, nothing to be done
		return nil
	}

	var dbusErr dbus.Error
	if !errors.As(err, &dbusErr) || dbusErr.Name != "org.freedesktop.systemd1.NoSuchUnit" {
		return fmt.Errorf("getting unit: %w", err)
	}

	netnsPath := "/var/run/netns/test"
	userName := "beanstack-bridge-agent-10" // TODO: beanstack-bridge-agent- is too long of a prefix for the highest vni numbers, max username is 32 chars
	groupName := "beanstack-bridge-agent-10"

	err = sd.Call("org.freedesktop.systemd1.Manager.StartTransientUnit", 0, unitName, "replace", []SdProperty{
		{
			Name:  "Description",
			Value: dbus.MakeVariant(fmt.Sprintf("Beanstack bridge agent for vni %d", vni)),
		},
		{
			Name:  "NetworkNamespacePath",
			Value: dbus.MakeVariant(netnsPath),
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
			Name:  "ProtectSystem",
			Value: dbus.MakeVariant("strict"),
		},
		{
			Name:  "ProtectHome",
			Value: dbus.MakeVariant("yes"),
		},
		{
			Name:  "PrivateDevices",
			Value: dbus.MakeVariant(true),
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
			Name:  "Type",
			Value: dbus.MakeVariant("notify"),
		},
		{
			Name:  "Restart",
			Value: dbus.MakeVariant("always"),
		},
		{
			Name: "ExecStartEx",
			Value: dbus.MakeVariant([]SdExecEx{
				{
					Path: "/usr/local/bin/bridgeagent",
					Args: []string{
						"/usr/local/bin/bridgeagent",
						"--environment=DEVELOPMENT",
						"--agent-sock=/tmp/beanstack/agent.sock",
						fmt.Sprintf("--vni=%d", vni),
						"--user", userName,
						"--group", groupName,
						"--netns", netnsPath,
					},
					Flags: []SdExecExFlag{SdExecNoSetuid},
				},
			}),
		},
		{
			Name:  "DynamicUser",
			Value: dbus.MakeVariant(true),
		},
		{
			Name:  "User",
			Value: dbus.MakeVariant(userName),
		},
		{
			Name:  "Group",
			Value: dbus.MakeVariant(groupName),
		},
	}, []SdAux{}).Err
	if err != nil {
		return err
	}
	return nil
}
