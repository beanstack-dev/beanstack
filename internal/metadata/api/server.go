package api

import (
	"beanstack/internal/metadata/api/cloudinit/nocloud"
	"beanstack/internal/shared/logging"
	"net/http"
)

func StartMetadataServer(address string) {
	logging.Logger.Infof("starting metadata server on %s", address)

	http.Handle("/cloud-init/no-cloud/meta-data", http.HandlerFunc(nocloud.HandleMetaData))
	http.Handle("/cloud-init/no-cloud/vendor-data", http.HandlerFunc(nocloud.HandleVendorData))
	http.Handle("/cloud-init/no-cloud/user-data", http.HandlerFunc(nocloud.HandleUserData))
	http.Handle("/cloud-init/no-cloud/network-config", http.HandlerFunc(nocloud.HandleNetworkConfig))

	go func() {
		err := http.ListenAndServe(address, nil)
		if err != nil {
			logging.Logger.Panicf("failed to start metadata server: %s", err)
		}
	}()
}
