package api

import (
	"beanstack/api/osmanager"
	"context"
	"fmt"
	"os"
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
		result.Components = append(result.Components, &osmanager.ComponentInfo{
			Name: entry.Name(),
		})
	}

	return result, nil
}
