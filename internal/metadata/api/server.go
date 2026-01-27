package api

import (
	"beanstack/internal/metadata/api/cloudinit/nocloud"
	"beanstack/internal/shared/logging"
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/http"
)

func StartMetadataServer(address string) {
	logging.Logger.Infof("starting metadata server on %s", address)

	destBase := net.ParseIP("3fff::2:0:0")

	mux := http.NewServeMux()

	mux.Handle("/cloud-init/no-cloud/meta-data", http.HandlerFunc(nocloud.HandleMetaData))
	mux.Handle("/cloud-init/no-cloud/vendor-data", http.HandlerFunc(nocloud.HandleVendorData))
	mux.Handle("/cloud-init/no-cloud/user-data", http.HandlerFunc(nocloud.HandleUserData))
	mux.Handle("/cloud-init/no-cloud/network-config", http.HandlerFunc(nocloud.HandleNetworkConfig))

	server := http.Server{
		Addr: "[::]:80",
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			addr, ok := request.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
			if !ok {
				writer.WriteHeader(http.StatusInternalServerError)
				logging.Logger.Errorf("accepted connection local address is not tcp")
				return
			}
			addr16 := addr.IP.To16()
			if bytes.Equal(addr16[:12], destBase[:12]) {
				interfaceIdx := binary.BigEndian.Uint32(addr16[12:])
				r := request.WithContext(context.WithValue(request.Context(), "ifi", interfaceIdx))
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
