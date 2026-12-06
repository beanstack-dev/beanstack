package network

import (
	"beanstack/internal/shared/logging"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/grpcreflect"
)

type ConnectHandler struct {
	Path    string
	Handler http.Handler
}

func NewConnectHandler(path string, handler http.Handler) ConnectHandler {
	return ConnectHandler{Path: path, Handler: handler}
}

func ConnectServe(ctx context.Context, name string, listener net.Listener, handlers ...ConnectHandler) {
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	server := newConnectServer(connectMux(handlers), &protocols)

	serveConnect(ctx, name, listener, server, func() error {
		return server.Serve(listener)
	})
}

func ConnectServeTLS(ctx context.Context, name string, listener net.Listener, tlsConfig *tls.Config, handlers ...ConnectHandler) {
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)

	server := newConnectServer(connectMux(handlers), &protocols)
	server.TLSConfig = tlsConfig

	serveConnect(ctx, name, listener, server, func() error {
		return server.ServeTLS(listener, "", "")
	})
}

func serveConnect(ctx context.Context, name string, listener net.Listener, server *http.Server, serve func() error) {
	go func() {
		<-ctx.Done()
		logging.FromContext(ctx).Infof("stopping %s server", name)

		err := server.Shutdown(context.WithoutCancel(ctx))
		if err != nil {
			logging.FromContext(ctx).Errorf("stopping %s server: %s", name, err)
		}
	}()

	go func() {
		logging.FromContext(ctx).Infof("%s server started on %s://%s", name, listener.Addr().Network(), listener.Addr().String())

		err := serve()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logging.FromContext(ctx).Panicf("%s server failed: %s", name, err)
		}
	}()
}

func connectMux(handlers []ConnectHandler) *http.ServeMux {
	mux := http.NewServeMux()

	serviceNames := make([]string, 0, len(handlers))
	for _, handler := range handlers {
		mux.Handle(handler.Path, handler.Handler)
		serviceNames = append(serviceNames, strings.Trim(handler.Path, "/"))
	}

	reflector := grpcreflect.NewStaticReflector(serviceNames...)
	mux.Handle(grpcreflect.NewHandlerV1(reflector))
	mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))

	return mux
}

func newConnectServer(handler http.Handler, protocols *http.Protocols) *http.Server {
	return &http.Server{
		Handler:           handler,
		Protocols:         protocols,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
