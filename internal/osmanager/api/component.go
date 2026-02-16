package api

// for the dbus api docs see https://www.freedesktop.org/software/systemd/man/latest/org.freedesktop.portable1.html

import (
	"beanstack/api/osmanager"
	"beanstack/components"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/godbus/dbus/v5"
	"gopkg.in/yaml.v3"
)

const componentDir = "/var/components"

type ComponentServiceServer struct {
	osmanager.UnimplementedComponentServiceServer
}

func NewComponentServiceServer() *ComponentServiceServer {
	return &ComponentServiceServer{}
}

func (s *ComponentServiceServer) ListInstalledComponents(ctx context.Context, req *osmanager.ListInstalledComponentsRequest) (*osmanager.ListInstalledComponentsResponse, error) {
	dirEntries, err := os.ReadDir(componentDir)
	if err != nil {
		return nil, fmt.Errorf("reading component dir entries: %w", err)
	}

	result := &osmanager.ListInstalledComponentsResponse{}

	for _, entry := range dirEntries {
		metadata, err := s.readComponentMetadata(entry.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, fmt.Errorf("reading component metadata: %w", err)
		}

		result.Components = append(result.Components, &osmanager.ComponentInfo{
			Name:        metadata.Name,
			Description: metadata.Description,
			Version:     metadata.Version,
		})
	}

	return result, nil
}

func (s *ComponentServiceServer) InstallComponent(ctx context.Context, req *osmanager.InstallComponentRequest) (*osmanager.InstallComponentResponse, error) {
	return &osmanager.InstallComponentResponse{}, nil
}

func (s *ComponentServiceServer) UninstallComponent(ctx context.Context, req *osmanager.UninstallComponentRequest) (*osmanager.UninstallComponentResponse, error) {
	return &osmanager.UninstallComponentResponse{}, nil
}

func (s *ComponentServiceServer) EnableComponent(ctx context.Context, req *osmanager.EnableComponentRequest) (*osmanager.EnableComponentResponse, error) {
	metadata, err := s.readComponentMetadata(req.Name)
	if err != nil {
		return nil, fmt.Errorf("reading component metadata: %w", err)
	}

	bus, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("getting system bus: %w", err)
	}
	defer bus.Close()

	conn := bus.Object("org.freedesktop.portable1", "/org/freedesktop/portable1")

	exportedServices := metadata.ExportedServices
	if exportedServices == nil {
		return nil, errors.New("metadata.ExportedServices is nil")
	}

	var changes struct {
		Type   string
		Path   string
		Source string
	}

	err = conn.CallWithContext(ctx, "org.freedesktop.portable1.Manager.AttachImage", 0,
		s.imagePath(req.Name),
		exportedServices,
		"default",
		false,
		"symlink",
	).Store(&changes)
	if err != nil {
		return nil, fmt.Errorf("attaching image: %w", err)
	}

	logger := logging.FromContext(ctx)
	logger.With("changes", changes).Infof("Attached image")

	return &osmanager.EnableComponentResponse{}, nil
}

func (s *ComponentServiceServer) imagePath(name string) string {
	return filepath.Join(componentDir, name, fmt.Sprintf("%s.raw", name))
}

func (s *ComponentServiceServer) readComponentMetadata(name string) (*components.Metadata, error) {
	componentPath := filepath.Join(componentDir, name, "metadata.yaml")

	metadataBytes, err := os.ReadFile(componentPath)
	if err != nil {
		return nil, fmt.Errorf("reading %q: %w", componentPath, err)
	}

	metadata := &components.Metadata{}

	err = yaml.Unmarshal(metadataBytes, metadata)
	if err != nil {
		return nil, fmt.Errorf("parsing %q metadata: %w", name, err)
	}

	return metadata, nil
}
