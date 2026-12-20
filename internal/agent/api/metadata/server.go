package metadata

import (
	"beanstack/api/agent/metadata/metadataconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
)

func StartConnect(ctx context.Context, dbFactory db.Factory, nodeConfig node.Config, tlsConfigProvider tlsConfig.Provider, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := metadataconnect.NewMetadataServiceHandler(NewMetadataServiceServer(dbFactory, nodeConfig, tlsConfigProvider), options)

	network.ConnectServe(ctx, "metadata", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
