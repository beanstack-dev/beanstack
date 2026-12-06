package healthCheck

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/files"
	"context"
	"fmt"
	"net"
	"os"
)

func RunHealthServer(ctx context.Context, path string) error {
	exists, err := files.Exists(path)
	if err != nil {
		return fmt.Errorf("checking if socket file exists: %w", err)
	}

	if exists {
		err = os.Remove(path)
		if err != nil {
			return fmt.Errorf("failed to remove existing socket file: %w", err)
		}
	}

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return fmt.Errorf("creating unix socket: %w", err)
	}

	go func() {
		logging.Logger.Infof("Starting health check server on %q", path)

		for {
			conn, err := listener.Accept()
			if err != nil {
				logging.Logger.Errorf("failed to accept connection: %s", err)
				continue
			}

			logging.Logger.Debugf("Received health check request")

			err = handleConnection(ctx, conn)
			if err != nil {
				logging.Logger.Errorf("failed to handle connection: %s", err)
				continue
			}

			logging.Logger.Debugf("Handled health check request")
		}
	}()

	return nil
}

func handleConnection(ctx context.Context, conn net.Conn) error {
	defer logging.CloseAndLog(ctx, conn, "health check connection")

	msg := fmt.Sprintf("%s Health Check OK", StatusOK)

	_, err := conn.Write([]byte(msg))
	if err != nil {
		return fmt.Errorf("failed to write to connection: %w", err)
	}

	return nil
}
