package health

import (
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/supervisor/config"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/The127/go-clock"
)

func StartHealthServer(
	addr string,
	clk clock.Service,
) {
	mux := http.NewServeMux()
	mux.Handle("/health", newHandler(clk))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
	}

	go func() {
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logging.Logger.Panicf("failed to start health server: %s", err)
		}
	}()
}

type Check struct {
	ServiceName string
	Endpoint    string
}

func newHandler(clk clock.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		handle(clk, w, r)
	}
}

func handle(clk clock.Service, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	result := healthCheck.Response{
		Status:   healthCheck.StatusOK,
		Services: make(map[string]healthCheck.CheckResult),
	}

	healthEndpoints := []Check{
		{
			ServiceName: "Agent",
			Endpoint:    config.C.AgentHealth,
		},
		{
			ServiceName: "ContainerManager",
			Endpoint:    config.C.ContainerManagerHealth,
		},
		{
			ServiceName: "MicroVmManager",
			Endpoint:    config.C.MicroVMManagerHealth,
		},
		{
			ServiceName: "QemuManager",
			Endpoint:    config.C.QemuManagerHealth,
		},
		{
			ServiceName: "NetworkManager",
			Endpoint:    config.C.NetworkManagerHealth,
		},
		{
			ServiceName: "StorageManager",
			Endpoint:    config.C.StorageManagerHealth,
		},
		{
			ServiceName: "VolumeService",
			Endpoint:    config.C.VolumeServiceHealth,
		},
		{
			ServiceName: "MetadataService",
			Endpoint:    config.C.MetadataServiceHealth,
		},
		{
			ServiceName: "MetadataRelay",
			Endpoint:    config.C.MetadataRelayHealth,
		},
		{
			ServiceName: "Dhcp",
			Endpoint:    config.C.DhcpHealth,
		},
		{
			ServiceName: "Dhcp6",
			Endpoint:    config.C.Dhcp6Health,
		},
		{
			ServiceName: "Dns",
			Endpoint:    config.C.DNSHealth,
		},
	}

	for _, hc := range healthEndpoints {
		healthCheckResult := callHealthEndpoint(r.Context(), clk, hc.Endpoint)
		result.Services[hc.ServiceName] = healthCheckResult

		switch healthCheckResult.Status {
		case healthCheck.StatusFailed, healthCheck.StatusUnknown:
			result.Status = healthCheck.StatusDegraded
		}
	}

	statusCode := http.StatusOK
	if result.Status == healthCheck.StatusFailed {
		statusCode = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	_ = json.NewEncoder(w).Encode(result)
}

func callHealthEndpoint(ctx context.Context, clk clock.Service, endpoint string) healthCheck.CheckResult {
	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "unix", endpoint)
	if err != nil {
		return healthCheck.CheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: err.Error(),
		}
	}
	defer logging.CloseAndLog(ctx, conn, "health check connection")

	err = conn.SetReadDeadline(clk.Now().Add(100 * time.Millisecond))
	if err != nil {
		return healthCheck.CheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: err.Error(),
		}
	}

	msg, err := io.ReadAll(conn)
	if err != nil {
		return healthCheck.CheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: err.Error(),
		}
	}

	parts := strings.SplitN(string(msg), " ", 2)
	if len(parts) != 2 {
		return healthCheck.CheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: "invalid health check response",
		}
	}

	return healthCheck.CheckResult{
		Status: healthCheck.Status(parts[0]),
		Reason: parts[1],
	}
}
