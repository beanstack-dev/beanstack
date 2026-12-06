package api

import (
	"beanstack/internal/metadata/api/cloudinit/nocloud"
	"beanstack/internal/metadata/api/extension"
	"beanstack/internal/metadata/api/identity"
	"beanstack/internal/metadata/api/vip"
	"beanstack/internal/shared/logging"
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"time"
)

const (
	requestTimeout    = 60 * time.Second
	readHeaderTimeout = 10 * time.Second
)

func handleUnknownBeanstackRoute(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not found", http.StatusNotFound)
}

func StartMetadataServer(metadataBaseAddress net.IP, extensionRelaySocket string, agentSocket string) {
	logging.Logger.Infof("starting metadata server on [::]:80")

	cloudInit := nocloud.New(agentSocket)
	vips := vip.New(agentSocket)

	mux := http.NewServeMux()

	mux.Handle("/cloud-init/no-cloud/{serial}/meta-data", http.HandlerFunc(cloudInit.HandleMetaData))
	mux.Handle("/cloud-init/no-cloud/{serial}/vendor-data", http.HandlerFunc(cloudInit.HandleVendorData))
	mux.Handle("/cloud-init/no-cloud/{serial}/user-data", http.HandlerFunc(cloudInit.HandleUserData))
	mux.Handle("/cloud-init/no-cloud/{serial}/network-config", http.HandlerFunc(cloudInit.HandleNetworkConfig))

	mux.Handle("/beanstack/vip/{serial}/{identifier}/claim", http.HandlerFunc(vips.HandleClaim))
	mux.Handle("/beanstack/", http.HandlerFunc(handleUnknownBeanstackRoute))

	if extensionRelaySocket != "" {
		extensionHandler, err := extension.NewHandler(extensionRelaySocket, agentSocket)
		if err != nil {
			logging.Logger.Panicf("failed to build extension proxy handler: %s", err)
		}

		mux.Handle("/", extensionHandler)
	}

	server := http.Server{
		Addr:              "[::]:80",
		ReadHeaderTimeout: readHeaderTimeout,
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			addr, ok := request.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
			if !ok {
				writer.WriteHeader(http.StatusInternalServerError)
				logging.Logger.Errorf("accepted connection local address is not tcp")

				return
			}

			addr16 := addr.IP.To16()
			if bytes.HasPrefix(addr16, metadataBaseAddress[:6]) {
				interfaceIdx := binary.BigEndian.Uint32(addr16[12:])

				ctx, cancel := context.WithTimeout(request.Context(), requestTimeout)
				defer cancel()

				r := request.WithContext(identity.WithInterfaceIndex(ctx, interfaceIdx))
				mux.ServeHTTP(writer, r)
			} else {
				writer.WriteHeader(http.StatusBadRequest)
			}
		}),
	}

	go func() {
		err := server.ListenAndServe()
		if err != nil {
			logging.Logger.Panicf("failed to start metadata server: %s", err)
		}
	}()
}
