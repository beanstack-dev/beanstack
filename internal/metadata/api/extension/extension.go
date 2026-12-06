package extension

import (
	agentmetadata "beanstack/api/agent/metadata"
	"beanstack/internal/metadata/api/agentclient"
	"beanstack/internal/metadata/api/identity"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"

	"connectrpc.com/connect"
)

const (
	InstanceIDHeader   = "X-Beanstack-Instance-Id"
	SerialNumberHeader = "X-Beanstack-Serial-Number"
)

func NewHandler(relaySocketURL string, agentSocket string) (http.Handler, error) {
	u, err := url.Parse(relaySocketURL)
	if err != nil {
		return nil, fmt.Errorf("parsing relay socket url: %w", err)
	}

	if u.Scheme != "unix" {
		return nil, fmt.Errorf("unsupported scheme %q for relay socket url, expected unix", u.Scheme)
	}

	socketPath := u.Path

	target, err := url.Parse("http://metadata-relay")
	if err != nil {
		return nil, fmt.Errorf("parsing placeholder proxy target: %w", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		},
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		logging.Logger.Errorf("proxying request to metadata relay: %s", err)
		w.WriteHeader(http.StatusBadGateway)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ifi := identity.InterfaceIndex(r.Context())

		client, err := agentclient.Dial(agentSocket)
		if err != nil {
			logging.Logger.Errorf("creating agent client: %s", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)

			return
		}
		defer logging.CloseAndLog(r.Context(), client, "agent connection")

		resolved, err := client.ResolveInstance(r.Context(), connect.NewRequest(&agentmetadata.ResolveInstanceRequest{
			InterfaceIndex: ifi,
			SerialNumber:   r.Header.Get(SerialNumberHeader),
		}))
		if err != nil {
			logging.Logger.Errorf("resolving instance: %s", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)

			return
		}

		r.Header.Del(SerialNumberHeader)
		r.Header.Del(InstanceIDHeader)
		r.Header.Set(InstanceIDHeader, resolved.Msg.GetInstanceId())

		proxy.ServeHTTP(w, r)
	}), nil
}
