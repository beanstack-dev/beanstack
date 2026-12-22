package services

import (
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/utils/network"
	"fmt"
)

type Endpoints struct {
	VolumeServiceAPI string
}

func (e Endpoints) VolumeService() (volumeserviceconnect.VolumeServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(e.VolumeServiceAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating volume service client: %w", err)
	}

	return volumeserviceconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}
