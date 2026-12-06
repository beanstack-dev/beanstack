package api

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

func StartRelayServer(socketPath string, extensionServerAddress string, sharedSecret string) error {
	listener, err := network.ListenerForUrl(socketPath)
	if err != nil {
		return fmt.Errorf("creating listener: %w", err)
	}

	target, err := url.Parse(extensionServerAddress)
	if err != nil {
		return fmt.Errorf("parsing extension server address: %w", err)
	}

	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = r.In.Host

			if sharedSecret != "" {
				r.Out.Header.Set("Authorization", "Bearer "+sharedSecret)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logging.Logger.Errorf("proxying request to extension server: %s", err)
			w.WriteHeader(http.StatusBadGateway)
		},
	}

	logging.Logger.Infof("starting metadata relay server on %s, proxying to %s", socketPath, extensionServerAddress)

	go func() {
		server := &http.Server{
			Handler:           proxy,
			ReadHeaderTimeout: 5 * time.Second,
		}

		err := server.Serve(listener)
		if err != nil {
			logging.Logger.Panicf("failed to start metadata relay server: %s", err)
		}
	}()

	return nil
}
