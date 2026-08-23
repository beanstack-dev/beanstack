package health

import (
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/supervisor/config"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

func StartHealthServer(
	addr string,
) {
	mux := http.NewServeMux()
	mux.Handle("/health", http.HandlerFunc(Handler))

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

type HealthCheck struct {
	ServiceName string
	Endpoint    string
}

type HealthCheckResult struct {
	Status healthCheck.Status `json:"status"`
	Reason string             `json:"reason,omitempty"`
}

type HealthResponse struct {
	Status   healthCheck.Status           `json:"status"`
	Services map[string]HealthCheckResult `json:"services"`
}

func Handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	result := HealthResponse{
		Status:   healthCheck.StatusOK,
		Services: make(map[string]HealthCheckResult),
	}

	healthEndpoints := []HealthCheck{
		{
			ServiceName: "ContainerManager",
			Endpoint:    config.C.AgentHealth,
		},
		{
			ServiceName: "ContainerManager",
			Endpoint:    config.C.ContainerManagerHealth,
		},
		{
			ServiceName: "MicroVmManager",
			Endpoint:    config.C.MicroVmManagerHealth,
		},
		{
			ServiceName: "CloudHypervisorManager",
			Endpoint:    config.C.CloudHypervisorManagerHealth,
		},
		{
			ServiceName: "QemuManager",
			Endpoint:    config.C.QemuManagerHealth,
		},
		{
			ServiceName: "ImageManager",
			Endpoint:    config.C.ImageManagerHealth,
		},
		{
			ServiceName: "NetworkManager",
			Endpoint:    config.C.NetworkManagerHealth,
		},
		{
			ServiceName: "MetadataService",
			Endpoint:    config.C.MetadataServiceHealth,
		},
	}

	for _, hc := range healthEndpoints {
		healthCheckResult := callHealthEndpoint(hc.Endpoint)
		result.Services[hc.ServiceName] = healthCheckResult

		if healthCheckResult.Status == healthCheck.StatusFailed {
			result.Status = healthCheck.StatusDegraded
		} else if healthCheckResult.Status == healthCheck.StatusUnknown {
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

func callHealthEndpoint(endpoint string) HealthCheckResult {
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: endpoint, Net: "unix"})
	if err != nil {
		return HealthCheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: err.Error(),
		}
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	err = conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if err != nil {
		return HealthCheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: err.Error(),
		}
	}

	msg, err := io.ReadAll(conn)
	if err != nil {
		return HealthCheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: err.Error(),
		}
	}

	parts := strings.SplitN(string(msg), " ", 2)
	if len(parts) != 2 {
		return HealthCheckResult{
			Status: healthCheck.StatusUnknown,
			Reason: "invalid health check response",
		}
	}

	return HealthCheckResult{
		Status: healthCheck.Status(parts[0]),
		Reason: parts[1],
	}
}
