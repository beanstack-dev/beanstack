package manager

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path"

	sd "github.com/coreos/go-systemd/v22/dbus"
	"github.com/godbus/dbus/v5"
	"github.com/google/uuid"
	"golang.org/x/sys/unix"
)

func (m *manager) terminalServerUnitName(id uuid.UUID) string {
	return "beanstack-terminalserver-" + id.String() + ".service" // TODO: prefix from config
}

func (m *manager) StartTerminalServer(containerId uuid.UUID) error {
	m.mu.RLock()
	container, ok := m.knownContainers[containerId]
	m.mu.RUnlock()

	if !ok {
		return fmt.Errorf("container %s not found", containerId)
	}

	if container.ptmx == nil {
		return fmt.Errorf("container %s does not have a terminal", containerId)
	}

	unitName := m.terminalServerUnitName(containerId)
	instanceSocketPath := path.Join("/tmp/beanstack", containerId.String()+"-terminal-fdpass.sock")
	_ = os.Remove(instanceSocketPath)

	file, err := os.Create(instanceSocketPath)
	if err != nil {
		return fmt.Errorf("creating terminal server socket: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer file.Close()

	errCh := make(chan error, 1)

	go func() {
		unixgram, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: instanceSocketPath, Net: "unixgram"})
		if err != nil {
			errCh <- fmt.Errorf("creating unixgram listener: %w", err)
			return
		}
		//goland:noinspection GoUnhandledErrorResult
		defer unixgram.Close()

		buf := make([]byte, unix.SOMAXCONN)

		n, _, _, addr, err := unixgram.ReadMsgUnix(buf, nil)
		if err != nil {
			errCh <- fmt.Errorf("reading unixgram: %w", err)
			return
		}

		if string(buf[:n]) != "requesting-fd" {
			errCh <- fmt.Errorf("unexpected message: %s", buf[:n])
			return
		}

		oob := unix.UnixRights(int(container.ptmx.f.Fd()))

		_, _, err = unixgram.WriteMsgUnix([]byte("sending-fd"), oob, addr)
		if err != nil {
			errCh <- fmt.Errorf("writing unixgram: %w", err)
			return
		}
	}()

	defer func() {
		err := <-errCh
		if err != nil {
			panic(fmt.Errorf("error in terminal server goroutine: %w", err))
		}
	}()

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
		sd.PropDescription(fmt.Sprintf("Beanstack terminal server for instance %s", containerId)),
		sd.PropType("notify-reload"),
		sd.PropExecStart([]string{
			m.terminalServerExecutablePath,
			"--environment=DEVELOPMENT",
			fmt.Sprintf("--instance-id=%s", containerId),
			"--agent-terminal-api=" + m.terminalServerAgentApi,
			"--terminal-socket-path=" + instanceSocketPath,
			"--socket-passing",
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

func recvFD(conn *net.UnixConn) (*os.File, error) {
	buf := make([]byte, 1)                 // normal data
	oob := make([]byte, unix.CmsgSpace(4)) // space for 1 FD

	n, oobn, _, _, err := conn.ReadMsgUnix(buf, oob)
	if err != nil {
		return nil, err
	}

	if n == 0 || oobn == 0 {
		return nil, fmt.Errorf("no FD received")
	}

	cms, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return nil, err
	}

	for _, cm := range cms {
		fds, err := unix.ParseUnixRights(&cm)
		if err != nil {
			continue
		}

		if len(fds) > 0 {
			return os.NewFile(uintptr(fds[0]), "pty-master"), nil
		}
	}

	return nil, fmt.Errorf("no FD found in control messages")
}

func StoreFdInSystemd(name string, fd int) error {
	if len(name) > 255 {
		return fmt.Errorf("fd name too long")
	}

	socketAddr := &net.UnixAddr{
		Name: os.Getenv("NOTIFY_SOCKET"),
		Net:  "unixgram",
	}

	conn, err := net.DialUnix(socketAddr.Net, nil, socketAddr)
	// Error connecting to NOTIFY_SOCKET
	if err != nil {
		return err
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	if _, _, err = conn.WriteMsgUnix([]byte(fmt.Sprintf("FDSTORE=1\nFDNAME=%s", name)), unix.UnixRights(fd), nil); err != nil {
		return err
	}

	return nil
}
