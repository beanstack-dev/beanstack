package health

import (
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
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
	checks []Check,
) {
	mux := http.NewServeMux()
	mux.Handle("/health", newHandler(clk, checks))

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

func newHandler(clk clock.Service, checks []Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		handle(clk, checks, w, r)
	}
}

func handle(clk clock.Service, checks []Check, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	result := healthCheck.Response{
		Status:   healthCheck.StatusOK,
		Services: make(map[string]healthCheck.CheckResult),
	}

	for _, hc := range checks {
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
