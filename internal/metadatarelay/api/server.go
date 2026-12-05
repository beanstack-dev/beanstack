package api

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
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

	proxy := httputil.NewSingleHostReverseProxy(target)
	if sharedSecret != "" {
		director := proxy.Director
		proxy.Director = func(r *http.Request) {
			director(r)
			r.Header.Set("Authorization", "Bearer "+sharedSecret)
		}
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logging.Logger.Errorf("proxying request to extension server: %s", err)
		w.WriteHeader(http.StatusBadGateway)
	}

	logging.Logger.Infof("starting metadata relay server on %s, proxying to %s", socketPath, extensionServerAddress)

	go func() {
		err := http.Serve(listener, proxy)
		if err != nil {
			logging.Logger.Panicf("failed to start metadata relay server: %s", err)
		}
	}()

	return nil
}
