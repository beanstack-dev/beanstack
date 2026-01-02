package api

import (
	"beanstack/internal/shared/logging"
	"net/http"
)

func StartMetadataServer(address string) {
	logging.Logger.Infof("starting metadata server on %s", address)

	go func() {
		err := http.ListenAndServe(address, nil)
		if err != nil {
			logging.Logger.Panicf("failed to start metadata server: %s", err)
		}
	}()
}
