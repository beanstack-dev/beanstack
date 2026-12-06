package api

// for the dbus api docs see https://www.freedesktop.org/software/systemd/man/latest/org.freedesktop.portable1.html

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"connectrpc.com/connect"
	sd "github.com/coreos/go-systemd/v22/dbus"
	"github.com/godbus/dbus/v5"
)

const (
	componentDir       = "/var/components"
	componentConfigDir = "/etc/components"
)

type ComponentServiceServer struct {
	osmanagerconnect.UnimplementedComponentServiceHandler
}

func NewComponentServiceServer() *ComponentServiceServer {
	return &ComponentServiceServer{}
}

func (s *ComponentServiceServer) ListInstalledComponents(ctx context.Context, _ *connect.Request[osmanager.ListInstalledComponentsRequest]) (*connect.Response[osmanager.ListInstalledComponentsResponse], error) {
	dirEntries, err := os.ReadDir(componentDir)
	if err != nil {
		return nil, fmt.Errorf("reading component dir entries: %w", err)
	}

	result := &osmanager.ListInstalledComponentsResponse{}

	bus, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("getting system bus: %w", err)
	}
	defer logging.CloseAndLog(ctx, bus, "d-bus connection")

	for _, entry := range dirEntries {
		metadata, err := s.readComponentMetadata(ctx, bus, filepath.Join(componentDir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("reading component metadata: %w", err)
		}

		var size int64

		fileInfo, err := entry.Info()
		if err != nil {
			logging.FromContext(ctx).Warnf("failed to stat component %q", entry.Name())

			size = -1
		} else {
			size = fileInfo.Size()
		}

		result.Components = append(result.Components, &osmanager.ComponentInfo{
			Name:        entry.Name(),
			Description: metadata.Description,
			Version:     metadata.Version,
			Size:        size,
			Enabled:     metadata.Enabled,
		})
	}

	return connect.NewResponse(result), nil
}

func (s *ComponentServiceServer) InstallComponent(_ context.Context, _ *connect.Request[osmanager.InstallComponentRequest]) (*connect.Response[osmanager.InstallComponentResponse], error) {
	return connect.NewResponse(&osmanager.InstallComponentResponse{}), nil
}

func (s *ComponentServiceServer) UninstallComponent(_ context.Context, _ *connect.Request[osmanager.UninstallComponentRequest]) (*connect.Response[osmanager.UninstallComponentResponse], error) {
	return connect.NewResponse(&osmanager.UninstallComponentResponse{}), nil
}

func (s *ComponentServiceServer) EnableComponent(ctx context.Context, req *connect.Request[osmanager.EnableComponentRequest]) (*connect.Response[osmanager.EnableComponentResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("component_name", req.Msg.Name))

	bus, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("getting system bus: %w", err)
	}
	defer logging.CloseAndLog(ctx, bus, "d-bus connection")

	metadata, err := s.readComponentMetadata(ctx, bus, s.imagePath(req.Msg.Name))
	if err != nil {
		return nil, fmt.Errorf("reading component metadata: %w", err)
	}

	portableConn := bus.Object("org.freedesktop.portable1", "/org/freedesktop/portable1")

	err = portableConn.CallWithContext(ctx, "org.freedesktop.portable1.Manager.AttachImage", 0,
		s.imagePath(req.Msg.Name),
		metadata.PortablePrefixes,
		"default",
		false,
		"symlink",
	).Err
	if err != nil {
		return nil, fmt.Errorf("attaching image: %w", err)
	}

	configDir := filepath.Join(componentConfigDir, req.Msg.Name)

	err = os.RemoveAll(configDir)
	if err != nil {
		return nil, fmt.Errorf("removing component config dir: %w", err)
	}

	err = os.MkdirAll(configDir, 0o755)
	if err != nil {
		return nil, fmt.Errorf("creating component config dir: %w", err)
	}

	for _, file := range req.Msg.ConfigFiles {
		path := filepath.Join(configDir, file.Name)
		if filepath.Dir(path) != configDir {
			logging.FromContext(ctx).Warnf("skipping config file %s: outside of component config dir", path)
			continue
		}

		err := os.WriteFile(filepath.Join(configDir, file.Name), file.Content, 0o644)
		if err != nil {
			return nil, fmt.Errorf("writing config file: %w", err)
		}
	}

	services, err := s.getComponentServices(ctx, bus, s.imagePath(req.Msg.Name), metadata.PortablePrefixes)
	if err != nil {
		return nil, fmt.Errorf("getting component services: %w", err)
	}

	sdConn, err := sd.NewSystemdConnectionContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("connecting to systemd: %w", err)
	}

	_, _, err = sdConn.EnableUnitFilesContext(ctx, services, false, false)
	if err != nil {
		return nil, fmt.Errorf("enabling systemd unit files: %w", err)
	}

	err = sdConn.ReloadContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("reloading systemd: %w", err)
	}

	for _, name := range services {
		ch := make(chan string)

		_, err := sdConn.StartUnitContext(ctx, name, "replace", ch)
		if err != nil {
			return nil, fmt.Errorf("starting systemd unit %s: %w", name, err)
		}

		result := <-ch
		if result == "failed" {
			return nil, fmt.Errorf("unit %q failed before ready", name)
		} else if result != "done" {
			return nil, fmt.Errorf("unexpected result %q from starting unit %q", result, name)
		}
	}

	return connect.NewResponse(&osmanager.EnableComponentResponse{}), nil
}

func (s *ComponentServiceServer) DisableComponent(ctx context.Context, req *connect.Request[osmanager.DisableComponentRequest]) (*connect.Response[osmanager.DisableComponentResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("component_name", req.Msg.Name))

	bus, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("getting system bus: %w", err)
	}
	defer logging.CloseAndLog(ctx, bus, "d-bus connection")

	metadata, err := s.readComponentMetadata(ctx, bus, s.imagePath(req.Msg.Name))
	if err != nil {
		return nil, fmt.Errorf("reading component metadata: %w", err)
	}

	services, err := s.getComponentServices(ctx, bus, s.imagePath(req.Msg.Name), metadata.PortablePrefixes)
	if err != nil {
		return nil, fmt.Errorf("getting component services: %w", err)
	}

	sdConn, err := sd.NewSystemdConnectionContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("connecting to systemd: %w", err)
	}

	_, err = sdConn.DisableUnitFilesContext(ctx, services, false)
	if err != nil {
		return nil, fmt.Errorf("disabling systemd unit files: %w", err)
	}

	for _, name := range services {
		ch := make(chan string)

		_, err := sdConn.StopUnitContext(ctx, name, "replace", ch)
		if err != nil {
			return nil, fmt.Errorf("stopping systemd unit %s: %w", name, err)
		}

		result := <-ch
		if result != "done" {
			return nil, fmt.Errorf("unexpected result %q from stopping unit %q", result, name)
		}
	}

	conn := bus.Object("org.freedesktop.portable1", "/org/freedesktop/portable1")

	err = conn.CallWithContext(ctx, "org.freedesktop.portable1.Manager.DetachImage", 0, req.Msg.Name, false).Err
	if err != nil {
		return nil, fmt.Errorf("detaching image: %w", err)
	}

	return connect.NewResponse(&osmanager.DisableComponentResponse{}), nil
}

func (s *ComponentServiceServer) imagePath(name string) string {
	return filepath.Join(componentDir, fmt.Sprintf("%s.raw", name))
}

func (s *ComponentServiceServer) getComponentServices(ctx context.Context, bus *dbus.Conn, imagePath string, prefixes []string) ([]string, error) {
	var services map[string][]byte

	var (
		_name      string
		_osRelease []byte
	)

	portableConn := bus.Object("org.freedesktop.portable1", "/org/freedesktop/portable1")

	err := portableConn.CallWithContext(ctx, "org.freedesktop.portable1.Manager.GetImageMetadata", 0, imagePath, prefixes).Store(&_name, &_osRelease, &services)
	if err != nil {
		return nil, fmt.Errorf("getting image metadata: %w", err)
	}

	serviceNames := make([]string, 0, len(services))
	for name := range services {
		serviceNames = append(serviceNames, name)
	}

	return serviceNames, nil
}

func (s *ComponentServiceServer) readComponentMetadata(ctx context.Context, bus *dbus.Conn, imagePath string) (componentMetadata, error) {
	conn := bus.Object("org.freedesktop.portable1", "/org/freedesktop/portable1")

	var result map[string]string

	err := conn.CallWithContext(ctx, "org.freedesktop.portable1.Manager.GetImageOSRelease", 0, imagePath).Store(&result)
	if err != nil {
		return componentMetadata{}, fmt.Errorf("getting image os release: %w", err)
	}

	var state string

	err = conn.CallWithContext(ctx, "org.freedesktop.portable1.Manager.GetImageState", 0, imagePath).Store(&state)
	if err != nil {
		return componentMetadata{}, fmt.Errorf("getting image state: %w", err)
	}

	metadata := componentMetadata{
		Enabled: state == "attached",
	}

	for key, value := range result {
		switch key {
		case "NAME":
			metadata.Description = value
		case "VERSION":
			metadata.Version = value
		case "PORTABLE_PREFIXES":
			metadata.PortablePrefixes = strings.Split(value, " ")
			for i := range metadata.PortablePrefixes {
				metadata.PortablePrefixes[i] = strings.TrimSpace(metadata.PortablePrefixes[i])
			}
		}
	}

	if metadata.PortablePrefixes == nil {
		metadata.PortablePrefixes = []string{}
	}

	return metadata, nil
}

type componentMetadata struct {
	Description string
	Version     string

	Enabled bool

	PortablePrefixes []string
}
