package metrics

import (
	"beanstack/internal/shared/logging"
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func StartMetricsServer(address string) {
	logging.Logger.Infof("starting metrics server on %s", address)

	go func() {
		http.Handle("/health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		http.Handle("/metrics", promhttp.Handler())
		err := http.ListenAndServe(address, nil)
		if err != nil {
			logging.Logger.Panicf("failed to start metrics server: %s", err)
		}
	}()
}
