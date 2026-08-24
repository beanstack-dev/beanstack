package extension

import (
	agentmetadata "beanstack/api/agent/metadata"
	"beanstack/internal/metadata/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const InstanceIdHeader = "X-Beanstack-Instance-Id"
const SerialNumberHeader = "X-Beanstack-Serial-Number"

func NewHandler(relaySocketUrl string) (http.Handler, error) {
	u, err := url.Parse(relaySocketUrl)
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
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logging.Logger.Errorf("proxying request to metadata relay: %s", err)
		w.WriteHeader(http.StatusBadGateway)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ifi := r.Context().Value("ifi").(uint32)

		agentConn, err := grpc.NewClient(config.C.AgentMetadataSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			logging.Logger.Errorf("creating agent grpc client: %s", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		metadataClient := agentmetadata.NewMetadataServiceClient(agentConn)
		resolved, err := metadataClient.ResolveInstance(r.Context(), &agentmetadata.ResolveInstanceRequest{
			InterfaceIndex: ifi,
			SerialNumber:   r.Header.Get(SerialNumberHeader),
		})
		if err != nil {
			logging.Logger.Errorf("resolving instance: %s", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		r.Header.Del(SerialNumberHeader)
		r.Header.Del(InstanceIdHeader)
		r.Header.Set(InstanceIdHeader, resolved.GetInstanceId())

		proxy.ServeHTTP(w, r)
	}), nil
}
